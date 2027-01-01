//go:build windows

package xmla

// Windows authentication: a mechanism and a sealer over Windows' own security
// interface (SSPI), package Negotiate, with the credential of the account the
// process runs as. No password is held, and Windows chooses Kerberos or NTLM.
//
// A prototype for #563, on a throwaway branch, never merged. It is written to
// be traced: with WindowsLogin.Log set, every call says what it was given and
// what came back.

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

// The eight declarations on secur32.dll, scoot's own (#552). The library is
// loaded by its full path in the system directory, so that no secur32.dll
// beside scoot.exe or on the search path is taken for it.
var (
	sspiOnce sync.Once
	sspiErr  error

	procAcquireCredentialsHandle  *syscall.Proc
	procInitializeSecurityContext *syscall.Proc
	procQueryContextAttributes    *syscall.Proc
	procEncryptMessage            *syscall.Proc
	procDecryptMessage            *syscall.Proc
	procDeleteSecurityContext     *syscall.Proc
	procFreeCredentialsHandle     *syscall.Proc
	procFreeContextBuffer         *syscall.Proc
)

// systemDirectory asks kernel32, which every process has loaded already.
func systemDirectory() (string, error) {
	get := syscall.NewLazyDLL("kernel32.dll").NewProc("GetSystemDirectoryW")
	buf := make([]uint16, 512)
	n, _, err := get.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 || int(n) >= len(buf) {
		return "", fmt.Errorf("GetSystemDirectory: %v", err)
	}
	return syscall.UTF16ToString(buf[:n]), nil
}

func loadSSPI() error {
	sspiOnce.Do(func() {
		dir, err := systemDirectory()
		if err != nil {
			sspiErr = err
			return
		}
		dll, err := syscall.LoadDLL(dir + `\secur32.dll`)
		if err != nil {
			sspiErr = err
			return
		}
		for name, proc := range map[string]**syscall.Proc{
			"AcquireCredentialsHandleW":  &procAcquireCredentialsHandle,
			"InitializeSecurityContextW": &procInitializeSecurityContext,
			"QueryContextAttributesW":    &procQueryContextAttributes,
			"EncryptMessage":             &procEncryptMessage,
			"DecryptMessage":             &procDecryptMessage,
			"DeleteSecurityContext":      &procDeleteSecurityContext,
			"FreeCredentialsHandle":      &procFreeCredentialsHandle,
			"FreeContextBuffer":          &procFreeContextBuffer,
		} {
			if *proc, err = dll.FindProc(name); err != nil {
				sspiErr = err
				return
			}
		}
	})
	return sspiErr
}

// sspiRequirements is what every context asks for. Mutual authentication is
// asked so that the server proves itself under Kerberos; delegation is never
// asked.
const sspiRequirements = iscReqMutualAuth | iscReqConfidentiality | iscReqIntegrity | iscReqReplayDetect | iscReqSequenceDetect | iscReqConnection

var sspiConnections atomic.Int64

// newWindowsMechanism is the mechanism of a login as the running account.
func newWindowsMechanism(w *WindowsLogin) (mechanism, error) {
	if err := loadSSPI(); err != nil {
		return nil, fmt.Errorf("Windows' security interface could not be loaded: %w", err)
	}
	m := &sspiMechanism{pkg: "Negotiate", target: w.Target, req: sspiRequirements, chunk: w.Chunk, appendPadding: w.AppendPadding, tamper: w.Tamper}
	id := sspiConnections.Add(1)
	m.log = func(format string, args ...any) {
		if w.Log != nil {
			w.Log(fmt.Sprintf("[login %d] ", id) + fmt.Sprintf(format, args...))
		}
	}
	return m, nil
}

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
	secpkgAttrKeyInfo         = 5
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
	pkg    string // "Negotiate"
	target string // the target name, or empty for none (a NULL pointer)
	req    uint32 // the context requirements asked for
	chunk  int    // the plaintext per frame; 0 takes the context's cbMaxToken
	// appendPadding sends padding that EncryptMessage returns after the data,
	// as part of the frame's data, where the frame is otherwise refused. It
	// is a switch of the trace.
	appendPadding bool
	// tamper, on the first frame received: "flip" changes one bit of the
	// data, "swap" gives the halves the wrong way round. A switch of the
	// trace: the frame must then be refused.
	tamper string
	log    func(format string, args ...any)

	cred, ctx         secHandle
	haveCred, haveCtx bool
	done              bool
	attrs             uint32
	calls             int
	info              LoginInfo
	seal              *sspiSealer
}

// lateToken is given a token the server sent after this side was complete.
// It is dropped: the context is finished and takes no more.
func (m *sspiMechanism) lateToken(token []byte) {
	m.log("RESULT the server sent a token AFTER the client completed; it is dropped, not fed back: %s", describeToken(token))
}

func (m *sspiMechanism) loginInfo() LoginInfo { return m.info }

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
		return nil, false, fmt.Errorf("InitializeSecurityContext for target %s: 0x%08x %s%s", targetText, st, name, sspiMeaning(st))
	}
	m.haveCtx = true
	m.attrs = attrs
	m.done = st == secEOK
	out = out[:outBuf.cb]
	m.log("  output %s", describeToken(out))
	if m.done {
		ft := syscall.Filetime{LowDateTime: uint32(expiry), HighDateTime: uint32(expiry >> 32)}
		m.log("  the context's expiry, as Windows gave it: %s", time.Unix(0, ft.Nanoseconds()).UTC().Format(time.RFC3339))
	}
	return out, m.done, nil
}

// describe logs what the finished context says of itself.
func (m *sspiMechanism) describe() (secSizes, error) {
	var sizes secSizes
	r, _, _ := procQueryContextAttributes.Call(uintptr(unsafe.Pointer(&m.ctx)), secpkgAttrSizes, uintptr(unsafe.Pointer(&sizes)))
	if status(r) != secEOK {
		return sizes, fmt.Errorf("QueryContextAttributes(SIZES): 0x%08x", status(r))
	}
	m.log("RESULT context SIZES: cbMaxToken %d, cbMaxSignature %d, cbBlockSize %d, cbSecurityTrailer %d",
		sizes.maxToken, sizes.maxSignature, sizes.blockSize, sizes.securityTrailer)

	var nego struct {
		info  *secPkgInfo
		state uint32
	}
	r, _, _ = procQueryContextAttributes.Call(uintptr(unsafe.Pointer(&m.ctx)), secpkgAttrNegotiationInfo, uintptr(unsafe.Pointer(&nego)))
	if status(r) == secEOK && nego.info != nil {
		m.info.Package = utf16String(nego.info.name)
		m.log("RESULT context NEGOTIATION_INFO: package %q, negotiation state %d (0 is complete), package cbMaxToken %d",
			m.info.Package, nego.state, nego.info.maxToken)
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
	var key struct {
		signatureName, encryptName  *uint16
		keySize, signature, encrypt uint32
	}
	r, _, _ = procQueryContextAttributes.Call(uintptr(unsafe.Pointer(&m.ctx)), secpkgAttrKeyInfo, uintptr(unsafe.Pointer(&key)))
	if status(r) == secEOK {
		m.log("RESULT context KEY_INFO: encryption %q, signature %q, key of %d bits", utf16String(key.encryptName), utf16String(key.signatureName), key.keySize)
		procFreeContextBuffer.Call(uintptr(unsafe.Pointer(key.encryptName)))
		procFreeContextBuffer.Call(uintptr(unsafe.Pointer(key.signatureName)))
	} else {
		m.log("context KEY_INFO: 0x%08x", status(r))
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
		m.info.Account = utf16String(names.user)
		m.log("context NAMES: %q", m.info.Account)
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
	m.info.Target = m.target
	m.log("RESULT the handshake took %d calls of InitializeSecurityContext; target asked %q", m.calls, m.target)
	if m.attrs&iscReqConfidentiality == 0 {
		return nil, errors.New("the security context Windows made has no confidentiality; nothing is sent unsealed")
	}
	if m.attrs&iscReqDelegate != 0 {
		m.log("RESULT the context came back with DELEGATE, which was not asked")
	}
	// The frame's plaintext: the most the context says a token holds, as the
	// NTLM constant is NTLM's, within the frame's 16-bit field.
	chunk := m.chunk
	if chunk == 0 {
		chunk = int(min(sizes.maxToken, frameFieldMax))
	}
	if chunk <= 0 || sizes.securityTrailer == 0 || sizes.securityTrailer > frameFieldMax {
		return nil, fmt.Errorf("the security context's sizes do not fit a sealed frame: cbMaxToken %d, cbSecurityTrailer %d", sizes.maxToken, sizes.securityTrailer)
	}
	m.log("RESULT plaintext per sealed frame: %d bytes", chunk)
	m.seal = &sspiSealer{m: m, sizes: sizes, chunk: chunk}
	return m.seal, nil
}

// release frees the context and the credential handle. Nothing can be sealed
// afterwards.
func (m *sspiMechanism) release() {
	if s := m.seal; s != nil {
		m.log("RESULT at close: %d frames sealed, %d unsealed, %d EncryptMessage calls came back with padding, largest data received in one frame %d bytes; %v",
			s.sealed, s.unsealed, s.padded, s.largest, s.shapes)
	}
	if m.haveCtx {
		procDeleteSecurityContext.Call(uintptr(unsafe.Pointer(&m.ctx)))
		m.haveCtx = false
	}
	if m.haveCred {
		procFreeCredentialsHandle.Call(uintptr(unsafe.Pointer(&m.cred)))
		m.haveCred = false
	}
}

// sspiMeaning puts the statuses a login meets into words.
func sspiMeaning(st uint32) string {
	switch st {
	case 0x80090322:
		return " (SEC_E_WRONG_PRINCIPAL: the target name is not the server's)"
	case 0x80090303:
		return " (SEC_E_TARGET_UNKNOWN: no account has the target name)"
	case 0x8009030c:
		return " (SEC_E_LOGON_DENIED)"
	case 0x80090311:
		return " (SEC_E_NO_AUTHENTICATING_AUTHORITY: no domain controller could be reached)"
	case 0x8009030e:
		return " (SEC_E_NO_CREDENTIALS)"
	case 0x80090308:
		return " (SEC_E_INVALID_TOKEN)"
	case 0x8009030f:
		return " (SEC_E_MESSAGE_ALTERED)"
	case 0x80090310:
		return " (SEC_E_OUT_OF_SEQUENCE)"
	}
	return ""
}

// sspiSealer seals with EncryptMessage and unseals with DecryptMessage. It
// holds no key and no sequence number: SSPI counts for itself.
type sspiSealer struct {
	m     *sspiMechanism
	sizes secSizes
	chunk int

	sealed, unsealed int
	padded           int            // EncryptMessage calls that came back with padding
	largest          int            // the largest data received in one frame
	shapes           map[string]int // token sizes, sent and received
}

func (s *sspiSealer) shape(kind string, token int) {
	if s.shapes == nil {
		s.shapes = map[string]int{}
	}
	s.shapes[fmt.Sprintf("%s token %d bytes", kind, token)]++
}

// tokenHead describes a per-message token by its clear fields only, never
// its bytes: under Kerberos the RFC 4121 header, which holds the sequence
// number; under NTLM the sequence number at the end of the signature.
func tokenHead(token []byte) string {
	switch {
	case len(token) >= 16 && token[0] == 0x05 && token[1] == 0x04:
		return fmt.Sprintf("%d bytes, an RFC 4121 wrap token: flags 0x%02x, EC %d, RRC %d, sequence number %d",
			len(token), token[2], binary.BigEndian.Uint16(token[4:]), binary.BigEndian.Uint16(token[6:]), binary.BigEndian.Uint64(token[8:]))
	case len(token) == 16 && binary.LittleEndian.Uint32(token) == 1:
		return fmt.Sprintf("16 bytes, an NTLM signature: sequence number %d", binary.LittleEndian.Uint32(token[12:]))
	case len(token) >= 2:
		return fmt.Sprintf("%d bytes, first two 0x%02x%02x", len(token), token[0], token[1])
	}
	return fmt.Sprintf("%d bytes", len(token))
}

func (s *sspiSealer) Seal(plain []byte) (data, token []byte, err error) {
	if len(plain) == 0 {
		return nil, nil, errors.New("nothing to seal")
	}
	data = append([]byte(nil), plain...)
	token = make([]byte, s.sizes.securityTrailer)
	offer := int(s.sizes.blockSize)
	pad := bytes.Repeat([]byte{0xAA}, max(offer, 1))
	bufs := [3]secBuffer{
		{cb: s.sizes.securityTrailer, typ: secbufferToken, buf: &token[0]},
		{cb: uint32(len(data)), typ: secbufferData, buf: &data[0]},
		{cb: uint32(offer), typ: secbufferPadding, buf: &pad[0]},
	}
	desc := secBufferDesc{count: 3, buffers: &bufs[0]}
	r, _, _ := procEncryptMessage.Call(uintptr(unsafe.Pointer(&s.m.ctx)), 0, uintptr(unsafe.Pointer(&desc)), 0)
	s.sealed++
	padding := int(bufs[2].cb)
	if s.sealed <= 4 || status(r) != secEOK || padding != 0 && s.padded < 4 {
		s.m.log("EncryptMessage %d (QOP 0, sequence 0): buffers given TOKEN %d, DATA %d, PADDING %d; = 0x%08x; came back TOKEN %d, DATA %d, PADDING %d; token %s",
			s.sealed, s.sizes.securityTrailer, len(plain), offer, status(r), bufs[0].cb, bufs[1].cb, padding, tokenHead(token[:min(int(bufs[0].cb), len(token))]))
	}
	if status(r) != secEOK {
		return nil, nil, fmt.Errorf("EncryptMessage: 0x%08x%s", status(r), sspiMeaning(status(r)))
	}
	data, token = data[:bufs[1].cb], token[:bufs[0].cb]
	if padding != 0 {
		s.padded++
		// A sealed frame has a place for the data and for the token, and
		// none for padding.
		if !s.m.appendPadding {
			return nil, nil, fmt.Errorf("Windows sealed a message of %d bytes with %d bytes of padding (package %s), and a sealed frame cannot carry padding", len(plain), padding, s.m.info.Package)
		}
		data = append(data, pad[:padding]...)
	}
	s.shape("sent", len(token))
	return data, token, nil
}

// padsData reports whether the data of a frame may be longer than its
// plaintext: only under the trace's switch.
func (s *sspiSealer) padsData() bool { return s.m.appendPadding }

func (s *sspiSealer) Unseal(data, token []byte) ([]byte, error) {
	if len(data) == 0 || len(token) == 0 {
		return nil, fmt.Errorf("a frame with %d bytes of data and %d of token", len(data), len(token))
	}
	s.unsealed++
	s.largest = max(s.largest, len(data))
	head := tokenHead(token)
	if s.unsealed == 1 && s.m.tamper != "" {
		switch s.m.tamper {
		case "flip":
			data[len(data)/2] ^= 1
		case "swap":
			data, token = token, data
		}
		s.m.log("RESULT the first received frame is tampered with (%s) before DecryptMessage; it must be refused", s.m.tamper)
	}
	bufs := [2]secBuffer{
		{cb: uint32(len(data)), typ: secbufferData, buf: &data[0]},
		{cb: uint32(len(token)), typ: secbufferToken, buf: &token[0]},
	}
	desc := secBufferDesc{count: 2, buffers: &bufs[0]}
	var qop uint32
	r, _, _ := procDecryptMessage.Call(uintptr(unsafe.Pointer(&s.m.ctx)), uintptr(unsafe.Pointer(&desc)), 0, uintptr(unsafe.Pointer(&qop)))
	moved := bufs[0].buf != &data[0]
	if s.unsealed <= 4 || status(r) != secEOK || moved || int(bufs[0].cb) != len(data) {
		s.m.log("DecryptMessage %d (sequence 0): buffers given DATA %d, TOKEN %d, as the frame held them; = 0x%08x; came back DATA %d (moved within the buffer: %v), TOKEN %d, QOP 0x%x; token %s",
			s.unsealed, len(data), len(token), status(r), bufs[0].cb, moved, bufs[1].cb, qop, head)
	}
	if status(r) != secEOK {
		return nil, fmt.Errorf("DecryptMessage: 0x%08x%s", status(r), sspiMeaning(status(r)))
	}
	s.shape("received", len(token))
	if bufs[0].buf == nil || int(bufs[0].cb) > len(data) {
		return nil, fmt.Errorf("DecryptMessage gave back %d bytes for a frame of %d", bufs[0].cb, len(data))
	}
	return unsafe.Slice(bufs[0].buf, bufs[0].cb), nil
}

func (s *sspiSealer) MaxChunk() int { return s.chunk }

// --- Tokens, described by their structure. The log is brought back from the
// machine: the bytes of a token, which hold the NTLM response or a Kerberos
// ticket, are never printed.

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
