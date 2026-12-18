// Azure/go-ntlmssp (main) handshake + a hand-written MS-NLMP 3.4 seal, against gss-ntlmssp, SSAS frame layout.
package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/md5"
	"crypto/rc4"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"os/exec"

	"github.com/Azure/go-ntlmssp"
)

// ---- the whole of session security scoot would own (NTLMv2 + ESS + KEY_EXCH + 128, connection-oriented) ----
type dir struct {
	signKey []byte
	rc4     *rc4.Cipher
	seq     uint32
}

func derive(key []byte, magic string) []byte {
	h := md5.New()
	h.Write(key)
	h.Write([]byte(magic + "\x00"))
	return h.Sum(nil)
}

func newDir(sessionKey []byte, side string) *dir {
	c, _ := rc4.NewCipher(derive(sessionKey, "session key to "+side+" sealing key magic constant"))
	return &dir{signKey: derive(sessionKey, "session key to "+side+" signing key magic constant"), rc4: c}
}

func (d *dir) mac(plain []byte) []byte {
	sig := make([]byte, 16)
	binary.LittleEndian.PutUint32(sig[0:], 1)
	binary.LittleEndian.PutUint32(sig[12:], d.seq)
	h := hmac.New(md5.New, d.signKey)
	h.Write(sig[12:16])
	h.Write(plain)
	d.rc4.XORKeyStream(sig[4:12], h.Sum(nil)[:8]) // KEY_EXCH: checksum is RC4'd with the same handle, after the message
	d.seq++
	return sig
}

func (d *dir) seal(plain []byte) (ct, sig []byte) {
	ct = make([]byte, len(plain))
	d.rc4.XORKeyStream(ct, plain)
	return ct, d.mac(plain)
}

func (d *dir) unseal(ct, sig []byte) ([]byte, error) {
	plain := make([]byte, len(ct))
	d.rc4.XORKeyStream(plain, ct)
	if !hmac.Equal(d.mac(plain), sig) {
		return nil, fmt.Errorf("bad signature")
	}
	return plain, nil
}

// ---- end ----

func must(err error, what string) {
	if err != nil {
		fmt.Fprintf(os.Stderr, "CLIENT FAIL %s: %v\n", what, err)
		os.Exit(1)
	}
}
func wr(w io.Writer, b []byte) {
	var h [4]byte
	binary.LittleEndian.PutUint32(h[:], uint32(len(b)))
	w.Write(h[:])
	w.Write(b)
}
func rd(r io.Reader) []byte {
	var h [4]byte
	_, err := io.ReadFull(r, h[:])
	must(err, "read hdr")
	b := make([]byte, binary.LittleEndian.Uint32(h[:]))
	_, err = io.ReadFull(r, b)
	must(err, "read body")
	return b
}
func pattern(n, salt int) []byte {
	p := make([]byte, n)
	for i := range p {
		p[i] = byte('A' + (i+salt)%26)
	}
	return p
}

func main() {
	cmd := exec.Command("docker", "run", "-i", "--rm", "r98-acceptor", "/acceptor")
	in, _ := cmd.StdinPipe()
	out, _ := cmd.StdoutPipe()
	cmd.Stderr = os.Stderr
	must(cmd.Start(), "start")

	neg, err := ntlmssp.NewNegotiateMessageWithOptions(ntlmssp.NegotiateMessageOptions{RequestSealing: true})
	must(err, "negotiate")
	wr(in, neg)
	chal := rd(out)
	var key []byte
	auth, err := ntlmssp.NewAuthenticateMessage(chal, "TESTDOM\\probeuser", "probepass", &ntlmssp.AuthenticateMessageOptions{
		ExportedSessionKey: &key, RequireSealing: true, NegotiateMessage: neg})
	must(err, "authenticate")
	fmt.Printf("client: flags=0x%08x\n", binary.LittleEndian.Uint32(chal[20:24]))
	wr(in, auth)
	rd(out)
	send, recv := newDir(key, "client-to-server"), newDir(key, "server-to-client")
	for i, n := range []int{3, 1, 60, 563, 2888, 4096, 65519} {
		ct, sig := send.seal(pattern(n, i))
		f := make([]byte, 4)
		binary.LittleEndian.PutUint16(f[0:], uint16(len(ct)))
		binary.LittleEndian.PutUint16(f[2:], uint16(len(sig)))
		wr(in, append(append(f, ct...), sig...))
		r := rd(out)
		ds := int(binary.LittleEndian.Uint16(r))
		ts := int(binary.LittleEndian.Uint16(r[2:]))
		p, err := recv.unseal(r[4:4+ds], r[4+ds:4+ds+ts])
		must(err, "unseal")
		if !bytes.Equal(p, pattern(n, i+100)) {
			must(fmt.Errorf("mismatch"), "reply")
		}
		fmt.Printf("client: msg %d plain=%d OK both ways\n", i, n)
	}
	wr(in, nil)
	must(cmd.Wait(), "acceptor exit")
	fmt.Println("VERDICT: Azure/go-ntlmssp handshake + hand-written seal <-> gss-ntlmssp OK")
}
