package workbook

// encrypted.go: an encrypted workbook (ADR 0027). It is a compound file
// that holds two streams: EncryptionInfo says how the workbook was
// encrypted, and EncryptedPackage is the workbook, a zip, encrypted. The
// standard and agile schemes are read, written from Microsoft's published
// formats, [MS-OFFCRYPTO] and [MS-CFB], on Go's own crypto. The decrypted
// workbook is held in memory and never written to disk.
//
// No message made here holds the password or anything worked out from it.

import (
	"bytes"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/binary"
	"fmt"
	"hash"
	"io"
	"unicode/utf16"
)

// The four failures of an encrypted workbook, each with its own sentence.
// Each is ErrEncrypted too.
var (
	// ErrNoPassword: the workbook needs a password and Options gave none.
	ErrNoPassword = &lockError{msg: "the workbook is encrypted, and no password is declared for it"}
	// ErrWrongPassword: the password of Options does not open the workbook.
	ErrWrongPassword = &lockError{msg: "the workbook is encrypted, and the declared password does not open it"}
	// ErrScheme is wrapped by the failure of a workbook encrypted by a
	// scheme the reader does not read, which the message names.
	ErrScheme = &lockError{msg: "the workbook is encrypted by a scheme scoot does not read"}
	// ErrDamaged is wrapped by the failure of an encrypted workbook that
	// contradicts itself. The message says where.
	ErrDamaged = &lockError{msg: "the encrypted workbook is damaged"}
)

// lockError is a failure of an encrypted workbook: one of the four, or one
// of them with what was found.
type lockError struct {
	kind *lockError
	msg  string
}

func (e *lockError) Error() string { return e.msg }

func (e *lockError) Is(target error) bool {
	return target == ErrEncrypted || (e.kind != nil && target == error(e.kind))
}

// The places a damaged encrypted workbook is damaged in.
const (
	inHeader    = "the compound file's header"
	inSectors   = "the compound file's table of sectors"
	inDirectory = "the compound file's directory"
	inInfo      = "its EncryptionInfo stream"
	inWorkbook  = "its EncryptedPackage stream"
)

// damaged is a failure of ErrDamaged, with the place.
func damaged(place, format string, a ...any) error {
	return &lockError{kind: ErrDamaged, msg: ErrDamaged.msg + ", in " + place + ": " + fmt.Sprintf(format, a...)}
}

// unread is a failure of ErrScheme, which names the scheme.
func unread(format string, a ...any) error {
	return &lockError{kind: ErrScheme, msg: ErrScheme.msg + ": " + fmt.Sprintf(format, a...)}
}

// promptless is the fixed password under which Excel encrypts a workbook
// that opens without a prompt.
const promptless = "VelvetSweatshop"

// maxEncryptionInfo is far above any real EncryptionInfo stream, which is
// about a kilobyte.
const maxEncryptionInfo = 1 << 20

// scheme is one way of encrypting, with what EncryptionInfo says of it.
type scheme interface {
	// unlock checks the password and derives the workbook's key from it.
	// It reports false when the password is not the right one.
	unlock(password []byte) (bool, error)
	// open checks the EncryptedPackage stream, where the scheme can, and
	// decrypts it in place. size is the workbook's length without padding.
	open(stream []byte, size int) error
}

// unlocked gives the decrypted workbook of an encrypted one, held in memory.
func unlocked(r io.ReaderAt, size int64, password string, limit uint64) ([]byte, error) {
	if uint64(size) > limit {
		return nil, fmt.Errorf("the encrypted workbook is %d bytes, which is held in memory whole, %w of %d", size, ErrOverLimit, limit)
	}
	file := make([]byte, size)
	if _, err := io.ReadFull(io.NewSectionReader(r, 0, size), file); err != nil {
		return nil, err
	}
	return decrypt(file, password)
}

// decrypt takes a whole encrypted workbook and gives the workbook
// decrypted. An empty password is none declared: the fixed one under which
// Excel encrypts a workbook that opens without a prompt is tried, and it is
// tried too after a declared password that does not open the workbook. The
// file's bytes are left as they are.
func decrypt(file []byte, password string) ([]byte, error) {
	c, err := openCompoundFile(file)
	if err != nil {
		return nil, err
	}
	if err := c.holdsWorkbook(); err != nil {
		return nil, err
	}
	if n := c.entries[upper(streamInfo)].size; n > maxEncryptionInfo {
		return nil, damaged(inInfo, "it is %d bytes long, and at most %d is believable", n, maxEncryptionInfo)
	}
	info, err := c.stream(streamInfo, inInfo)
	if err != nil {
		return nil, err
	}
	how, err := readEncryptionInfo(info)
	if err != nil {
		return nil, err
	}
	// Everything that is cheap to check comes before the password, which
	// takes 50,000 rounds of hashing or more.
	stream, err := c.stream(streamWorkbook, inWorkbook)
	if err != nil {
		return nil, err
	}
	if len(stream) < 8 {
		return nil, damaged(inWorkbook, "it is %d bytes long, and its size field alone takes 8", len(stream))
	}
	declared := binary.LittleEndian.Uint64(stream)
	room := uint64(len(stream)-8) &^ 15 // whole AES blocks
	if declared == 0 || declared > room {
		return nil, damaged(inWorkbook, "its size field says %d bytes, and the stream has room for 1 to %d", declared, room)
	}
	given := password != ""
	if !given {
		password = promptless
	}
	ok, err := how.unlock(utf16le(password))
	if err == nil && !ok && given && password != promptless {
		// A file set under one declared password may hold a workbook that
		// opens without a prompt: the fixed password follows the declared.
		ok, err = how.unlock(utf16le(promptless))
	}
	switch {
	case err != nil:
		return nil, err
	case !ok && !given:
		return nil, ErrNoPassword
	case !ok:
		return nil, ErrWrongPassword
	}
	size := int(declared)
	if err := how.open(stream, size); err != nil {
		return nil, err
	}
	pkg := stream[8 : 8+size : 8+size]
	if !bytes.HasPrefix(pkg, []byte("PK")) {
		return nil, damaged(inWorkbook, "the password opens it, and what it decrypts to does not begin as a zip file does")
	}
	return pkg, nil
}

// The two streams of an encrypted workbook.
const (
	streamInfo     = "EncryptionInfo"
	streamWorkbook = "EncryptedPackage"
)

// holdsWorkbook says what a compound file is when it is no encrypted
// workbook the reader can open.
func (c *compoundFile) holdsWorkbook() error {
	info, pkg := c.has(streamInfo), c.has(streamWorkbook)
	switch {
	case info && pkg:
		return nil
	case info:
		return damaged(inDirectory, "it holds an EncryptionInfo stream and no EncryptedPackage")
	case c.anyEntryNamed("DRMEncryptedTransform") || c.anyEntryNamed("DRMEncryptedDataSpace") || c.anyEntryNamed("\tDRMContent"):
		return unread("rights management (IRM), which no password opens")
	case pkg:
		return damaged(inDirectory, "it holds an EncryptedPackage stream and no EncryptionInfo")
	case c.has("Workbook") || c.has("Book"):
		return fmt.Errorf("%w scoot reads: it is an .xls workbook whatever its name ends in, and only .xlsx and .xlsm are read", ErrNotWorkbook)
	}
	return fmt.Errorf("%w: it is a compound file that holds no encrypted workbook", ErrNotWorkbook)
}

func readEncryptionInfo(info []byte) (scheme, error) {
	if len(info) < 8 {
		return nil, damaged(inInfo, "it is %d bytes long, too short for its version", len(info))
	}
	le := binary.LittleEndian
	major, minor := le.Uint16(info), le.Uint16(info[2:])
	switch {
	case major == 4 && minor == 4:
		return readAgile(info[8:])
	case major >= 2 && major <= 4 && minor == 2:
		return readStandard(info[8:])
	case (major == 3 || major == 4) && minor == 3:
		return nil, unread("extensible encryption (EncryptionInfo version %d.%d), whose cipher is in a module of another maker", major, minor)
	case major == 1 && minor == 1:
		return nil, unread("40-bit RC4 encryption (EncryptionInfo version 1.1)")
	}
	return nil, unread("EncryptionInfo version %d.%d, where the standard scheme is 2.2, 3.2 or 4.2 and the agile scheme 4.4", major, minor)
}

func utf16le(s string) []byte {
	var b []byte
	for _, u := range utf16.Encode([]rune(s)) {
		b = binary.LittleEndian.AppendUint16(b, u)
	}
	return b
}

// spinHash is the slow part of both schemes: H(salt + password), then spins
// times H(counter + the one before).
func spinHash(newHash func() hash.Hash, salt, password []byte, spins uint32) []byte {
	h := newHash()
	h.Write(salt)
	h.Write(password)
	buf := h.Sum(make([]byte, 4, 4+h.Size()))
	for i := uint32(0); i < spins; i++ {
		binary.LittleEndian.PutUint32(buf, i)
		h.Reset()
		h.Write(buf)
		h.Sum(buf[:4])
	}
	return buf[4:]
}

func hashOf(newHash func() hash.Hash, parts ...[]byte) []byte {
	h := newHash()
	for _, p := range parts {
		h.Write(p)
	}
	return h.Sum(nil)
}

// hashNamed finds a hash by the name an agile descriptor gives it. The
// published schema says "SHA-1"; Excel writes "SHA1".
func hashNamed(name string) func() hash.Hash {
	switch name {
	case "SHA1", "SHA-1":
		return sha1.New
	case "SHA256", "SHA-256":
		return sha256.New
	case "SHA384", "SHA-384":
		return sha512.New384
	case "SHA512", "SHA-512":
		return sha512.New
	}
	return nil
}
