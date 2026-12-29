package workbook

// standard.go: standard encryption, [MS-OFFCRYPTO] 2.3.4.5 to 2.3.4.9, what
// Excel 2007 writes: AES in ECB mode, SHA-1 and a fixed 50,000 spins. It
// has no check of its own: a changed byte of the workbook decrypts to 16
// wrong bytes, which only the zip's checksums can notice.

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha1"
	"encoding/binary"
)

const standardSpins = 50000

type standard struct {
	keyLen       int
	salt         []byte
	verifier     []byte
	verifierHash []byte
	block        cipher.Block
}

// readStandard reads what follows the version and the outer copy of the
// flags.
func readStandard(b []byte) (*standard, error) {
	le := binary.LittleEndian
	if len(b) < 4 {
		return nil, damaged(inInfo, "it is cut short before its header's size")
	}
	n := le.Uint32(b)
	b = b[4:]
	if n < 32 || uint64(n) > uint64(len(b)) {
		return nil, damaged(inInfo, "a header of %d bytes does not fit the %d bytes that follow", n, len(b))
	}
	head, b := b[:n], b[n:]
	flags, algID, algHash, keyBits := le.Uint32(head), le.Uint32(head[8:]), le.Uint32(head[12:]), le.Uint32(head[16:])
	const fExternal, fAES = 0x10, 0x20
	switch {
	case flags&fExternal != 0:
		return nil, unread("encryption by a module of another maker (EncryptionHeader flags %#x)", flags)
	case algID == 0x6801:
		return nil, unread("RC4 CryptoAPI encryption with a %d-bit key", keyBits)
	case algID < 0x660E || algID > 0x6610:
		return nil, unread("the cipher %#x with a %d-bit key, where only AES is read", algID, keyBits)
	case algHash != 0x8004 && algHash != 0:
		return nil, unread("the hash %#x, where standard encryption is read with SHA-1 only", algHash)
	case flags&fAES == 0:
		return nil, damaged(inInfo, "the cipher is AES (%#x), and the flags %#x deny it", algID, flags)
	case keyBits != 128+64*(algID-0x660E):
		return nil, damaged(inInfo, "the cipher %#x does not go with a %d-bit key", algID, keyBits)
	}
	// The verifier: salt size, salt, verifier, hash size, verifier hash.
	if len(b) < 72 {
		return nil, damaged(inInfo, "the password's verifier is cut short at %d of 72 bytes", len(b))
	}
	if s := le.Uint32(b); s != 16 {
		return nil, damaged(inInfo, "the salt's size is %d, not 16", s)
	}
	if s := le.Uint32(b[36:]); s != sha1.Size {
		return nil, damaged(inInfo, "the verifier hash's size is %d, not %d", s, sha1.Size)
	}
	return &standard{keyLen: int(keyBits / 8), salt: b[4:20], verifier: b[20:36], verifierHash: b[40:72]}, nil
}

func (s *standard) unlock(password []byte) (bool, error) {
	final := hashOf(sha1.New, spinHash(sha1.New, s.salt, password, standardSpins), []byte{0, 0, 0, 0})
	var key []byte
	for _, pad := range []byte{0x36, 0x5C} {
		x := bytes.Repeat([]byte{pad}, 64)
		for i, v := range final {
			x[i] ^= v
		}
		key = append(key, hashOf(sha1.New, x)...)
	}
	block, err := aes.NewCipher(key[:s.keyLen])
	if err != nil {
		return false, err
	}
	s.block = block
	verifier, verifierHash := bytes.Clone(s.verifier), bytes.Clone(s.verifierHash)
	decryptECB(block, verifier)
	decryptECB(block, verifierHash)
	return bytes.Equal(hashOf(sha1.New, verifier), verifierHash[:sha1.Size]), nil
}

func (s *standard) open(stream []byte, size int) error {
	decryptECB(s.block, stream[8:8+ceilDiv(size, 16)*16])
	return nil
}

func decryptECB(block cipher.Block, b []byte) {
	for ; len(b) >= 16; b = b[16:] {
		block.Decrypt(b[:16], b[:16])
	}
}
