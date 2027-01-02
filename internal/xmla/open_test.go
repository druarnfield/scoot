package xmla_test

// The wire seam (spec #123, Testing Decisions): Open and Close driven against
// the fake server on a loopback port.

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// config is a Config for the fake's one account.
func config(srv *xmlatest.Server) xmla.Config {
	return xmla.Config{
		Host:     srv.Host(),
		Port:     srv.Port(),
		Database: "Sales",
		User:     xmlatest.User,
		Domain:   xmlatest.Domain,
		Password: xmlatest.Password,
	}
}

func open(t *testing.T, srv *xmlatest.Server) *xmla.Conn {
	t.Helper()
	conn, err := xmla.Open(context.Background(), config(srv))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

// wantKind fails unless err is an *xmla.Error of the kind.
func wantKind(t *testing.T, err error, kind xmla.ErrorKind) {
	t.Helper()
	var xe *xmla.Error
	if !errors.As(err, &xe) {
		t.Fatalf("error is %T (%v), not an *xmla.Error", err, err)
	}
	if xe.Kind != kind {
		t.Fatalf("error kind is %v, want %v: %v", xe.Kind, kind, err)
	}
}

func TestOpenLogsInToTheFakeServer(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{})

	open(t, srv)

	if got := srv.Stats(); got.Logins != 1 || got.Refusals != 0 {
		t.Errorf("the server saw %d logins and %d refusals, want 1 and 0", got.Logins, got.Refusals)
	}
}

func TestOpenLogsInAsAUserPrincipalName(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{})
	cfg := config(srv)
	cfg.User, cfg.Domain = xmlatest.User+"@"+xmlatest.Domain, ""

	conn, err := xmla.Open(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	_ = conn.Close()
}

func TestAWrongPasswordFailsOpenAsARefusal(t *testing.T) {
	for name, abort := range map[string]bool{"socket closed": false, "socket reset": true} {
		t.Run(name, func(t *testing.T) {
			srv := xmlatest.Start(t, xmlatest.Options{AbortOnRefusal: abort})
			cfg := config(srv)
			cfg.Password = "not the password"

			conn, err := xmla.Open(context.Background(), cfg)
			if err == nil {
				_ = conn.Close()
				t.Fatal("Open succeeded with a wrong password")
			}
			wantKind(t, err, xmla.Refused)
			if got := srv.Stats(); got.Refusals != 1 || got.Logins != 0 {
				t.Errorf("the server saw %d refusals and %d logins, want 1 and 0", got.Refusals, got.Logins)
			}
		})
	}
}

func TestAnUnknownUserFailsOpenAsARefusal(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{})
	cfg := config(srv)
	cfg.User = "nobody"

	_, err := xmla.Open(context.Background(), cfg)
	if err == nil {
		t.Fatal("Open succeeded as an unknown user")
	}
	wantKind(t, err, xmla.Refused)
}

func TestAnErrorFromOpenNeverHoldsThePassword(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{})
	cfg := config(srv)
	cfg.Password = "S3cret-and-wrong"

	_, err := xmla.Open(context.Background(), cfg)
	if err == nil {
		t.Fatal("Open succeeded with a wrong password")
	}
	if got := err.Error(); strings.Contains(got, cfg.Password) {
		t.Errorf("the error holds the password: %s", got)
	}
}

func TestARefusedConnectFailsOpenAsAConnectionFailure(t *testing.T) {
	// A port nothing listens on: taken, then given back.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()

	_, err = xmla.Open(context.Background(), xmla.Config{
		Host: "127.0.0.1", Port: port, User: xmlatest.User, Domain: xmlatest.Domain, Password: xmlatest.Password,
	})
	if err == nil {
		t.Fatal("Open succeeded against a closed port")
	}
	wantKind(t, err, xmla.Connection)
}

// Spec section 4, "The seal": a sealed frame may span DIME records, and the
// three split sizes are independent. Ported from the fork's
// split-at-every-byte tests (test/cpp/test_client.cpp).
func TestOpenReadsRepliesHoweverTheServerSplitsThem(t *testing.T) {
	cases := map[string]xmlatest.Options{
		"one sealed frame per plaintext byte": {FrameBytes: 1},
		"one DIME record per byte":            {RecordBytes: 1},
		"one TCP write per byte":              {WriteBytes: 1},
		"every layer at once":                 {FrameBytes: 7, RecordBytes: 5, WriteBytes: 3},
		"a frame that spans DIME records":     {FrameBytes: 100, RecordBytes: 33},
	}
	for name, opts := range cases {
		t.Run(name, func(t *testing.T) {
			srv := xmlatest.Start(t, opts)
			conn := open(t, srv)
			if err := conn.Close(); err != nil {
				t.Fatalf("Close: %v", err)
			}
			if got := srv.Stats(); got.SessionsEnded != 1 {
				t.Errorf("the server saw %d sessions ended, want 1", got.SessionsEnded)
			}
		})
	}
}

func TestNoByteOrderMarkIsSent(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{})
	conn := open(t, srv)
	_ = conn.Close()
	srv.AwaitDisconnect(t)

	if got := srv.Stats(); got.ByteOrderMarks != 0 {
		t.Errorf("%d messages began with a byte-order mark, want none", got.ByteOrderMarks)
	}
}

func TestALoginThatDoesNotEndWithAnEmptyHandshakeFailsOpen(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{OmitFinalHandshake: true})

	_, err := xmla.Open(context.Background(), config(srv))
	if err == nil {
		t.Fatal("Open succeeded though the login never ended with <SspiHandshake/>")
	}
	wantKind(t, err, xmla.Response)
}

// Spec #123 section 4, "Content types", and spec #581 section 3: the decode
// stage is chosen from each message's DIME type, login included. Text XML
// and compressed text XML are read; binary XML is read only of a statement's
// reply, which alone asks for it, and is refused of any other message.
func TestAReplyInBinaryXMLIsRefused(t *testing.T) {
	cases := map[string]xmlatest.Options{
		"binary, during login":     {LoginContentType: "application/sx"},
		"binary, after login":      {ContentType: "application/sx"},
		"compressed binary, after": {ContentType: "application/sx+xpress"},
	}
	for name, opts := range cases {
		t.Run(name, func(t *testing.T) {
			srv := xmlatest.Start(t, opts)

			_, err := xmla.Open(context.Background(), config(srv))
			if err == nil {
				t.Fatal("Open accepted a reply in binary XML")
			}
			wantKind(t, err, xmla.Response)
			if !strings.Contains(err.Error(), "application/sx") {
				t.Errorf("the error does not name the reply's type: %v", err)
			}
		})
	}
}

func TestOpenRefusesAServerThatDoesNotNegotiateConfidentiality(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{NoConfidentiality: true})

	_, err := xmla.Open(context.Background(), config(srv))
	if err == nil {
		t.Fatal("Open succeeded without confidentiality")
	}
	wantKind(t, err, xmla.Response)
	if got := srv.Stats(); got.SealedMessages != 0 {
		t.Errorf("the client sent %d messages after login, want none", got.SealedMessages)
	}
}

func TestAReplyThatFailsToUnsealFailsOpen(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{CorruptSeal: true})

	_, err := xmla.Open(context.Background(), config(srv))
	if err == nil {
		t.Fatal("Open accepted a reply whose seal was damaged")
	}
	wantKind(t, err, xmla.Response)
}

// Spec section 3: the connect and the login share one fixed limit.
func TestOpensFixedLimitCoversTheLogin(t *testing.T) {
	xmla.SetOpenLimit(t, 150*time.Millisecond)
	srv := xmlatest.Start(t, xmlatest.Options{StallLogin: true})

	start := time.Now()
	_, err := xmla.Open(context.Background(), config(srv))
	if err == nil {
		t.Fatal("Open succeeded against a server that never answers the login")
	}
	wantKind(t, err, xmla.Connection)
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("Open took %v to give up on a limit of 150ms", took)
	}
}

func TestOpensFixedLimitCoversTheConnect(t *testing.T) {
	xmla.SetOpenLimit(t, 150*time.Millisecond)
	cfg := xmla.Config{
		Host: "127.0.0.1", Port: 2383, User: xmlatest.User, Domain: xmlatest.Domain, Password: xmlatest.Password,
		// A connect that never finishes by itself.
		Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
			<-ctx.Done()
			return nil, ctx.Err()
		},
	}

	_, err := xmla.Open(context.Background(), cfg)
	if err == nil {
		t.Fatal("Open succeeded though the connect never finished")
	}
	wantKind(t, err, xmla.Connection)
}

func TestTheFixedLimitIsThirtySeconds(t *testing.T) {
	if got := xmla.OpenLimit(); got != 30*time.Second {
		t.Errorf("Open's limit is %v, want 30s", got)
	}
}

func TestCancellingTheContextStopsOpen(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{StallLogin: true})
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, cancel)

	_, err := xmla.Open(ctx, config(srv))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Open returned %v, want an error that is context.Canceled", err)
	}
}

func TestOpenNeedsAPort(t *testing.T) {
	_, err := xmla.Open(context.Background(), xmla.Config{Host: "127.0.0.1", User: "u", Password: "p"})
	if err == nil {
		t.Fatal("Open succeeded with no port")
	}
}

func TestCloseEndsTheSessionAndClosesTheSocket(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{})
	conn := open(t, srv)

	if err := conn.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	srv.AwaitDisconnect(t)
	if got := srv.Stats(); got.SessionsBegun != 1 || got.SessionsEnded != 1 {
		t.Errorf("the server saw %d sessions begun and %d ended, want 1 and 1", got.SessionsBegun, got.SessionsEnded)
	}
}

func TestCloseTwiceIsHarmless(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{})
	conn := open(t, srv)
	_ = conn.Close()

	if err := conn.Close(); err != nil {
		t.Fatalf("the second Close: %v", err)
	}
	if got := srv.Stats(); got.SessionsEnded != 1 {
		t.Errorf("the server saw %d sessions ended, want 1", got.SessionsEnded)
	}
}

// Spec section 3: Close waits up to 5 seconds for the EndSession reply, closes
// the socket whatever happened and never returns an EndSession failure.
func TestCloseNeverReturnsAnEndSessionFailure(t *testing.T) {
	cases := map[string]xmlatest.EndSessionReply{
		"the server answers with a fault":   xmlatest.EndSessionFaults,
		"the server closes the socket":      xmlatest.EndSessionHangsUp,
		"the server's reply does not parse": xmlatest.EndSessionGarbage,
	}
	for name, reply := range cases {
		t.Run(name, func(t *testing.T) {
			srv := xmlatest.Start(t, xmlatest.Options{EndSession: reply})
			conn := open(t, srv)

			if err := conn.Close(); err != nil {
				t.Fatalf("Close: %v", err)
			}
			srv.AwaitDisconnect(t)
		})
	}
}

func TestCloseGivesUpOnAnEndSessionThatNeverReplies(t *testing.T) {
	xmla.SetEndSessionWait(t, 150*time.Millisecond)
	srv := xmlatest.Start(t, xmlatest.Options{EndSession: xmlatest.EndSessionNeverReplies})
	conn := open(t, srv)

	start := time.Now()
	if err := conn.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if took := time.Since(start); took < 150*time.Millisecond || took > 5*time.Second {
		t.Errorf("Close took %v on a wait of 150ms", took)
	}
	srv.AwaitDisconnect(t)
}

func TestTheEndSessionWaitIsFiveSeconds(t *testing.T) {
	if got := xmla.EndSessionWait(); got != 5*time.Second {
		t.Errorf("Close waits %v for EndSession, want 5s", got)
	}
}

func TestCloseAfterTheServerHasGoneOnlyClosesTheSocket(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{})
	conn := open(t, srv)
	srv.DropConnections()

	if err := conn.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}
