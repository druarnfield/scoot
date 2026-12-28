package sftpsource_test

// ADR 0018 has a failure recognised by its type or code. A login the server
// refuses has neither: the SSH library builds it with fmt.Errorf, and scoot
// matches on "unable to authenticate". It matters, since a refused login is
// not tried again and a login that did not finish is. This test makes the
// library itself produce the refusal, against an SSH server in this
// process, and fails where scoot no longer takes it for one: an upgrade
// that rewords the text is caught here. internal/error_text_test.go names
// this test beside the place.

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"net"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/druarnfield/scoot/internal/sftpsource"
)

// refusingServer is an SSH server in this process that refuses every login,
// by password and by key.
func refusingServer(t *testing.T) (host string, port int) {
	t.Helper()
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(private)
	if err != nil {
		t.Fatal(err)
	}
	config := &ssh.ServerConfig{
		PasswordCallback: func(ssh.ConnMetadata, []byte) (*ssh.Permissions, error) {
			return nil, errors.New("no such login")
		},
		PublicKeyCallback: func(ssh.ConnMetadata, ssh.PublicKey) (*ssh.Permissions, error) {
			return nil, errors.New("no such key")
		},
	}
	config.AddHostKey(signer)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				// The handshake fails at the login, which is the point.
				if server, _, _, err := ssh.NewServerConn(conn, config); err == nil {
					server.Close()
				}
			}()
		}
	}()
	address := listener.Addr().(*net.TCPAddr)
	return "127.0.0.1", address.Port
}

func TestALoginTheSSHLibrarySaysWasRefusedIsRecognisedByItsText(t *testing.T) {
	host, port := refusingServer(t)
	_, err := sftpsource.Connect(context.Background(), sftpsource.Config{
		Host: host, Port: port, User: "drop", Root: "/in", Password: "Not-the-password", TrustHostKey: true,
	})
	var failed *sftpsource.Error
	if !errors.As(err, &failed) {
		t.Fatalf("got %v, want a failure of the connection", err)
	}
	if failed.Part != sftpsource.PartLogin || !failed.Refused || !strings.Contains(err.Error(), "refused the login of drop with its password") {
		t.Errorf("got %v (refused: %t)\nwant a refused login, which is not tried again: "+
			"the SSH library's text for it is matched in handshakeFailure, and may have changed", err, failed.Refused)
	}
}
