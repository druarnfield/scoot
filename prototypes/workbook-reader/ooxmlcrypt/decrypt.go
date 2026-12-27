// Package ooxmlcrypt opens password-protected Excel workbooks. It is written
// from Microsoft's published formats, [MS-OFFCRYPTO] and [MS-CFB], and uses
// Go's standard library only.
//
// Such a workbook is a compound file that holds two streams: EncryptionInfo
// says how the file was encrypted, and EncryptedPackage is the encrypted .xlsx.
package ooxmlcrypt

import (
	"bytes"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/binary"
	"hash"
	"unicode/utf16"
)

// defaultPassword is the one Excel encrypts with when a workbook is protected
// in a way that needs encryption but opens without a prompt.
const defaultPassword = "VelvetSweatshop"

// maxEncryptionInfo is far above any real EncryptionInfo stream (about 1 KB).
const maxEncryptionInfo = 1 << 20

// IsCFB reports whether the first bytes are an OLE compound file
// (D0 CF 11 E0 A1 B1 1A E1).
func IsCFB(head []byte) bool { return bytes.HasPrefix(head, cfbMagic[:]) }

// scheme is one way of encrypting, with its parameters read from
// EncryptionInfo.
type scheme interface {
	// unlock checks the password and derives the package's key from it. It
	// reports false when the password is not the right one.
	unlock(password []byte) (bool, error)
	// open checks the EncryptedPackage stream, where the scheme can, and
	// decrypts it in place. size is the package's length without padding.
	open(stream []byte, size int) error
}

// Decrypt takes the whole file and returns the decrypted package (a zip), held
// in memory. An empty password means the fixed one under which Excel encrypts a
// workbook that opens without a prompt.
//
// The file is left as it is. Errors wrap ErrWrongPassword, ErrUnsupported or
// ErrDamaged, and never contain the password.
func Decrypt(file []byte, password string) ([]byte, error) {
	c, err := openCompoundFile(file)
	if err != nil {
		return nil, err
	}
	if err := checkStreams(c); err != nil {
		return nil, err
	}
	if n := c.entries["ENCRYPTIONINFO"].size; n > maxEncryptionInfo {
		return nil, damaged("EncryptionInfo: %d bytes long; at most %d is believable", n, maxEncryptionInfo)
	}
	info, err := c.stream("EncryptionInfo")
	if err != nil {
		return nil, err
	}
	sch, err := parseEncryptionInfo(info)
	if err != nil {
		return nil, err
	}

	// Everything that can be checked cheaply comes before the password, which
	// takes 50,000 or more rounds of hashing.
	stream, err := c.stream("EncryptedPackage")
	if err != nil {
		return nil, err
	}
	if len(stream) < 8 {
		return nil, damaged("EncryptedPackage: %d bytes long; its size field alone takes 8", len(stream))
	}
	declared := binary.LittleEndian.Uint64(stream)
	room := uint64(len(stream)-8) &^ 15 // whole AES blocks
	if declared == 0 || declared > room {
		return nil, damaged("EncryptedPackage: the size field says %d bytes, but the stream has room for 1 to %d", declared, room)
	}

	given := password != ""
	if !given {
		password = defaultPassword
	}
	ok, err := sch.unlock(utf16le(password))
	if err != nil {
		return nil, err
	}
	if !ok && !given {
		return nil, &kindError{ErrWrongPassword, "the workbook is password-protected and no password was declared"}
	}
	if !ok {
		return nil, &kindError{ErrWrongPassword, "the password declared for the workbook does not open it"}
	}

	size := int(declared)
	if err := sch.open(stream, size); err != nil {
		return nil, err
	}
	pkg := stream[8 : 8+size : 8+size]
	if !bytes.HasPrefix(pkg, []byte("PK")) {
		return nil, damaged("EncryptedPackage: the password is right, but what it decrypts to does not begin like a zip")
	}
	return pkg, nil
}

// checkStreams says what the file is when it is not an encrypted workbook.
func checkStreams(c *compoundFile) error {
	info, pkg := c.has("EncryptionInfo"), c.has("EncryptedPackage")
	switch {
	case info && pkg:
		return nil
	case info:
		return damaged("compound file: there is an EncryptionInfo stream but no EncryptedPackage")
	case c.anyEntryNamed("DRMEncryptedTransform") || c.anyEntryNamed("DRMEncryptedDataSpace") || c.anyEntryNamed("\tDRMContent"):
		return unsupported("the workbook is protected by rights management (IRM), not by a password")
	case pkg:
		return damaged("compound file: there is an EncryptedPackage stream but no EncryptionInfo")
	case c.has("Workbook") || c.has("Book"):
		return unsupported("the file is a workbook in the old .xls format, not an encrypted .xlsx")
	default:
		return unsupported("the file is a compound file with no EncryptedPackage stream; it is not an encrypted workbook")
	}
}

func parseEncryptionInfo(info []byte) (scheme, error) {
	if len(info) < 8 {
		return nil, damaged("EncryptionInfo: %d bytes long, too short for its version", len(info))
	}
	le := binary.LittleEndian
	major, minor := le.Uint16(info), le.Uint16(info[2:])
	switch {
	case major == 4 && minor == 4:
		return parseAgile(info[8:])
	case major >= 2 && major <= 4 && minor == 2:
		return parseStandard(info[8:])
	case (major == 3 || major == 4) && minor == 3:
		return nil, unsupported("the workbook uses extensible encryption (EncryptionInfo version %d.%d), whose cipher is in a third-party module", major, minor)
	case major == 1 && minor == 1:
		return nil, unsupported("the workbook uses 40-bit RC4 encryption (EncryptionInfo version 1.1)")
	default:
		return nil, unsupported("EncryptionInfo has version %d.%d; 2.2, 3.2, 4.2 (standard) and 4.4 (agile) are supported", major, minor)
	}
}

func utf16le(s string) []byte {
	var b []byte
	for _, u := range utf16.Encode([]rune(s)) {
		b = binary.LittleEndian.AppendUint16(b, u)
	}
	return b
}

// spinHash is the slow part of both schemes: H(salt + password), then spins
// times H(counter + previous).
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
