// go-msrpc NTLM initiator against a gss-ntlmssp acceptor, sealed messages in the SSAS frame layout.
package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"os/exec"

	"github.com/oiweiwei/go-msrpc/ssp/credential"
	"github.com/oiweiwei/go-msrpc/ssp/gssapi"
	"github.com/oiweiwei/go-msrpc/ssp/ntlm"
)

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
	must(cmd.Start(), "start acceptor")

	cfg := ntlm.NewConfig()
	ctx := gssapi.NewSecurityContext(context.Background(),
		gssapi.WithCredential(credential.NewFromPassword("TESTDOM\\probeuser", "probepass")),
		gssapi.WithMechanismFactory(ntlm.Mechanism{}, cfg))
	opts := []gssapi.Option{
		gssapi.WithTargetName("MSOLAPSvc.3/ssas.example.com"),
		gssapi.WithMechanismType(ntlm.MechanismType),
		gssapi.WithRequest(gssapi.Confidentiality | gssapi.Integrity | gssapi.ReplayDetection | gssapi.Sequencing),
	}

	tok, err := gssapi.InitSecurityContext(ctx, &gssapi.Token{}, opts...)
	must(err, "init (negotiate)")
	fmt.Printf("client: NEGOTIATE flags=0x%08x\n", binary.LittleEndian.Uint32(tok.Payload[12:16]))
	wr(in, tok.Payload)
	chal := rd(out)
	fmt.Printf("client: CHALLENGE flags=0x%08x\n", binary.LittleEndian.Uint32(chal[20:24]))
	tok, err = gssapi.InitSecurityContext(ctx, &gssapi.Token{Payload: chal}, opts...)
	must(err, "init (authenticate)")
	fmt.Printf("client: AUTHENTICATE flags=0x%08x complete=%v\n", binary.LittleEndian.Uint32(tok.Payload[60:64]), gssapi.IsComplete(ctx))
	wr(in, tok.Payload)
	rd(out)

	for i, n := range []int{3, 1, 60, 563, 2888, 4096, 65519} {
		plain := pattern(n, i)
		w, err := gssapi.Wrap(ctx, &gssapi.MessageToken{Capabilities: gssapi.Confidentiality | gssapi.Integrity, Payload: append([]byte(nil), plain...)})
		must(err, "wrap")
		frame := make([]byte, 4, 4+len(w.Payload)+len(w.Signature))
		binary.LittleEndian.PutUint16(frame[0:], uint16(len(w.Payload)))
		binary.LittleEndian.PutUint16(frame[2:], uint16(len(w.Signature)))
		frame = append(append(frame, w.Payload...), w.Signature...)
		wr(in, frame)

		reply := rd(out)
		ds := int(binary.LittleEndian.Uint16(reply[0:]))
		ts := int(binary.LittleEndian.Uint16(reply[2:]))
		u, err := gssapi.Unwrap(ctx, &gssapi.MessageToken{Capabilities: gssapi.Confidentiality | gssapi.Integrity,
			Payload:   append([]byte(nil), reply[4:4+ds]...),
			Signature: append([]byte(nil), reply[4+ds:4+ds+ts]...),
		})
		must(err, "unwrap reply")
		if !bytes.Equal(u.Payload, pattern(n, i+100)) {
			must(fmt.Errorf("mismatch"), "reply plaintext")
		}
		fmt.Printf("client: msg %d plain=%d sent token=%d; reply token=%d unwrap OK\n", i, n, len(w.Signature), ts)
	}
	wr(in, nil)
	must(cmd.Wait(), "acceptor exit")
	fmt.Println("VERDICT: go-msrpc initiator <-> gss-ntlmssp acceptor, SSAS frame layout, both directions OK")
}
