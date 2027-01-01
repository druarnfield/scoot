//go:build windows

package xmla

// The trace of #558: logins to real SSAS through SSPI as the account the test
// binary runs as, each said aloud. Nothing here asserts: what is seen is the
// answer, and every line that begins RESULT is a part of it.

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/user"
	"strings"
	"testing"
	"time"
)

var (
	traceMode     = flag.String("sspi-mode", "", "tabular or multidimensional; empty skips the trace")
	traceHost     = flag.String("sspi-host", "localhost", "the server")
	tracePort     = flag.Int("sspi-port", 0, "the port, for a default instance")
	traceInstance = flag.String("sspi-instance", "", "the instance, for a named one")
	traceDatabase = flag.String("sspi-database", "", "the database")
)

const (
	fullReq    = iscReqConfidentiality | iscReqIntegrity | iscReqReplayDetect | iscReqSequenceDetect | iscReqConnection
	minimalReq = iscReqConfidentiality | iscReqConnection
)

type traceVariant struct {
	name     string
	pkg      string
	target   string
	req      uint32
	strict   bool // Conn.login unchanged
	padOffer int
	chunk    int
	tamper   string
}

func TestSSPITrace(t *testing.T) {
	if *traceMode == "" {
		t.Skip("no -sspi-mode")
	}
	who := "unknown"
	if u, err := user.Current(); err == nil {
		who = u.Username
	}
	t.Logf("RESULT the process runs as %q; server %s, port %d, instance %q, database %q, mode %s",
		who, *traceHost, *tracePort, *traceInstance, *traceDatabase, *traceMode)

	spn := "MSOLAPSvc.3/" + *traceHost
	if *traceInstance != "" {
		spn += ":" + *traceInstance
	}
	machine, _ := os.Hostname()
	variants := []traceVariant{
		{name: "negotiate, no target, Conn.login unchanged", pkg: "Negotiate", req: fullReq, strict: true, padOffer: -1},
		{name: "negotiate, no target, loose loop", pkg: "Negotiate", req: fullReq, padOffer: -1},
		{name: "negotiate, target " + spn + ", Conn.login unchanged", pkg: "Negotiate", target: spn, req: fullReq, strict: true, padOffer: -1},
		{name: "negotiate, target " + spn + ", loose loop", pkg: "Negotiate", target: spn, req: fullReq, padOffer: -1},
		{name: "negotiate, a target no server has, loose loop", pkg: "Negotiate", target: "MSOLAPSvc.3/nosuchhost", req: fullReq, padOffer: -1},
		{name: "negotiate, target MSOLAPSvc.3/" + machine + " (the machine's own name), loose loop", pkg: "Negotiate", target: "MSOLAPSvc.3/" + machine, req: fullReq, padOffer: -1},
		{name: "negotiate, target MSOLAPSvc.3/127.0.0.1, loose loop", pkg: "Negotiate", target: "MSOLAPSvc.3/127.0.0.1", req: fullReq, padOffer: -1},
		{name: "control: package NTLM through SSPI, a target no server has, loose loop", pkg: "NTLM", target: "MSOLAPSvc.3/nosuchhost", req: fullReq, padOffer: -1},
		{name: "negotiate, no target, mutual authentication asked, loose loop", pkg: "Negotiate", req: fullReq | iscReqMutualAuth, padOffer: -1},
		{name: "negotiate, target, mutual authentication asked, loose loop", pkg: "Negotiate", target: spn, req: fullReq | iscReqMutualAuth, padOffer: -1},
		{name: "negotiate, no target, confidentiality and connection only, loose loop", pkg: "Negotiate", req: minimalReq, padOffer: -1},
		{name: "negotiate, no target, a padding buffer of 8 bytes offered, loose loop", pkg: "Negotiate", req: fullReq, padOffer: 8},
		{name: "negotiate, no target, frames of 32768 bytes, loose loop", pkg: "Negotiate", req: fullReq, padOffer: -1, chunk: 32768},
		{name: "negotiate, no target, first received frame with one bit flipped", pkg: "Negotiate", req: fullReq, padOffer: -1, tamper: "flip"},
		{name: "negotiate, no target, first received frame with its halves swapped", pkg: "Negotiate", req: fullReq, padOffer: -1, tamper: "swap"},
		{name: "control: package NTLM through SSPI, Conn.login unchanged", pkg: "NTLM", req: fullReq, strict: true, padOffer: -1},
		{name: "control: package NTLM through SSPI, loose loop", pkg: "NTLM", req: fullReq, padOffer: -1},
	}
	for _, v := range variants {
		t.Run(v.name, func(t *testing.T) { runTraceVariant(t, v) })
	}
	t.Run("control: scoot's own NTLM login with a password", func(t *testing.T) {
		name, password := os.Getenv("SCOOT_TEST_SSAS_USER"), os.Getenv("SCOOT_TEST_SSAS_PASSWORD")
		if name == "" || password == "" {
			t.Skip("no SCOOT_TEST_SSAS_USER and SCOOT_TEST_SSAS_PASSWORD in this process")
		}
		c, err := Open(context.Background(), Config{Host: *traceHost, Port: *tracePort, Instance: *traceInstance, Database: *traceDatabase, User: name, Password: password})
		t.Logf("RESULT Open as %q with scoot's own NTLM: %v", name, err)
		if err != nil {
			return
		}
		traceStatements(t, c)
		_ = c.Close()
	})
}

func runTraceVariant(t *testing.T, v traceVariant) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cfg := Config{Host: *traceHost, Port: *tracePort, Instance: *traceInstance, Database: *traceDatabase}
	port := cfg.Port
	if cfg.Instance != "" {
		found, err := lookupInstance(ctx, cfg, address(cfg.Host, browserPort))
		if err != nil {
			t.Logf("RESULT the Browser lookup failed: %v", err)
			return
		}
		port = found.Port
		t.Logf("the Browser gave port %d for instance %s", port, found.Name)
	}
	m := &sspiMechanism{pkg: v.pkg, target: v.target, req: v.req, padOffer: v.padOffer, chunk: v.chunk, tamper: v.tamper, log: t.Logf}
	defer m.close()
	var seal *sspiSealer
	c, err := connect(ctx, cfg, address(cfg.Host, port), ActivityLogin, func(c *Conn) error {
		var err error
		if v.strict {
			err = c.login(m)
			t.Logf("RESULT Conn.login, unchanged, with the SSPI mechanism: error %v, after %d calls of InitializeSecurityContext", err, m.calls)
		} else {
			err = looseLogin(t, c, m)
		}
		if err != nil {
			return err
		}
		s, err := m.Sealer()
		if err != nil {
			t.Logf("RESULT no sealer: %v", err)
			return err
		}
		seal = s.(*sspiSealer)
		c.seal, c.frames.s = s, s
		err = c.beginSession()
		t.Logf("RESULT BeginSession under the SSPI seal: error %v, session id given: %v", err, c.sessionID != "")
		return err
	})
	if err != nil {
		t.Logf("RESULT the variant ended before a statement: %v", err)
		return
	}
	traceStatements(t, c)
	_ = c.Close()
	t.Logf("RESULT frames: %d sealed, %d unsealed, %d EncryptMessage calls that came back with padding; %v", seal.sealed, seal.unsealed, seal.padded, seal.shapes)
}

// looseLogin is the Authenticate loop with no check of its own: it says what
// each side did, feeds the server's token back while the mechanism is not
// done, and drops a token that arrives once it is.
func looseLogin(t *testing.T, c *Conn, m *sspiMechanism) error {
	var in []byte
	for round := 1; round <= maxLoginRounds; round++ {
		out, done, err := m.Next(in)
		if err != nil {
			t.Logf("RESULT round %d: the mechanism failed: %v", round, err)
			return err
		}
		if len(out) == 0 && done {
			t.Logf("RESULT round %d: the client completed (SEC_E_OK) with no token to send; the last token on the wire was the server's", round)
			// Does the server send anything it was not asked for?
			_ = c.nc.SetReadDeadline(time.Now().Add(2 * time.Second))
			_, err := c.br.Peek(1)
			_ = c.nc.SetReadDeadline(time.Time{})
			t.Logf("RESULT a read of 2 seconds after completion, nothing having been sent: %v (a timeout means the server sent nothing more)", err)
			return nil
		}
		if len(out) == 0 {
			t.Logf("RESULT round %d: SEC_I_CONTINUE_NEEDED with an empty output token; an empty SspiHandshake is sent", round)
		}
		if err := c.send(authenticateEnvelope(out)); err != nil {
			t.Logf("RESULT round %d: the send failed: %v", round, err)
			return err
		}
		token, found, err := c.readHandshake()
		if err != nil {
			t.Logf("RESULT round %d: after the client's token (client done: %v) the read failed: %v", round, done, err)
			return err
		}
		t.Logf("round %d: the server answered, SspiHandshake element present: %v, %s", round, found, describeToken(token))
		if done {
			if len(token) == 0 {
				t.Logf("RESULT round %d: the client completed (SEC_E_OK) with a token to send, and the server answered it with an empty SspiHandshake; the last token was the client's", round)
			} else {
				t.Logf("RESULT round %d: the client completed (SEC_E_OK) with a token to send, and the server answered with a token of %d bytes AFTER completion; it is dropped, not fed back", round, len(token))
			}
			return nil
		}
		if len(token) == 0 {
			t.Logf("RESULT round %d: the server sent an EMPTY token while the client is not done; it is fed back as a zero-length buffer", round)
		}
		in = token
	}
	t.Logf("RESULT the handshake did not complete within %d rounds", maxLoginRounds)
	return fmt.Errorf("no completion in %d rounds", maxLoginRounds)
}

// traceStatements asks the server who it thinks is logged in, with a
// statement longer than two frames, and reads a rowset longer than one.
func traceStatements(t *testing.T, c *Conn) {
	who := `EVALUATE ROW("who", USERNAME())`
	if *traceMode == "multidimensional" {
		who = `WITH MEMBER [Measures].[who] AS UserName() SELECT [Measures].[who] ON 0 FROM [Adventure Works]`
	}
	for _, s := range []struct{ what, text string }{
		{"who the server says is logged in (a statement of over 7000 bytes)", who + strings.Repeat(" ", 7000)},
		{"a rowset of many frames", "SELECT [TABLE_NAME], [COLUMN_NAME] FROM $SYSTEM.DBSCHEMA_COLUMNS"},
	} {
		rows, err := c.Query(context.Background(), s.text)
		if err != nil {
			t.Logf("RESULT statement, %s: error %v", s.what, err)
			continue
		}
		n, first := 0, ""
		for rows.Next() {
			if n == 0 {
				var cells []string
				for _, v := range rows.Row() {
					cells = append(cells, fmt.Sprintf("%s %q", v.Kind, v.Str))
				}
				first = strings.Join(cells, ", ")
			}
			n++
		}
		err = rows.Err()
		_ = rows.Close()
		t.Logf("RESULT statement, %s: %d rows, error %v, first row: %s", s.what, n, err, first)
	}
}
