package xmla

// NTLM: the login tokens, and the seal of [MS-NLMP] 3.4.

import (
	"crypto/hmac"
	"crypto/md5"
	"crypto/rc4"
	"encoding/binary"
	"errors"
	"strconv"

	"github.com/Azure/go-ntlmssp"
)

// The NEGOTIATE flags the seal depends on ([MS-NLMP] 2.2.2.5).
const (
	ntlmSign                    = 0x00000010
	ntlmSeal                    = 0x00000020
	ntlmExtendedSessionSecurity = 0x00080000
	ntlm128                     = 0x20000000
	ntlmKeyExch                 = 0x40000000
	ntlm56                      = 0x80000000
)

// ntlmMaxChunk is the plaintext per sealed frame: the reference client's
// size, which SSAS 2022 was seen to accept. Any size that fits the frame's
// 16-bit field is within [MS-SSAS] 2.1.3.
const ntlmMaxChunk = 2888

// ntlmMechanism is the client side of an NTLMv2 login: NEGOTIATE out,
// CHALLENGE in, AUTHENTICATE out ([MS-NLMP] 3.1.5.1). The tokens are
// Azure/go-ntlmssp's as they come.
type ntlmMechanism struct {
	user, password string // the user as DOMAIN\user or user@domain

	negotiate []byte
	key       []byte // the exported session key
	flags     uint32 // the flags of the AUTHENTICATE message
	done      bool
}

func (m *ntlmMechanism) Next(in []byte) (out []byte, done bool, err error) {
	if m.negotiate == nil {
		m.negotiate, err = ntlmssp.NewNegotiateMessageWithOptions(ntlmssp.NegotiateMessageOptions{RequestSealing: true})
		return m.negotiate, false, err
	}
	if m.done {
		return nil, false, errors.New("the NTLM login is already complete")
	}
	out, err = ntlmssp.NewAuthenticateMessage(in, m.user, m.password, &ntlmssp.AuthenticateMessageOptions{
		ExportedSessionKey: &m.key,
		RequireSealing:     true,
		NegotiateMessage:   m.negotiate,
	})
	if err != nil {
		return nil, false, err
	}
	// NegotiateFlags sits at offset 60 of AUTHENTICATE ([MS-NLMP] 2.2.1.3).
	m.flags = binary.LittleEndian.Uint32(out[60:])
	m.done = true
	return out, true, nil
}

func (m *ntlmMechanism) Sealer() (sealer, error) {
	if !m.done {
		return nil, errors.New("the NTLM login is not complete")
	}
	return newNTLMSealer(m.key, m.flags, true)
}

// ntlmSealer is NTLM session security for a connection-oriented context with
// extended session security ([MS-NLMP] 3.4): one RC4 stream, one signing key
// and one sequence number for each direction, kept for the life of the
// connection.
type ntlmSealer struct {
	send, recv ntlmHalf
	keyExch    bool
}

type ntlmHalf struct {
	signKey []byte
	stream  *rc4.Cipher
	seq     uint32
}

// newNTLMSealer derives the keys of [MS-NLMP] 3.4.5 from the exported session
// key. It refuses a context that did not negotiate confidentiality: nothing
// is ever sent under a context that would only sign. The initiator is the
// client.
func newNTLMSealer(sessionKey []byte, flags uint32, initiator bool) (*ntlmSealer, error) {
	if flags&ntlmSeal == 0 {
		return nil, errors.New("confidentiality was not negotiated (no NTLMSSP_NEGOTIATE_SEAL); refusing to send anything unsealed")
	}
	if flags&ntlmSign == 0 || flags&ntlmExtendedSessionSecurity == 0 {
		return nil, errors.New("the NTLM context has no signing with extended session security; refusing to seal with it")
	}
	if len(sessionKey) != 16 {
		return nil, errors.New("the NTLM login gave no 16-byte session key")
	}
	const client, server = "client-to-server", "server-to-client"
	out, in := client, server
	if !initiator {
		out, in = server, client
	}
	s := &ntlmSealer{keyExch: flags&ntlmKeyExch != 0}
	var err error
	if s.send, err = newNTLMHalf(sessionKey, flags, out); err != nil {
		return nil, err
	}
	if s.recv, err = newNTLMHalf(sessionKey, flags, in); err != nil {
		return nil, err
	}
	return s, nil
}

// newNTLMHalf is SIGNKEY and SEALKEY of [MS-NLMP] 3.4.5.2 and 3.4.5.3 for
// one direction.
func newNTLMHalf(sessionKey []byte, flags uint32, direction string) (ntlmHalf, error) {
	derive := func(key []byte, what string) []byte {
		h := md5.New()
		h.Write(key)
		h.Write([]byte("session key to " + direction + " " + what + " key magic constant\x00"))
		return h.Sum(nil)
	}
	sealKey := sessionKey
	switch {
	case flags&ntlm128 != 0:
	case flags&ntlm56 != 0:
		sealKey = sessionKey[:7]
	default:
		sealKey = sessionKey[:5]
	}
	stream, err := rc4.NewCipher(derive(sealKey, "sealing"))
	if err != nil {
		return ntlmHalf{}, err
	}
	return ntlmHalf{signKey: derive(sessionKey, "signing"), stream: stream}, nil
}

// signature is the NTLMSSP_MESSAGE_SIGNATURE of [MS-NLMP] 3.4.4.2 for the
// next message in this direction: version 1, the first 8 bytes of
// HMAC_MD5(SigningKey, SeqNum | Message), and SeqNum. With key exchange the
// checksum is encrypted with the direction's stream, after the message.
func (h *ntlmHalf) signature(plain []byte, keyExch bool) []byte {
	sig := make([]byte, 16)
	binary.LittleEndian.PutUint32(sig[0:], 1)
	binary.LittleEndian.PutUint32(sig[12:], h.seq)
	mac := hmac.New(md5.New, h.signKey)
	mac.Write(sig[12:16])
	mac.Write(plain)
	copy(sig[4:12], mac.Sum(nil)[:8])
	if keyExch {
		h.stream.XORKeyStream(sig[4:12], sig[4:12])
	}
	h.seq++
	return sig
}

// Seal is [MS-NLMP] 3.4.3: the message through RC4, then its signature.
func (s *ntlmSealer) Seal(plain []byte) (data, token []byte, err error) {
	data = make([]byte, len(plain))
	s.send.stream.XORKeyStream(data, plain)
	return data, s.send.signature(plain, s.keyExch), nil
}

// Unseal decrypts in place. A token that differs in its checksum or in its
// sequence number fails.
func (s *ntlmSealer) Unseal(data, token []byte) ([]byte, error) {
	s.recv.stream.XORKeyStream(data, data)
	seq := s.recv.seq
	if !hmac.Equal(token, s.recv.signature(data, s.keyExch)) {
		return nil, errors.New("the NTLM signature or sequence number (expected " + strconv.FormatUint(uint64(seq), 10) + ") does not match")
	}
	return data, nil
}

func (s *ntlmSealer) MaxChunk() int { return ntlmMaxChunk }
