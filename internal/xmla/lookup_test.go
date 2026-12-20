package xmla_test

// The instance lookup (spec #123, sections 3, 4 and 7), through Open against
// the fake server's Browser side.

import (
	"context"
	"errors"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// named is a Config that names an instance in place of the fake's port.
func named(srv *xmlatest.Server, instance string) xmla.Config {
	cfg := config(srv)
	cfg.Port, cfg.Instance = 0, instance
	return cfg
}

func TestOpenLooksUpTheInstancesPort(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{Browser: &xmlatest.Browser{Instance: "FINANCE"}})

	conn, err := xmla.Open(context.Background(), named(srv, "FINANCE"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	_ = conn.Close()
	if got := srv.Stats(); got.Lookups != 1 || got.Logins != 1 {
		t.Errorf("the fake saw %d lookups and %d logins, want 1 and 1", got.Lookups, got.Logins)
	}
}

// failNamed opens by instance name, wants a failure of the kind and returns it.
func failNamed(t *testing.T, srv *xmlatest.Server, instance string, kind xmla.ErrorKind) *xmla.Error {
	t.Helper()
	conn, err := xmla.Open(context.Background(), named(srv, instance))
	if err == nil {
		_ = conn.Close()
		t.Fatal("Open succeeded")
	}
	wantKind(t, err, kind)
	var xe *xmla.Error
	errors.As(err, &xe)
	return xe
}

func TestEveryOpenLooksTheInstanceUpAgain(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{Browser: &xmlatest.Browser{Instance: "FINANCE"}})
	for range 2 {
		conn, err := xmla.Open(context.Background(), named(srv, "FINANCE"))
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		_ = conn.Close()
	}
	if got := srv.Stats().Lookups; got != 2 {
		t.Errorf("the Browser was asked %d times for two connections, want 2", got)
	}
}

func TestTheInstanceNameMatchesWithoutRegardToCase(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{Browser: &xmlatest.Browser{Instance: "FINANCE"}})

	conn, err := xmla.Open(context.Background(), named(srv, "Finance"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	_ = conn.Close()
}

// eventConn records the close of one socket.
type eventConn struct {
	net.Conn
	closed func()
}

func (c eventConn) Close() error {
	c.closed()
	return c.Conn.Close()
}

// The Browser leaves the socket open after it has answered.
func TestTheLookupSocketIsClosedBeforeTheInstanceIsConnectedTo(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{Browser: &xmlatest.Browser{Instance: "FINANCE"}})
	cfg := named(srv, "FINANCE")
	var mu sync.Mutex
	var events []string
	record := func(s string) {
		mu.Lock()
		defer mu.Unlock()
		events = append(events, s)
	}
	cfg.Dial = func(ctx context.Context, network, addr string) (net.Conn, error) {
		what := "instance"
		if strings.HasSuffix(addr, ":2382") {
			what = "browser"
		}
		record("dial " + what)
		nc, err := (&net.Dialer{}).DialContext(ctx, network, addr)
		if err != nil {
			return nil, err
		}
		return eventConn{nc, func() { record("close " + what) }}, nil
	}

	conn, err := xmla.Open(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	_ = conn.Close()
	srv.AwaitDisconnect(t)

	if want := []string{"dial browser", "close browser", "dial instance", "close instance"}; !slices.Equal(events, want) {
		t.Errorf("events are %q, want %q", events, want)
	}
}

func TestTheLookupReadsAReplyHoweverItIsSplit(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{
		Browser: &xmlatest.Browser{Instance: "FINANCE"}, RecordBytes: 5, WriteBytes: 3,
	})

	conn, err := xmla.Open(context.Background(), named(srv, "FINANCE"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	_ = conn.Close()
}

func TestAnUnknownInstanceFailsOpenAsARefusal(t *testing.T) {
	// The second name must reach the Browser as a name, not as XML.
	for _, name := range []string{"NOSUCH", "A&B</INSTANCE_NAME>"} {
		t.Run(name, func(t *testing.T) {
			srv := xmlatest.Start(t, xmlatest.Options{Browser: &xmlatest.Browser{Instance: "FINANCE"}})

			xe := failNamed(t, srv, name, xmla.Refused)

			if xe.Instance != nil {
				t.Errorf("the error carries an instance the Browser does not know: %+v", *xe.Instance)
			}
			if !strings.Contains(xe.Error(), name) {
				t.Errorf("the error does not name the instance: %v", xe)
			}
			if got := srv.Stats(); got.Lookups != 1 || got.Connections != 0 {
				t.Errorf("the fake saw %d lookups and %d connections to the server, want 1 and 0", got.Lookups, got.Connections)
			}
			srv.AwaitDisconnect(t)
		})
	}
}

func TestAStoppedInstanceIsTriedAndItsStateIsKept(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{Browser: &xmlatest.Browser{Instance: "FINANCE", Stopped: true}})

	// A refused connect, not a refusal read out of the state.
	xe := failNamed(t, srv, "finance", xmla.Connection)

	var op *net.OpError
	if !errors.As(xe, &op) || op.Op != "dial" {
		t.Errorf("the error is not a failed dial: %v", xe)
	}
	if want := (xmla.Instance{Name: "FINANCE", Port: srv.Port(), State: 1}); xe.Instance == nil || *xe.Instance != want {
		t.Errorf("the error carries instance %+v, want %+v", xe.Instance, want)
	}
}

func TestAStoppedInstanceThatAnswersIsOpened(t *testing.T) {
	// The state is only for wording: a row may be out of date.
	srv := xmlatest.Start(t, xmlatest.Options{Browser: &xmlatest.Browser{Instance: "FINANCE", State: 1}})

	conn, err := xmla.Open(context.Background(), named(srv, "FINANCE"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	_ = conn.Close()
}

func TestARefusedLoginAfterALookupCarriesTheInstance(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{Browser: &xmlatest.Browser{Instance: "FINANCE"}})
	cfg := named(srv, "FINANCE")
	cfg.Password = "not the password"

	_, err := xmla.Open(context.Background(), cfg)
	if err == nil {
		t.Fatal("Open succeeded with a wrong password")
	}
	wantKind(t, err, xmla.Refused)
	var xe *xmla.Error
	if errors.As(err, &xe); xe.Instance == nil || xe.Instance.State != 4 {
		t.Errorf("the error carries instance %+v; without one it reads as an unknown name", xe.Instance)
	}
}

func TestABrowserThatDoesNotAnswerIsAFailureOfTheLookup(t *testing.T) {
	cases := map[string]struct {
		browser xmlatest.Browser
		kind    xmla.ErrorKind
	}{
		"nothing listens on 2382":    {xmlatest.Browser{Reply: xmlatest.BrowserNotRunning}, xmla.Connection},
		"it closes the socket":       {xmlatest.Browser{Reply: xmlatest.BrowserHangsUp}, xmla.Connection},
		"it answers with a fault":    {xmlatest.Browser{Reply: xmlatest.BrowserFaults}, xmla.Refused},
		"its reply is not XML":       {xmlatest.Browser{Reply: xmlatest.BrowserGarbage}, xmla.Response},
		"its reply is not a rowset":  {xmlatest.Browser{Reply: xmlatest.BrowserSendsNoRowset}, xmla.Response},
		"the port is not a number":   {xmlatest.Browser{Port: "none"}, xmla.Response},
		"the port is not a TCP port": {xmlatest.Browser{Port: "65536"}, xmla.Response},
		"the port is empty":          {xmlatest.Browser{Port: " "}, xmla.Response},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			c.browser.Instance = "FINANCE"
			srv := xmlatest.Start(t, xmlatest.Options{Browser: &c.browser})

			xe := failNamed(t, srv, "FINANCE", c.kind)

			if xe.Instance != nil {
				t.Errorf("the error carries an instance: %+v", *xe.Instance)
			}
			if got := srv.Stats().Connections; got != 0 {
				t.Errorf("the client connected to the server %d times, want none", got)
			}
			srv.AwaitDisconnect(t)
		})
	}
}

func TestAFaultFromTheBrowserKeepsItsCodeAndMessage(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{Browser: &xmlatest.Browser{Instance: "FINANCE", Reply: xmlatest.BrowserFaults}})

	xe := failNamed(t, srv, "FINANCE", xmla.Refused)

	if xe.Code != "0xC10C002E" || !strings.Contains(xe.Message, "INSTANCE_NAME restriction is required") {
		t.Errorf("code %q, message %q", xe.Code, xe.Message)
	}
}

func TestOpensFixedLimitCoversTheLookup(t *testing.T) {
	xmla.SetOpenLimit(t, 150*time.Millisecond)
	srv := xmlatest.Start(t, xmlatest.Options{Browser: &xmlatest.Browser{Instance: "FINANCE", Reply: xmlatest.BrowserNeverReplies}})

	start := time.Now()
	_ = failNamed(t, srv, "FINANCE", xmla.Connection)
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("Open took %v to give up on a limit of 150ms", took)
	}
	srv.AwaitDisconnect(t)
}

func TestTheLookupAndTheLoginShareOneLimit(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{Browser: &xmlatest.Browser{Instance: "FINANCE"}})
	cfg := named(srv, "FINANCE")
	var deadlines []time.Time
	cfg.Dial = func(ctx context.Context, network, addr string) (net.Conn, error) {
		d, _ := ctx.Deadline()
		deadlines = append(deadlines, d)
		return (&net.Dialer{}).DialContext(ctx, network, addr)
	}

	start := time.Now()
	conn, err := xmla.Open(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	opened := time.Now()
	_ = conn.Close()

	if len(deadlines) != 2 || !deadlines[0].Equal(deadlines[1]) {
		t.Fatalf("the two connects have deadlines %v, want one and the same", deadlines)
	}
	if d := deadlines[0]; d.Before(start.Add(30*time.Second)) || d.After(opened.Add(30*time.Second)) {
		t.Errorf("the deadline is %v after Open began, want 30s", d.Sub(start))
	}
}

func TestCancellingTheContextStopsTheLookup(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{Browser: &xmlatest.Browser{Instance: "FINANCE", Reply: xmlatest.BrowserNeverReplies}})
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(50*time.Millisecond, cancel)

	_, err := xmla.Open(ctx, named(srv, "FINANCE"))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Open returned %v, want an error that is context.Canceled", err)
	}
}

func TestOpenTakesAPortOrAnInstance(t *testing.T) {
	for name, set := range map[string]func(*xmla.Config){
		"both":    func(c *xmla.Config) { c.Port, c.Instance = 2383, "FINANCE" },
		"neither": func(c *xmla.Config) { c.Port, c.Instance = 0, "" },
	} {
		t.Run(name, func(t *testing.T) {
			cfg := xmla.Config{Host: "127.0.0.1", User: "u", Password: "p"}
			cfg.Dial = func(context.Context, string, string) (net.Conn, error) {
				t.Error("Open dialled")
				return nil, errors.New("no")
			}
			set(&cfg)

			_, err := xmla.Open(context.Background(), cfg)
			if err == nil {
				t.Fatal("Open succeeded")
			}
			if !strings.Contains(err.Error(), "exactly one of Port and Instance") {
				t.Errorf("the error does not say what is wrong: %v", err)
			}
		})
	}
}
