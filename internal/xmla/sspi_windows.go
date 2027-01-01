//go:build windows

package xmla

// A spike for #558, on a throwaway branch: a mechanism and a sealer over
// Windows' own security interface (SSPI), with the running account's
// credential. It is written to be traced, not shipped: every call says what
// it was given and what came back.

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"syscall"
	"unsafe"
)

var (
	secur32                       = syscall.NewLazyDLL("secur32.dll")
	procAcquireCredentialsHandle  = secur32.NewProc("AcquireCredentialsHandleW")
	procInitializeSecurityContext = secur32.NewProc("InitializeSecurityContextW")
	procQueryContextAttributes    = secur32.NewProc("QueryContextAttributesW")
	procEncryptMessage            = secur32.NewProc("EncryptMessage")
	procDecryptMessage            = secur32.NewProc("DecryptMessage")
	procDeleteSecurityContext     = secur32.NewProc("DeleteSecurityContext")
	procFreeCredentialsHandle     = secur32.NewProc("FreeCredentialsHandle")
	procFreeContextBuffer         = secur32.NewProc("FreeContextBuffer")
)

const (
	secpkgCredOutbound = 2
	securityNativeDrep = 0x10

	iscReqDelegate        = 0x1
	iscReqMutualAuth      = 0x2
	iscReqReplayDetect    = 0x4
	iscReqSequenceDetect  = 0x8
	iscReqConfidentiality = 0x10
	iscReqConnection      = 0x800
	iscReqIntegrity       = 0x10000

	secEOK                  = 0
	secIContinueNeeded      = 0x00090312
	secICompleteNeeded      = 0x00090313
	secICompleteAndContinue = 0x00090314

	secbufferData    = 1
	secbufferToken   = 2
	secbufferPadding = 9

	secpkgAttrSizes           = 0
	secpkgAttrNames           = 1
	secpkgAttrPackageInfo     = 10
	secpkgAttrNegotiationInfo = 12
	secpkgAttrFlags           = 14
)

var iscFlagNames = []struct {
	bit  uint32
	name string
}{
	{iscReqDelegate, "DELEGATE"}, {iscReqMutualAuth, "MUTUAL_AUTH"}, {iscReqReplayDetect, "REPLAY_DETECT"},
	{iscReqSequenceDetect, "SEQUENCE_DETECT"}, {iscReqConfidentiality, "CONFIDENTIALITY"},
	{0x20, "USE_SESSION_KEY"}, {0x800, "CONNECTION"}, {0x10000, "INTEGRITY"}, {0x20000, "IDENTIFY"},
	{0x40000, "NULL_SESSION"}, {0x1000, "USED_SUPPLIED_CREDS"}, {0x2000, "ALLOCATED_MEMORY"},
}

func flagNames(v uint32, names []struct {
	bit  uint32
	name string
}) string {
	var out []string
	rest := v
	for _, f := range names {
		if v&f.bit != 0 {
			out = append(out, f.name)
			rest &^= f.bit
		}
	}
	if rest != 0 {
		out = append(out, fmt.Sprintf("other 0x%x", rest))
	}
	return fmt.Sprintf("0x%08x (%s)", v, strings.Join(out, " "))
}

type secHandle struct{ lower, upper uintptr }

type secBuffer struct {
	cb  uint32
	typ uint32
	buf *byte
}

type secBufferDesc struct {
	version uint32
	count   uint32
	buffers *secBuffer
}

type secSizes struct{ maxToken, maxSignature, blockSize, securityTrailer uint32 }

type secPkgInfo struct {
	capabilities uint32
	version      uint16
	rpcid        uint16
	maxToken     uint32
	name         *uint16
	comment      *uint16
}

func status(r uintptr) uint32 { return uint32(r) }

func utf16String(p *uint16) string {
	if p == nil {
		return ""
	}
	var u []uint16
	for ; *p != 0; p = (*uint16)(unsafe.Add(unsafe.Pointer(p), 2)) {
		u = append(u, *p)
	}
	return syscall.UTF16ToString(u)
}

// sspiMechanism is the client side of a login through SSPI as the account
// the process runs as.
type sspiMechanism struct {
	pkg    string // "Negotiate" or "NTLM"
	target string // the target name, or empty for none (a NULL pointer)
	req    uint32 // the context requirements asked for
	// padOffer is the size of the padding buffer given to EncryptMessage; a
	// negative value gives cbBlockSize.
	padOffer int
	chunk    int // the plaintext per frame; 0 is ntlmMaxChunk
	// tamper, on the first frame received: "flip" changes one bit of the
	// data, "swap" gives the halves the wrong way round.
	tamper string
	log    func(format string, args ...any)

	cred, ctx         secHandle
	haveCred, haveCtx bool
	done              bool
	attrs             uint32
	calls             int
}

func (m *sspiMechanism) Next(in []byte) ([]byte, bool, error) {
	if m.done {
		return nil, false, errors.New("the SSPI login is already complete")
	}
	if !m.haveCred {
		pkg, err := syscall.UTF16PtrFromString(m.pkg)
		if err != nil {
			return nil, false, err
		}
		var expiry int64
		r, _, _ := procAcquireCredentialsHandle.Call(0, uintptr(unsafe.Pointer(pkg)), secpkgCredOutbound, 0, 0, 0, 0,
			uintptr(unsafe.Pointer(&m.cred)), uintptr(unsafe.Pointer(&expiry)))
		m.log("AcquireCredentialsHandle(principal NULL, package %q, OUTBOUND, identity NULL) = 0x%08x", m.pkg, status(r))
		if status(r) != secEOK {
			return nil, false, fmt.Errorf("AcquireCredentialsHandle: 0x%08x", status(r))
		}
		m.haveCred = true
	}
	var target *uint16
	if m.target != "" {
		var err error
		if target, err = syscall.UTF16PtrFromString(m.target); err != nil {
			return nil, false, err
		}
	}
	out := make([]byte, 64<<10)
	outBuf := secBuffer{cb: uint32(len(out)), typ: secbufferToken, buf: &out[0]}
	outDesc := secBufferDesc{count: 1, buffers: &outBuf}
	var (
		ctxIn  *secHandle
		inDesc *secBufferDesc
		inBuf  secBuffer
		none   [1]byte
	)
	if m.haveCtx {
		ctxIn = &m.ctx
		p := &none[0]
		if len(in) > 0 {
			p = &in[0]
		}
		inBuf = secBuffer{cb: uint32(len(in)), typ: secbufferToken, buf: p}
		inDesc = &secBufferDesc{count: 1, buffers: &inBuf}
	}
	var attrs uint32
	var expiry int64
	r, _, _ := procInitializeSecurityContext.Call(
		uintptr(unsafe.Pointer(&m.cred)),
		uintptr(unsafe.Pointer(ctxIn)),
		uintptr(unsafe.Pointer(target)),
		uintptr(m.req), 0, securityNativeDrep,
		uintptr(unsafe.Pointer(inDesc)), 0,
		uintptr(unsafe.Pointer(&m.ctx)),
		uintptr(unsafe.Pointer(&outDesc)),
		uintptr(unsafe.Pointer(&attrs)),
		uintptr(unsafe.Pointer(&expiry)))
	m.calls++
	st := status(r)
	name := map[uint32]string{secEOK: "SEC_E_OK", secIContinueNeeded: "SEC_I_CONTINUE_NEEDED",
		secICompleteNeeded: "SEC_I_COMPLETE_NEEDED", secICompleteAndContinue: "SEC_I_COMPLETE_AND_CONTINUE"}[st]
	targetText := "NULL"
	if m.target != "" {
		targetText = m.target
	}
	inText := "no input buffer"
	if m.haveCtx {
		inText = "input " + describeToken(in)
	}
	m.log("InitializeSecurityContext call %d: target %s, asked %s, %s", m.calls, targetText, flagNames(m.req, iscFlagNames), inText)
	m.log("  = 0x%08x %s, returned attributes %s", st, name, flagNames(attrs, iscFlagNames))
	switch st {
	case secEOK, secIContinueNeeded:
	default:
		return nil, false, fmt.Errorf("InitializeSecurityContext: 0x%08x %s", st, name)
	}
	m.haveCtx = true
	m.attrs = attrs
	m.done = st == secEOK
	out = out[:outBuf.cb]
	m.log("  output %s", describeToken(out))
	return out, m.done, nil
}

// describe logs what the finished context says of itself.
func (m *sspiMechanism) describe() (secSizes, error) {
	var sizes secSizes
	r, _, _ := procQueryContextAttributes.Call(uintptr(unsafe.Pointer(&m.ctx)), secpkgAttrSizes, uintptr(unsafe.Pointer(&sizes)))
	if status(r) != secEOK {
		return sizes, fmt.Errorf("QueryContextAttributes(SIZES): 0x%08x", status(r))
	}
	m.log("context SIZES: cbMaxToken %d, cbMaxSignature %d, cbBlockSize %d, cbSecurityTrailer %d",
		sizes.maxToken, sizes.maxSignature, sizes.blockSize, sizes.securityTrailer)

	var nego struct {
		info  *secPkgInfo
		state uint32
	}
	r, _, _ = procQueryContextAttributes.Call(uintptr(unsafe.Pointer(&m.ctx)), secpkgAttrNegotiationInfo, uintptr(unsafe.Pointer(&nego)))
	if status(r) == secEOK && nego.info != nil {
		m.log("context NEGOTIATION_INFO: package %q, negotiation state %d (0 is complete), package cbMaxToken %d",
			utf16String(nego.info.name), nego.state, nego.info.maxToken)
		procFreeContextBuffer.Call(uintptr(unsafe.Pointer(nego.info)))
	} else {
		m.log("context NEGOTIATION_INFO: 0x%08x", status(r))
	}
	var pkg struct{ info *secPkgInfo }
	r, _, _ = procQueryContextAttributes.Call(uintptr(unsafe.Pointer(&m.ctx)), secpkgAttrPackageInfo, uintptr(unsafe.Pointer(&pkg)))
	if status(r) == secEOK && pkg.info != nil {
		m.log("context PACKAGE_INFO: package %q", utf16String(pkg.info.name))
		procFreeContextBuffer.Call(uintptr(unsafe.Pointer(pkg.info)))
	} else {
		m.log("context PACKAGE_INFO: 0x%08x", status(r))
	}
	var flags uint32
	r, _, _ = procQueryContextAttributes.Call(uintptr(unsafe.Pointer(&m.ctx)), secpkgAttrFlags, uintptr(unsafe.Pointer(&flags)))
	if status(r) == secEOK {
		m.log("context FLAGS: %s", flagNames(flags, iscFlagNames))
	} else {
		m.log("context FLAGS: 0x%08x", status(r))
	}
	var names struct{ user *uint16 }
	r, _, _ = procQueryContextAttributes.Call(uintptr(unsafe.Pointer(&m.ctx)), secpkgAttrNames, uintptr(unsafe.Pointer(&names)))
	if status(r) == secEOK && names.user != nil {
		m.log("context NAMES: %q", utf16String(names.user))
		procFreeContextBuffer.Call(uintptr(unsafe.Pointer(names.user)))
	} else {
		m.log("context NAMES: 0x%08x", status(r))
	}
	return sizes, nil
}

func (m *sspiMechanism) Sealer() (sealer, error) {
	if !m.done {
		return nil, errors.New("the SSPI login is not complete")
	}
	sizes, err := m.describe()
	if err != nil {
		return nil, err
	}
	if m.attrs&iscReqConfidentiality == 0 {
		return nil, errors.New("the context has no confidentiality; refusing to send anything unsealed")
	}
	chunk := m.chunk
	if chunk == 0 {
		chunk = ntlmMaxChunk
	}
	return &sspiSealer{m: m, sizes: sizes, chunk: chunk}, nil
}

func (m *sspiMechanism) close() {
	if m.haveCtx {
		procDeleteSecurityContext.Call(uintptr(unsafe.Pointer(&m.ctx)))
		m.haveCtx = false
	}
	if m.haveCred {
		procFreeCredentialsHandle.Call(uintptr(unsafe.Pointer(&m.cred)))
		m.haveCred = false
	}
}

// sspiSealer seals with EncryptMessage and unseals with DecryptMessage. It
// holds no key and no sequence number.
type sspiSealer struct {
	m     *sspiMechanism
	sizes secSizes
	chunk int

	sealed, unsealed int
	padded           int            // calls that came back with padding
	shapes           map[string]int // "sent data/token" and "received data/token" sizes
}

func (s *sspiSealer) shape(kind string, data, token int) {
	if s.shapes == nil {
		s.shapes = map[string]int{}
	}
	s.shapes[fmt.Sprintf("%s token %d bytes", kind, token)]++
	_ = data
}

func (s *sspiSealer) Seal(plain []byte) (data, token []byte, err error) {
	if len(plain) == 0 {
		return nil, nil, errors.New("nothing to seal")
	}
	data = append([]byte(nil), plain...)
	token = make([]byte, max(int(s.sizes.securityTrailer), 1))
	offer := s.m.padOffer
	if offer < 0 {
		offer = int(s.sizes.blockSize)
	}
	pad := bytes.Repeat([]byte{0xAA}, max(offer, 1))
	bufs := [3]secBuffer{
		{cb: s.sizes.securityTrailer, typ: secbufferToken, buf: &token[0]},
		{cb: uint32(len(data)), typ: secbufferData, buf: &data[0]},
		{cb: uint32(offer), typ: secbufferPadding, buf: &pad[0]},
	}
	desc := secBufferDesc{count: 3, buffers: &bufs[0]}
	r, _, _ := procEncryptMessage.Call(uintptr(unsafe.Pointer(&s.m.ctx)), 0, uintptr(unsafe.Pointer(&desc)), 0)
	s.sealed++
	untouched := bytes.Equal(pad, bytes.Repeat([]byte{0xAA}, len(pad)))
	if s.sealed <= 4 || status(r) != secEOK {
		s.m.log("EncryptMessage %d (QOP 0, sequence 0): buffers given TOKEN %d, DATA %d, PADDING %d; = 0x%08x; came back TOKEN %d, DATA %d, PADDING %d (padding bytes untouched: %v); token %x; data changed: %v",
			s.sealed, s.sizes.securityTrailer, len(plain), offer, status(r), bufs[0].cb, bufs[1].cb, bufs[2].cb, untouched,
			token[:min(int(bufs[0].cb), len(token))], !bytes.Equal(data, plain))
	}
	if status(r) != secEOK {
		return nil, nil, fmt.Errorf("EncryptMessage: 0x%08x", status(r))
	}
	if bufs[2].cb != uint32(offer) || !untouched || (offer == int(s.sizes.blockSize) && bufs[2].cb != 0) {
		s.padded++
	}
	s.shape("sent", int(bufs[1].cb), int(bufs[0].cb))
	// The frame has no place for padding: the data and the token are sent,
	// and the server's answer says whether that was the whole message.
	return data[:bufs[1].cb], token[:bufs[0].cb], nil
}

func (s *sspiSealer) Unseal(data, token []byte) ([]byte, error) {
	if len(data) == 0 || len(token) == 0 {
		return nil, fmt.Errorf("a frame with %d bytes of data and %d of token", len(data), len(token))
	}
	s.unsealed++
	if s.unsealed == 1 && s.m.tamper != "" {
		return nil, s.tampered(data, token)
	}
	bufs := [2]secBuffer{
		{cb: uint32(len(data)), typ: secbufferData, buf: &data[0]},
		{cb: uint32(len(token)), typ: secbufferToken, buf: &token[0]},
	}
	desc := secBufferDesc{count: 2, buffers: &bufs[0]}
	var qop uint32
	tokenHex := fmt.Sprintf("%x", token)
	r, _, _ := procDecryptMessage.Call(uintptr(unsafe.Pointer(&s.m.ctx)), uintptr(unsafe.Pointer(&desc)), 0, uintptr(unsafe.Pointer(&qop)))
	if s.unsealed <= 4 || status(r) != secEOK {
		s.m.log("DecryptMessage %d (sequence 0): buffers given DATA %d, TOKEN %d, as the frame held them; = 0x%08x; came back DATA %d, TOKEN %d, QOP 0x%x; token %s",
			s.unsealed, len(data), len(token), status(r), bufs[0].cb, bufs[1].cb, qop, tokenHex)
	}
	if status(r) != secEOK {
		return nil, fmt.Errorf("DecryptMessage: 0x%08x", status(r))
	}
	s.shape("received", len(data), len(token))
	return data[:bufs[0].cb], nil
}

// tampered gives DecryptMessage a frame that is not what the server sent,
// and reports what it said. The connection is of no use afterwards.
func (s *sspiSealer) tampered(data, token []byte) error {
	d, k := data, token
	switch s.m.tamper {
	case "flip":
		d[len(d)/2] ^= 1
	case "swap":
		d, k = token, data
	}
	bufs := [2]secBuffer{
		{cb: uint32(len(d)), typ: secbufferData, buf: &d[0]},
		{cb: uint32(len(k)), typ: secbufferToken, buf: &k[0]},
	}
	desc := secBufferDesc{count: 2, buffers: &bufs[0]}
	var qop uint32
	r, _, _ := procDecryptMessage.Call(uintptr(unsafe.Pointer(&s.m.ctx)), uintptr(unsafe.Pointer(&desc)), 0, uintptr(unsafe.Pointer(&qop)))
	s.m.log("DecryptMessage of a tampered frame (%s; DATA %d, TOKEN %d) = 0x%08x", s.m.tamper, len(d), len(k), status(r))
	return fmt.Errorf("tampered frame (%s): DecryptMessage said 0x%08x", s.m.tamper, status(r))
}

func (s *sspiSealer) MaxChunk() int { return s.chunk }

// --- Tokens, described by their structure. The log is public: the bytes of
// a token, which hold the NTLM response, are never printed.

var ntlmFlagNames = []struct {
	bit  uint32
	name string
}{
	{0x1, "UNICODE"}, {0x4, "REQUEST_TARGET"}, {ntlmSign, "SIGN"}, {ntlmSeal, "SEAL"}, {0x40, "DATAGRAM"}, {0x80, "LM_KEY"},
	{0x200, "NTLM"}, {0x4000, "LOCAL_CALL"}, {0x8000, "ALWAYS_SIGN"}, {ntlmExtendedSessionSecurity, "EXTENDED_SESSIONSECURITY"},
	{0x100000, "IDENTIFY"}, {0x800000, "TARGET_INFO"}, {0x2000000, "VERSION"}, {ntlm128, "128"}, {ntlmKeyExch, "KEY_EXCH"}, {ntlm56, "56"},
}

func describeNTLM(b []byte) string {
	if len(b) < 12 || !bytes.HasPrefix(b, []byte("NTLMSSP\x00")) {
		return ""
	}
	typ := binary.LittleEndian.Uint32(b[8:])
	at := map[uint32]int{1: 12, 2: 20, 3: 60}[typ]
	text := fmt.Sprintf("NTLMSSP message type %d, %d bytes", typ, len(b))
	if at != 0 && len(b) >= at+4 {
		text += ", flags " + flagNames(binary.LittleEndian.Uint32(b[at:]), ntlmFlagNames)
	}
	if typ == 3 && len(b) >= 88 {
		// The MIC field is present when the payload starts at or after 88.
		text += fmt.Sprintf(", NtChallengeResponse %d bytes, EncryptedRandomSessionKey %d bytes",
			binary.LittleEndian.Uint16(b[20:]), binary.LittleEndian.Uint16(b[52:]))
	}
	return text
}

func describeToken(b []byte) string {
	if len(b) == 0 {
		return "token of 0 bytes (empty)"
	}
	if s := describeNTLM(b); s != "" {
		return fmt.Sprintf("token of %d bytes, raw NTLM: %s", len(b), s)
	}
	kind := fmt.Sprintf("first byte 0x%02x", b[0])
	switch b[0] {
	case 0x60:
		kind = "first byte 0x60, a GSS-API initial token"
	case 0xa1:
		kind = "first byte 0xa1, a SPNEGO NegTokenResp"
	}
	var w strings.Builder
	der(&w, b, 1)
	return fmt.Sprintf("token of %d bytes, %s:%s", len(b), kind, w.String())
}

// der writes the structure of DER: tags and lengths, and the values of the
// small things that say what was negotiated.
func der(w *strings.Builder, b []byte, depth int) {
	for len(b) >= 2 && depth < 12 {
		tag := b[0]
		n, head := int(b[1]), 2
		if n&0x80 != 0 {
			k := n & 0x7f
			if k == 0 || k > 3 || len(b) < 2+k {
				return
			}
			n = 0
			for _, x := range b[2 : 2+k] {
				n = n<<8 | int(x)
			}
			head += k
		}
		if len(b) < head+n {
			fmt.Fprintf(w, "\n%s[0x%02x length %d runs past the end]", strings.Repeat("  ", depth+2), tag, n)
			return
		}
		body := b[head : head+n]
		fmt.Fprintf(w, "\n%s0x%02x len %d", strings.Repeat("  ", depth+2), tag, n)
		switch {
		case tag == 0x06:
			fmt.Fprintf(w, " OID %s", oid(body))
		case tag == 0x0a && n == 1:
			fmt.Fprintf(w, " ENUMERATED %d", body[0])
		case tag == 0x03 && n <= 5:
			fmt.Fprintf(w, " BIT STRING %x", body)
		case tag == 0x04:
			if s := describeNTLM(body); s != "" {
				fmt.Fprintf(w, " OCTET STRING: %s", s)
			} else {
				fmt.Fprintf(w, " OCTET STRING")
			}
		case tag&0x20 != 0:
			der(w, body, depth+1)
		}
		b = b[head+n:]
	}
}

func oid(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	parts := []string{fmt.Sprint(b[0] / 40), fmt.Sprint(b[0] % 40)}
	v := 0
	for _, x := range b[1:] {
		v = v<<7 | int(x&0x7f)
		if x&0x80 == 0 {
			parts = append(parts, fmt.Sprint(v))
			v = 0
		}
	}
	names := map[string]string{
		"1.3.6.1.5.5.2":          "SPNEGO",
		"1.3.6.1.4.1.311.2.2.10": "NTLMSSP",
		"1.2.840.113554.1.2.2":   "Kerberos 5",
		"1.2.840.48018.1.2.2":    "Kerberos 5 (Microsoft)",
		"1.3.6.1.4.1.311.2.2.30": "NegoEx",
		"1.3.6.1.5.2.7":          "Kerberos user-to-user",
	}
	s := strings.Join(parts, ".")
	if n := names[s]; n != "" {
		s += " (" + n + ")"
	}
	return s
}
