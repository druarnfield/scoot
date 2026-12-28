package workbook

// encrypted_build_test.go: encrypted workbooks made for the tests, for the
// cases no workbook made elsewhere covers.

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"unicode/utf16"
)

// The key derivations are the package's own, so these files alone prove
// nothing about them: the payroll workbooks and the real encrypted workbooks
// of proof/files.tsv do.

type namedStream struct {
	name string
	data []byte
}

// buildCFB writes a compound file with 512 or 4096-byte sectors. The FAT comes
// first (sector 0 on), then the DIFAT if one is needed, then everything else.
func buildCFB(ss int, streams ...namedStream) []byte {
	le := binary.LittleEndian
	var body []byte // sectors after the FAT and DIFAT
	var next []uint32
	add := func(data []byte) uint32 {
		if len(data) == 0 {
			return sectEndOfChain
		}
		start := uint32(len(next))
		n := ceilDiv(len(data), ss)
		for i := 1; i < n; i++ {
			next = append(next, start+uint32(i))
		}
		next = append(next, sectEndOfChain)
		body = append(body, data...)
		body = append(body, make([]byte, n*ss-len(data))...)
		return start
	}
	var mini, dir []byte
	var miniNext []uint32
	entry := func(name string, typ byte, right, child, start uint32, size int) {
		e := make([]byte, dirEntrySize)
		u := utf16.Encode([]rune(name))
		for i, v := range u {
			le.PutUint16(e[2*i:], v)
		}
		le.PutUint16(e[64:], uint16(2*len(u)+2))
		e[66], e[67] = typ, 1
		le.PutUint32(e[68:], noEntry)
		le.PutUint32(e[72:], right)
		le.PutUint32(e[76:], child)
		le.PutUint32(e[116:], start)
		le.PutUint64(e[120:], uint64(size))
		dir = append(dir, e...)
	}
	starts := make([]uint32, len(streams))
	for i, s := range streams {
		if len(s.data) >= miniCutoff {
			starts[i] = add(s.data)
			continue
		}
		starts[i] = uint32(len(miniNext))
		n := ceilDiv(len(s.data), miniSectorSize)
		for j := 1; j < n; j++ {
			miniNext = append(miniNext, starts[i]+uint32(j))
		}
		miniNext = append(miniNext, sectEndOfChain)
		mini = append(mini, s.data...)
		mini = append(mini, make([]byte, n*miniSectorSize-len(s.data))...)
	}
	miniStart := add(mini)
	var mf []byte
	for _, v := range miniNext {
		mf = le.AppendUint32(mf, v)
	}
	for len(mf)%ss != 0 {
		mf = le.AppendUint32(mf, sectFree)
	}
	mfStart := add(mf)
	starts = append(starts, miniStart)

	per := ss / 4
	nFAT, nDIFAT := 1, 0
	for {
		if nFAT > 109 {
			nDIFAT = ceilDiv(nFAT-109, per-1)
		}
		dirSectors := ceilDiv((len(streams)+1)*dirEntrySize, ss)
		if need := ceilDiv(len(next)+dirSectors+nFAT+nDIFAT, per); need > nFAT {
			nFAT = need
			continue
		}
		break
	}
	base := uint32(nFAT + nDIFAT)
	shift := func(s uint32) uint32 {
		if s >= sectEndOfChain {
			return s
		}
		return s + base
	}
	child := uint32(noEntry)
	if len(streams) > 0 {
		child = 1
	}
	entry("Root Entry", typeRoot, noEntry, child, shift(miniStart), len(mini))
	for i, s := range streams {
		right := uint32(i + 2)
		if i == len(streams)-1 {
			right = noEntry
		}
		start := starts[i]
		if len(s.data) >= miniCutoff {
			start = shift(start)
		}
		entry(s.name, typeStream, right, noEntry, start, len(s.data))
	}
	for len(dir)%ss != 0 {
		dir = append(dir, 0)
	}
	dirStart := add(dir)

	head := make([]byte, ss)
	copy(head, cfbMagic)
	major, sh := uint16(3), uint16(9)
	if ss == 4096 {
		major, sh = 4, 12
		le.PutUint32(head[40:], uint32(len(dir)/ss))
	}
	le.PutUint16(head[24:], 0x3E)
	le.PutUint16(head[26:], major)
	le.PutUint16(head[28:], 0xFFFE)
	le.PutUint16(head[30:], sh)
	le.PutUint16(head[32:], 6)
	le.PutUint32(head[44:], uint32(nFAT))
	le.PutUint32(head[48:], shift(dirStart))
	le.PutUint32(head[56:], miniCutoff)
	le.PutUint32(head[60:], shift(mfStart))
	le.PutUint32(head[64:], uint32(len(mf)/ss))
	le.PutUint32(head[68:], sectEndOfChain)
	le.PutUint32(head[72:], uint32(nDIFAT))
	if nDIFAT > 0 {
		le.PutUint32(head[68:], uint32(nFAT))
	}
	for i := 0; i < 109; i++ {
		v := uint32(sectFree)
		if i < nFAT {
			v = uint32(i)
		}
		le.PutUint32(head[76+4*i:], v)
	}
	var fat []byte
	for i := 0; i < nFAT; i++ {
		fat = le.AppendUint32(fat, 0xFFFFFFFD)
	}
	for i := 0; i < nDIFAT; i++ {
		fat = le.AppendUint32(fat, 0xFFFFFFFC)
	}
	for _, v := range next {
		fat = le.AppendUint32(fat, shift(v))
	}
	for len(fat) < nFAT*ss {
		fat = le.AppendUint32(fat, sectFree)
	}
	var difat []byte
	for d, f := 0, 109; d < nDIFAT; d++ {
		for i := 0; i < per-1; i++ {
			v := uint32(sectFree)
			if f < nFAT {
				v = uint32(f)
			}
			difat = le.AppendUint32(difat, v)
			f++
		}
		n := uint32(sectEndOfChain)
		if d < nDIFAT-1 {
			n = uint32(nFAT + d + 1)
		}
		difat = le.AppendUint32(difat, n)
	}
	return bytes.Join([][]byte{head, fat, difat, body}, nil)
}

func zeroPad(b []byte) []byte {
	return append(bytes.Clone(b), make([]byte, ceilDiv(len(b), 16)*16-len(b))...)
}

func encryptCBC(key, iv, b []byte) []byte {
	block, err := aes.NewCipher(key)
	if err != nil {
		panic(err)
	}
	out := zeroPad(b)
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(out, out)
	return out
}

func sizeField(n int) []byte { return binary.LittleEndian.AppendUint64(nil, uint64(n)) }

// counting gives n bytes that differ from one use (seed) to the next.
func counting(seed, n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(seed*31 + i*7)
	}
	return b
}

type agileOptions struct {
	pkgHash, pwHash string
	pkgBits, pwBits int
	spins           int
	saltSizeHmacKey bool // as the published text has it, not as Excel does
	sectorSize      int
	edit            func(xml string) string
}

func makeAgile(pkg []byte, password string, o agileOptions) []byte {
	pkgHash, pwHash := hashNamed(o.pkgHash), hashNamed(o.pwHash)
	pkgSize, pwSize := pkgHash().Size(), pwHash().Size()
	pkgSalt, pwSalt := counting(1, 16), counting(2, 16)
	pkgKey, input := counting(3, o.pkgBits/8), counting(4, 16)
	hmacKey := counting(5, pkgSize)
	if o.saltSizeHmacKey {
		hmacKey = hmacKey[:16]
	}

	stream := sizeField(len(pkg))
	for i := 0; i*segmentSize < len(pkg); i++ {
		iv := fit(hashOf(pkgHash, pkgSalt, binary.LittleEndian.AppendUint32(nil, uint32(i))), 16)
		stream = append(stream, encryptCBC(pkgKey, iv, pkg[i*segmentSize:min((i+1)*segmentSize, len(pkg))])...)
	}
	mac := hmac.New(pkgHash, hmacKey)
	mac.Write(stream)

	b64 := base64.StdEncoding.EncodeToString
	spun := spinHash(pwHash, pwSalt, utf16le(password), uint32(o.spins))
	hide := func(blockKey, v []byte) string {
		return b64(encryptCBC(fit(hashOf(pwHash, spun, blockKey), o.pwBits/8), pwSalt, v))
	}
	seal := func(blockKey, v []byte) string {
		return b64(encryptCBC(pkgKey, fit(hashOf(pkgHash, pkgSalt, blockKey), 16), v))
	}
	params := func(name string, bits, size int, salt []byte) string {
		return fmt.Sprintf(`saltSize="16" blockSize="16" keyBits="%d" hashSize="%d" cipherAlgorithm="AES" cipherChaining="ChainingModeCBC" hashAlgorithm="%s" saltValue="%s"`, bits, size, name, b64(salt))
	}
	x := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\r\n" +
		`<encryption xmlns="http://schemas.microsoft.com/office/2006/encryption" xmlns:p="http://schemas.microsoft.com/office/2006/keyEncryptor/password">` +
		`<keyData ` + params(o.pkgHash, o.pkgBits, pkgSize, pkgSalt) + `/>` +
		`<dataIntegrity encryptedHmacKey="` + seal(blockHmacKey, hmacKey) + `" encryptedHmacValue="` + seal(blockHmacValue, mac.Sum(nil)) + `"/>` +
		`<keyEncryptors><keyEncryptor uri="http://schemas.microsoft.com/office/2006/keyEncryptor/password">` +
		fmt.Sprintf(`<p:encryptedKey spinCount="%d" `, o.spins) + params(o.pwHash, o.pwBits, pwSize, pwSalt) +
		` encryptedVerifierHashInput="` + hide(blockVerifierInput, input) +
		`" encryptedVerifierHashValue="` + hide(blockVerifierHash, hashOf(pwHash, input)) +
		`" encryptedKeyValue="` + hide(blockKeyValue, pkgKey) + `"/></keyEncryptor></keyEncryptors></encryption>`
	if o.edit != nil {
		x = o.edit(x)
	}
	info := append([]byte{4, 0, 4, 0, 0x40, 0, 0, 0}, x...)
	if o.sectorSize == 0 {
		o.sectorSize = 512
	}
	return buildCFB(o.sectorSize, namedStream{"EncryptedPackage", stream}, namedStream{"EncryptionInfo", info})
}

// standardInfo builds an EncryptionInfo stream of version 3.2.
func standardInfo(flags, algID, algHash uint32, bits int, salt, verifier, verifierHash []byte) []byte {
	le := binary.LittleEndian
	b := []byte{3, 0, 2, 0}
	b = le.AppendUint32(b, flags)
	name := utf16le("Microsoft Enhanced RSA and AES Cryptographic Provider\x00")
	b = le.AppendUint32(b, uint32(32+len(name)))
	for _, v := range []uint32{flags, 0, algID, algHash, uint32(bits), 0x18, 0, 0} {
		b = le.AppendUint32(b, v)
	}
	b = append(b, name...)
	b = le.AppendUint32(b, 16)
	b = append(append(b, salt...), verifier...)
	b = le.AppendUint32(b, 20)
	return append(b, verifierHash...)
}

func makeStandard(pkg []byte, password string, bits int) []byte {
	salt, verifier := counting(6, 16), counting(7, 16)
	s := &standard{keyLen: bits / 8, salt: salt, verifier: verifier, verifierHash: make([]byte, 32)}
	if _, err := s.unlock(utf16le(password)); err != nil { // for the key only
		panic(err)
	}
	ecb := func(b []byte) []byte {
		out := zeroPad(b)
		for i := 0; i < len(out); i += 16 {
			s.block.Encrypt(out[i:], out[i:])
		}
		return out
	}
	hash := sha1.Sum(verifier)
	info := standardInfo(0x24, uint32(0x660E+(bits-128)/64), 0x8004, bits, salt, ecb(verifier), ecb(hash[:]))
	return buildCFB(512, namedStream{"EncryptedPackage", append(sizeField(len(pkg)), ecb(pkg)...)}, namedStream{"EncryptionInfo", info})
}
