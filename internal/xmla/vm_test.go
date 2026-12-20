package xmla_test

// The client's cases that need a server on another machine (spec #123,
// acceptance checks 4, 12 and 20). `make test-ssas` runs them against the SSAS
// test VM, with the live suite; no CI job does, and the runner's server is on
// loopback. Nothing here prints the VM's address or account.

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// onVM is the VM's server of a mode, which must be another machine than this
// one, and a Config whose sockets the second result watches.
func onVM(t *testing.T, mode xmlatest.ServerKind) (xmlatest.LiveServer, xmla.Config, *xmlatest.Sockets) {
	t.Helper()
	srv := xmlatest.OnVM(t, mode)
	here, err := net.InterfaceAddrs()
	if err != nil {
		t.Fatal(err)
	}
	there, err := net.LookupIP(srv.Host)
	if err != nil {
		t.Fatal("the VM's host name has no address")
	}
	for _, ip := range there {
		for _, addr := range here {
			if own, ok := addr.(*net.IPNet); ok && own.IP.Equal(ip) || ip.IsLoopback() {
				t.Fatal("the server is this machine, not another one")
			}
		}
	}
	cfg, sockets := liveConfig(srv, srv.Database), &xmlatest.Sockets{}
	cfg.Dial = sockets.Dial
	return srv, cfg, sockets
}

// Acceptance check 4: the lookup over a real network, and of a
// Multidimensional named instance. The port the Browser gave is that
// instance's, since the cube's own total comes back over it.
func TestVMTheInstanceLookupFindsAMultidimensionalInstanceOverTheNetwork(t *testing.T) {
	srv, cfg, sockets := onVM(t, xmlatest.Multidimensional)
	if srv.Instance == "" || srv.Port != 0 {
		t.Fatal("the Multidimensional server is not named as an instance")
	}
	rows, err := openConfig(t, cfg).Query(context.Background(), `EVALUATE ROW("sales", [Internet Sales Amount])`)
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	if got := readAll(t, rows); len(got) != 1 || got[0][0].Text != "29358677.2207" {
		t.Errorf("read %+v, want one row holding 29358677.2207", got)
	}
	var ports []string
	for _, addr := range sockets.Addrs() {
		_, port, _ := net.SplitHostPort(addr)
		ports = append(ports, port)
	}
	if len(ports) != 2 || ports[0] != "2382" || ports[1] == "2382" {
		t.Errorf("the ports dialled are %v, want the Browser's 2382 and then the instance's own", ports)
	}
}

// Acceptance check 20: each server knows the login from this machine as the
// account it was made with, so it was NTLM that let it in and not a guest.
func TestVMAnNTLMLoginFromAnotherMachineIsTheAccounts(t *testing.T) {
	for _, mode := range xmlatest.ServerKinds {
		t.Run(string(mode), func(t *testing.T) {
			srv, cfg, _ := onVM(t, mode)
			at := target{mode: mode, cfg: cfg, cube: multidimensionalCube}
			if mode == xmlatest.Tabular {
				at.cube = tabularCubeOf(t, cfg)
			}
			rows := readAll(t, ask(t, at, openConfig(t, cfg), `WITH MEMBER [Measures].[who] AS UserName() SELECT {[Measures].[who]} ON 0 FROM [`+at.cube+`]`))
			if len(rows) != 1 || len(rows[0]) != 1 {
				t.Fatalf("read %d rows, want one cell", len(rows))
			}
			if !strings.EqualFold(rows[0][0].Text, srv.Account()) {
				t.Error("the server knows the login as another account")
			}
		})
	}
}

// slowMDX keeps the server busy for some seconds: for each product in each
// year it works through every customer, cell by cell.
const slowMDX = `WITH MEMBER [Measures].[slow] AS
  SUM([Customer].[Customer].[Customer].MEMBERS, IIF([Measures].[Internet Sales Amount] > 100, VBA!SQR([Measures].[Internet Sales Amount]), 0))
SELECT {[Measures].[slow]} ON 0, [Product].[Product].[Product].MEMBERS * [Date].[Calendar Year].[Calendar Year].MEMBERS ON 1 FROM [Adventure Works]`

// Acceptance check 12: how long a slow MDX statement takes to reach its
// schema block is what plan costs, since plan sends the statement and stops
// there. The figures are recorded and not judged; the statement must only be
// slow enough for them to say something.
func TestVMHowLongASlowMDXStatementTakesToReachItsSchemaBlock(t *testing.T) {
	_, cfg, _ := onVM(t, xmlatest.Multidimensional)
	conn := openConfig(t, cfg)
	sent := time.Now()
	rows, err := conn.Query(context.Background(), slowMDX)
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	schema := time.Since(sent)
	if !rows.Next() {
		t.Fatalf("no row: %v", rows.Err())
	}
	first, n := time.Since(sent), 1
	for rows.Next() {
		n++
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	whole := time.Since(sent)
	t.Logf("a slow MDX statement of %d rows reached its schema block after %s, its first row after %s and its end after %s: the schema block came %.0f%% of the way through",
		n, schema.Round(time.Millisecond), first.Round(time.Millisecond), whole.Round(time.Millisecond), 100*schema.Seconds()/whole.Seconds())
	if whole < 3*time.Second {
		t.Errorf("the statement took %s in all, which is not slow: give it more to compute", whole)
	}
}
