package xmlatest

// The server side of NTLMv2 and of NTLM session security, written from
// [MS-NLMP] for the fake alone. It shares no code with the client, so a login
// or a sealed frame that passes here was checked by a second implementation.

import (
	"bytes"
	"crypto/hmac"
	"crypto/md5"
	"crypto/rand"
	"crypto/rc4"
	"encoding/binary"
	"errors"
	"hash"
	"math/bits"
	"strings"
	"time"
	"unicode/utf16"
)

// The NEGOTIATE flags the fake reads ([MS-NLMP] 2.2.2.5).
const (
	flagSeal    = 0x00000020
	flagKeyExch = 0x40000000
)

// challengeFlags is the flag word SSAS 2022 sent in its CHALLENGE when the
// client asked for sealing (the run log on prototype/xmla-ntlm-probe).
const challengeFlags = 0xe28a8235

var ntlmSignature = []byte("NTLMSSP\x00")

func utf16le(s string) []byte {
	units := utf16.Encode([]rune(s))
	out := make([]byte, 0, 2*len(units))
	for _, u := range units {
		out = binary.LittleEndian.AppendUint16(out, u)
	}
	return out
}

func fromUTF16le(b []byte) string {
	units := make([]uint16, len(b)/2)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(b[2*i:])
	}
	return string(utf16.Decode(units))
}

func hmacMD5(key []byte, parts ...[]byte) []byte {
	h := hmac.New(md5.New, key)
	for _, p := range parts {
		h.Write(p)
	}
	return h.Sum(nil)
}

// md4 is RFC 1320. The standard library has no MD4, and the NT hash is one
// ([MS-NLMP] 3.3.2, NTOWFv2).
func md4(msg []byte) []byte {
	s := [4]uint32{0x67452301, 0xefcdab89, 0x98badcfe, 0x10325476}
	padded := append(append([]byte{}, msg...), 0x80)
	for len(padded)%64 != 56 {
		padded = append(padded, 0)
	}
	padded = binary.LittleEndian.AppendUint64(padded, uint64(len(msg))*8)

	rounds := [3]struct {
		add    uint32
		order  [16]int
		shifts [4]int
	}{
		{0, [16]int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}, [4]int{3, 7, 11, 19}},
		{0x5a827999, [16]int{0, 4, 8, 12, 1, 5, 9, 13, 2, 6, 10, 14, 3, 7, 11, 15}, [4]int{3, 5, 9, 13}},
		{0x6ed9eba1, [16]int{0, 8, 4, 12, 2, 10, 6, 14, 1, 9, 5, 13, 3, 11, 7, 15}, [4]int{3, 9, 11, 15}},
	}
	for ; len(padded) > 0; padded = padded[64:] {
		var x [16]uint32
		for i := range x {
			x[i] = binary.LittleEndian.Uint32(padded[4*i:])
		}
		a, b, c, d := s[0], s[1], s[2], s[3]
		for r, round := range rounds {
			for i, k := range round.order {
				var f uint32
				switch r {
				case 0:
					f = b&c | ^b&d
				case 1:
					f = b&c | b&d | c&d
				default:
					f = b ^ c ^ d
				}
				a = bits.RotateLeft32(a+f+x[k]+round.add, round.shifts[i%4])
				a, b, c, d = d, a, b, c
			}
		}
		s[0], s[1], s[2], s[3] = s[0]+a, s[1]+b, s[2]+c, s[3]+d
	}
	out := make([]byte, 0, 16)
	for _, v := range s {
		out = binary.LittleEndian.AppendUint32(out, v)
	}
	return out
}

// newChallenge builds a CHALLENGE message ([MS-NLMP] 2.2.1.2) around a fresh
// server challenge.
func newChallenge(flags uint32) (message, serverChallenge []byte) {
	serverChallenge = make([]byte, 8)
	_, _ = rand.Read(serverChallenge)

	name := utf16le(Domain)
	var info []byte
	pair := func(id uint16, value []byte) {
		info = binary.LittleEndian.AppendUint16(info, id)
		info = binary.LittleEndian.AppendUint16(info, uint16(len(value)))
		info = append(info, value...)
	}
	pair(2, name)                 // MsvAvNbDomainName
	pair(1, name)                 // MsvAvNbComputerName
	pair(4, utf16le("fake"))      // MsvAvDnsDomainName
	pair(3, utf16le("fake"))      // MsvAvDnsComputerName
	pair(7, fileTime(time.Now())) // MsvAvTimestamp
	pair(0, nil)                  // MsvAvEOL

	const header = 56
	m := make([]byte, header)
	copy(m, ntlmSignature)
	binary.LittleEndian.PutUint32(m[8:], 2)
	putField(m[12:], len(name), header)
	binary.LittleEndian.PutUint32(m[20:], flags)
	copy(m[24:], serverChallenge)
	putField(m[40:], len(info), header+len(name))
	m[48], m[49] = 10, 0 // version 10.0 build 20348, NTLM revision 15
	binary.LittleEndian.PutUint16(m[50:], 20348)
	m[55] = 15
	m = append(append(m, name...), info...)
	return m, serverChallenge
}

func fileTime(t time.Time) []byte {
	ft := uint64(t.UnixNano())/100 + 116444736000000000
	return binary.LittleEndian.AppendUint64(nil, ft)
}

func putField(b []byte, length, offset int) {
	binary.LittleEndian.PutUint16(b[0:], uint16(length))
	binary.LittleEndian.PutUint16(b[2:], uint16(length))
	binary.LittleEndian.PutUint32(b[4:], uint32(offset))
}

func field(m []byte, at int) ([]byte, error) {
	if len(m) < at+8 {
		return nil, errors.New("the AUTHENTICATE message is too short")
	}
	length := int(binary.LittleEndian.Uint16(m[at:]))
	offset := int(binary.LittleEndian.Uint32(m[at+4:]))
	if offset+length > len(m) {
		return nil, errors.New("an AUTHENTICATE field runs past the message")
	}
	return m[offset : offset+length], nil
}

// checkAuthenticate verifies an AUTHENTICATE message ([MS-NLMP] 2.2.1.3)
// against the fake's one account, as a server does in 3.2.5.1.2, and returns
// the exported session key.
func checkAuthenticate(m, serverChallenge []byte, flags uint32) (key []byte, err error) {
	if len(m) < 64 || !bytes.Equal(m[:8], ntlmSignature) || binary.LittleEndian.Uint32(m[8:]) != 3 {
		return nil, errors.New("not an AUTHENTICATE message")
	}
	var fields [4][]byte // NtChallengeResponse, DomainName, UserName, EncryptedRandomSessionKey
	for i, at := range []int{20, 28, 36, 52} {
		if fields[i], err = field(m, at); err != nil {
			return nil, err
		}
	}
	response, domain, user, encryptedKey := fields[0], fromUTF16le(fields[1]), fromUTF16le(fields[2]), fields[3]

	known := strings.EqualFold(user, User) && strings.EqualFold(domain, Domain) ||
		strings.EqualFold(user, User+"@"+Domain) && domain == ""
	if !known {
		return nil, errors.New("unknown user")
	}
	if len(response) < 16 {
		return nil, errors.New("the NTLMv2 response is too short")
	}

	// NTOWFv2, then the proof over the server challenge and the client's blob.
	ntowf := hmacMD5(md4(utf16le(Password)), utf16le(strings.ToUpper(user)+domain))
	proof, blob := response[:16], response[16:]
	if !hmac.Equal(proof, hmacMD5(ntowf, serverChallenge, blob)) {
		return nil, errors.New("wrong password")
	}

	// For NTLMv2 the key exchange key is the session base key.
	key = hmacMD5(ntowf, proof)
	if flags&flagKeyExch != 0 {
		if len(encryptedKey) != 16 {
			return nil, errors.New("no encrypted session key")
		}
		c, _ := rc4.NewCipher(key)
		key = make([]byte, 16)
		c.XORKeyStream(key, encryptedKey)
	}
	return key, nil
}

// half is one direction of NTLM session security ([MS-NLMP] 3.4) with
// extended session security and a 128-bit key.
type half struct {
	mac    hash.Hash // HMAC-MD5 under the signing key
	stream *rc4.Cipher
	seq    uint32

	// seqBytes, sum and sig are kept so that a signature allocates nothing.
	seqBytes [4]byte
	sum      [md5.Size]byte
	sig      [16]byte
}

func newHalf(key []byte, from string) *half {
	magic := func(what string) []byte {
		sum := md5.Sum([]byte(string(key) + "session key to " + from + " " + what + " key magic constant\x00"))
		return sum[:]
	}
	stream, _ := rc4.NewCipher(magic("sealing"))
	return &half{mac: hmac.New(md5.New, magic("signing")), stream: stream}
}

// signature is the 16-byte NTLMSSP_MESSAGE_SIGNATURE of 3.4.4.2 of a message
// whose checksum was just taken and whose data has been through the stream.
// It moves the sequence number on, and is valid until the next one.
func (h *half) signature() []byte {
	h.seq++
	h.stream.XORKeyStream(h.sum[:8], h.sum[:8])
	binary.LittleEndian.PutUint32(h.sig[:], 1)
	copy(h.sig[4:], h.sum[:8])
	copy(h.sig[12:], h.seqBytes[:])
	return h.sig[:]
}

// checksum takes the HMAC of the next message's plaintext.
func (h *half) checksum(plain []byte) {
	binary.LittleEndian.PutUint32(h.seqBytes[:], h.seq)
	h.mac.Reset()
	h.mac.Write(h.seqBytes[:])
	h.mac.Write(plain)
	h.mac.Sum(h.sum[:0])
}

// session is the fake's security context after a login.
type session struct {
	in, out *half
}

func newSession(key []byte) *session {
	return &session{in: newHalf(key, "client-to-server"), out: newHalf(key, "server-to-client")}
}

// seal returns a frame's ciphertext, and its token until the next seal.
func (s *session) seal(plain []byte) (data, token []byte) {
	data = bytes.Clone(plain)
	return data, s.sealInPlace(data)
}

// sealInPlace puts the ciphertext of plain in its place and returns the
// token, which is valid until the next seal.
func (s *session) sealInPlace(plain []byte) (token []byte) {
	s.out.checksum(plain)
	s.out.stream.XORKeyStream(plain, plain)
	return s.out.signature()
}

func (s *session) unseal(data, token []byte) ([]byte, error) {
	plain := make([]byte, len(data))
	s.in.stream.XORKeyStream(plain, data)
	s.in.checksum(plain)
	if !hmac.Equal(token, s.in.signature()) {
		return nil, errors.New("a frame from the client failed to unseal")
	}
	return plain, nil
}
