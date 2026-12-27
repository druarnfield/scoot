package ooxmlcrypt

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"encoding/base64"
	"encoding/binary"
	"encoding/xml"
	"hash"
	"strings"
)

// Agile encryption, [MS-OFFCRYPTO] 2.3.4.10 to 2.3.4.15: what Excel 2010 and
// later write. An XML descriptor names the algorithms twice: once for the
// package (keyData), once for the key made from the password (encryptedKey).
// The published text says the two hashes MUST be the same; Excel for Mac writes
// SHA1 for the package and SHA512 for the password, so each is used where it is
// declared.

// maxSpins is the published upper limit of spinCount.
const maxSpins = 10_000_000

const segmentSize = 4096

// The block keys: constants that make each derived key or IV a different one.
var (
	blockVerifierInput = []byte{0xfe, 0xa7, 0xd2, 0x76, 0x3b, 0x4b, 0x9e, 0x79}
	blockVerifierHash  = []byte{0xd7, 0xaa, 0x0f, 0x6d, 0x30, 0x61, 0x34, 0x4e}
	blockKeyValue      = []byte{0x14, 0x6e, 0x0b, 0xe7, 0xab, 0xac, 0xd0, 0xd6}
	blockHmacKey       = []byte{0x5f, 0xb2, 0xad, 0x01, 0x0c, 0xb9, 0xe1, 0xf6}
	blockHmacValue     = []byte{0xa0, 0x67, 0x7f, 0x02, 0xb2, 0x2c, 0x84, 0x33}
)

type cipherXML struct {
	SaltSize        uint32 `xml:"saltSize,attr"`
	BlockSize       uint32 `xml:"blockSize,attr"`
	KeyBits         uint32 `xml:"keyBits,attr"`
	HashSize        uint32 `xml:"hashSize,attr"`
	CipherAlgorithm string `xml:"cipherAlgorithm,attr"`
	CipherChaining  string `xml:"cipherChaining,attr"`
	HashAlgorithm   string `xml:"hashAlgorithm,attr"`
	SaltValue       string `xml:"saltValue,attr"`
}

type descriptorXML struct {
	XMLName       xml.Name   `xml:"http://schemas.microsoft.com/office/2006/encryption encryption"`
	KeyData       *cipherXML `xml:"keyData"`
	DataIntegrity *struct {
		HmacKey   string `xml:"encryptedHmacKey,attr"`
		HmacValue string `xml:"encryptedHmacValue,attr"`
	} `xml:"dataIntegrity"`
	Encryptors []struct {
		URI      string `xml:"uri,attr"`
		Password *struct {
			cipherXML
			SpinCount     uint32 `xml:"spinCount,attr"`
			VerifierInput string `xml:"encryptedVerifierHashInput,attr"`
			VerifierHash  string `xml:"encryptedVerifierHashValue,attr"`
			KeyValue      string `xml:"encryptedKeyValue,attr"`
		} `xml:"http://schemas.microsoft.com/office/2006/keyEncryptor/password encryptedKey"`
	} `xml:"keyEncryptors>keyEncryptor"`
}

// cipherParams is a checked cipherXML.
type cipherParams struct {
	newHash func() hash.Hash
	keyLen  int
	salt    []byte
}

type agile struct {
	pkg, pw                               cipherParams
	spins                                 uint32
	verifierInput, verifierHash, keyValue []byte // encrypted
	hmacKey, hmacValue                    []byte // encrypted
	block                                 cipher.Block
}

func parseAgile(b []byte) (*agile, error) {
	var d descriptorXML
	if err := xml.Unmarshal(b, &d); err != nil {
		return nil, damaged("EncryptionInfo: the XML descriptor cannot be read: %v", err)
	}
	if d.KeyData == nil {
		return nil, damaged("EncryptionInfo: the descriptor has no keyData")
	}
	a := &agile{}
	var err error
	if a.pkg, err = d.KeyData.check("keyData"); err != nil {
		return nil, err
	}
	var others []string
	for _, e := range d.Encryptors {
		p := e.Password
		if p == nil {
			others = append(others, e.URI)
			continue
		}
		if a.pw, err = p.check("encryptedKey"); err != nil {
			return nil, err
		}
		if p.SpinCount > maxSpins {
			return nil, damaged("EncryptionInfo: spinCount is %d; the format allows at most %d", p.SpinCount, maxSpins)
		}
		a.spins = p.SpinCount
		// An input of saltSize bytes, a hash and a key, each padded to whole blocks.
		if a.verifierInput, err = blob("encryptedVerifierHashInput", p.VerifierInput, len(a.pw.salt)); err != nil {
			return nil, err
		}
		if a.verifierHash, err = blob("encryptedVerifierHashValue", p.VerifierHash, int(p.HashSize)); err != nil {
			return nil, err
		}
		if a.keyValue, err = blob("encryptedKeyValue", p.KeyValue, a.pkg.keyLen); err != nil {
			return nil, err
		}
		break
	}
	switch {
	case a.keyValue == nil && len(others) > 0:
		return nil, unsupported("the workbook has no password to open it with; its key is held by %s", strings.Join(others, ", "))
	case a.keyValue == nil:
		return nil, damaged("EncryptionInfo: the descriptor has no password key encryptor")
	case d.DataIntegrity == nil:
		// The schema lets it be absent, but Office always writes it, and a
		// package without it cannot be told from one that was changed.
		return nil, damaged("EncryptionInfo: the descriptor has no dataIntegrity, so the package cannot be checked")
	}
	// The published text makes the HMAC key saltSize bytes; Excel makes it as
	// long as the hash. HMAC pads a short key with zeros, as the blob is
	// padded, so taking up to a hash's length is right for both.
	if a.hmacKey, err = blob("encryptedHmacKey", d.DataIntegrity.HmacKey, 1); err != nil {
		return nil, err
	}
	a.hmacValue, err = blob("encryptedHmacValue", d.DataIntegrity.HmacValue, int(d.KeyData.HashSize))
	return a, err
}

func (x *cipherXML) check(where string) (p cipherParams, err error) {
	p.newHash = hashNamed(x.HashAlgorithm)
	switch {
	case x.CipherAlgorithm != "AES":
		return p, unsupported("the workbook uses the cipher %.40q (%s); only AES is supported", x.CipherAlgorithm, where)
	case x.CipherChaining != "ChainingModeCBC":
		return p, unsupported("the workbook uses the cipher mode %.40q (%s); only ChainingModeCBC is supported", x.CipherChaining, where)
	case p.newHash == nil:
		return p, unsupported("the workbook uses the hash %.40q (%s); SHA1, SHA256, SHA384 and SHA512 are supported", x.HashAlgorithm, where)
	case x.KeyBits != 128 && x.KeyBits != 192 && x.KeyBits != 256:
		return p, damaged("EncryptionInfo: %s: AES has no %d-bit key", where, x.KeyBits)
	case x.BlockSize != aes.BlockSize:
		return p, damaged("EncryptionInfo: %s: the AES block size is given as %d, not 16", where, x.BlockSize)
	case int64(x.HashSize) != int64(p.newHash().Size()):
		return p, damaged("EncryptionInfo: %s: the hash size of %s is given as %d", where, x.HashAlgorithm, x.HashSize)
	}
	p.keyLen = int(x.KeyBits / 8)
	p.salt, err = base64.StdEncoding.DecodeString(x.SaltValue)
	if err != nil {
		return p, damaged("EncryptionInfo: %s: saltValue is not base64: %v", where, err)
	}
	if len(p.salt) == 0 || int64(len(p.salt)) != int64(x.SaltSize) {
		return p, damaged("EncryptionInfo: %s: saltValue is %d bytes long and saltSize is %d", where, len(p.salt), x.SaltSize)
	}
	return p, nil
}

// blob decodes an encrypted value and checks that it is whole blocks and holds
// at least want bytes.
func blob(name, s string, want int) ([]byte, error) {
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, damaged("EncryptionInfo: %s is not base64: %v", name, err)
	}
	if len(b)%aes.BlockSize != 0 || len(b) < want {
		return nil, damaged("EncryptionInfo: %s is %d bytes long; it must be whole blocks of 16 and hold %d", name, len(b), want)
	}
	return b, nil
}

// fit cuts b to n bytes, or pads it with 0x36.
func fit(b []byte, n int) []byte {
	out := bytes.Repeat([]byte{0x36}, n)
	copy(out, b)
	return out
}

func decryptCBC(block cipher.Block, iv, b []byte) []byte {
	out := make([]byte, len(b))
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(out, b)
	return out
}

func (a *agile) unlock(password []byte) (bool, error) {
	spun := spinHash(a.pw.newHash, a.pw.salt, password, a.spins)
	iv := fit(a.pw.salt, aes.BlockSize)
	reveal := func(blockKey, value []byte) ([]byte, error) {
		block, err := aes.NewCipher(fit(hashOf(a.pw.newHash, spun, blockKey), a.pw.keyLen))
		if err != nil {
			return nil, err
		}
		return decryptCBC(block, iv, value), nil
	}
	input, err := reveal(blockVerifierInput, a.verifierInput)
	if err != nil {
		return false, err
	}
	want, err := reveal(blockVerifierHash, a.verifierHash)
	if err != nil {
		return false, err
	}
	got := hashOf(a.pw.newHash, input[:len(a.pw.salt)])
	if !bytes.Equal(got, want[:len(got)]) {
		return false, nil
	}
	key, err := reveal(blockKeyValue, a.keyValue)
	if err != nil {
		return false, err
	}
	a.block, err = aes.NewCipher(key[:a.pkg.keyLen])
	return err == nil, err
}

func (a *agile) open(stream []byte, size int) error {
	iv := func(blockKey []byte) []byte {
		return fit(hashOf(a.pkg.newHash, a.pkg.salt, blockKey), aes.BlockSize)
	}
	// The HMAC is over the stream as it is stored, its size field included, so
	// nothing is decrypted before it is known to be what was written.
	key := decryptCBC(a.block, iv(blockHmacKey), a.hmacKey)
	want := decryptCBC(a.block, iv(blockHmacValue), a.hmacValue)
	mac := hmac.New(a.pkg.newHash, key[:min(len(key), a.pkg.newHash().Size())])
	mac.Write(stream)
	if !hmac.Equal(mac.Sum(nil), want[:mac.Size()]) {
		return damaged("EncryptedPackage: the encrypted package is damaged: its contents do not match the integrity check (HMAC) stored with it")
	}
	data := stream[8 : 8+ceilDiv(size, 16)*16]
	for i := uint32(0); len(data) > 0; i++ {
		seg := data[:min(segmentSize, len(data))]
		cipher.NewCBCDecrypter(a.block, iv(binary.LittleEndian.AppendUint32(nil, i))).CryptBlocks(seg, seg)
		data = data[len(seg):]
	}
	return nil
}
