package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// The test's own program stands for a build of read where this is set: it
// asks the port it is given for the statement's answer.
const standsForRead = "SSASFLOOR_TEST_READ"

func TestMain(m *testing.M) {
	if os.Getenv(standsForRead) == "" {
		os.Exit(m.Run())
	}
	host := flag.String("host", "", "")
	port := flag.String("port", "", "")
	database := flag.String("database", "", "")
	language := flag.String("language", "", "")
	digest := flag.Bool("digest", false, "")
	flag.Parse()
	text, _ := io.ReadAll(os.Stdin)
	conn, err := net.Dial("tcp", net.JoinHostPort(*host, *port))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	first, _, _ := strings.Cut(string(text), " ")
	fmt.Fprintf(conn, "%s %s %s %v\n", first, *database, *language, *digest)
	answer, _ := io.ReadAll(conn)
	_ = json.NewEncoder(os.Stdout).Encode(reading{Rows: int64(len(answer)), Commit: "c0ffee"})
	os.Exit(0)
}

// A build is given the statement, its database and its language, and the
// server's own port or a relay's in front of it, which it is not told of.
func TestABuildReadsTheServerOrTheRelayBeforeIt(t *testing.T) {
	t.Setenv(standsForRead, "1")
	self, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	programs := t.TempDir()
	name := released.program
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if err := os.WriteFile(filepath.Join(programs, name), self, 0o755); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	asked := make(chan string, 1)
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			b := make([]byte, 256)
			n, _ := conn.Read(b)
			asked <- string(b[:n])
			_, _ = conn.Write(make([]byte, 5000))
			conn.Close()
		}
	}()
	host, port, _ := net.SplitHostPort(listener.Addr().String())
	read := process(t.Context(), programs, server{host: host, port: port})
	for _, c := range []struct {
		line    line
		asks    string
		carried int64
	}{
		{line{statement: tabularDense}, "SELECT bench mdx true\n", 0},
		{line{statement: tabularFact, mbit: 100}, "EVALUATE bench dax true\n", 5000},
		{line{statement: tabularDense}, "SELECT bench mdx true\n", 0}, // and not the relay's port, which is gone
	} {
		r, err := read(c.line, released, true)
		if err != nil {
			t.Fatal(err)
		}
		if got := <-asked; got != c.asks {
			t.Errorf("the server was asked %q, want %q", got, c.asks)
		}
		if r.Rows != 5000 || r.Carried != c.carried || r.Commit != "c0ffee" {
			t.Errorf("the read gave %+v, want 5000 rows and %d bytes carried", r, c.carried)
		}
	}
}

// The driver is started through the script that gives it the reader's account,
// with the server named as scoot is given it: a port, or an instance.
func TestTheDriverIsStartedThroughItsScript(t *testing.T) {
	for _, c := range []struct {
		at    server
		named string
	}{
		{server{host: "localhost", port: "2383"}, "localhost:2383"},
		{server{host: "localhost", instance: "SCOOTMD"}, `localhost\SCOOTMD`},
	} {
		got := command(t.Context(), "builds", c.at, line{statement: cubeDense}, driver, true).Args
		if want := []string{"-File", "scripts/ssas-runner/floor-driver.ps1", "-Server", c.named, "-Database", "benchmd"}; !slices.Equal(got[len(got)-len(want):], want) {
			t.Errorf("the driver is started by %q, want it to end in %q", got, want)
		}
	}
	if _, err := os.Stat("../../../scripts/ssas-runner/floor-driver.ps1"); err != nil {
		t.Error(err)
	}
}

// A read that is still going at the limit is stopped, and its error says so:
// what GitHub stops in the middle of a step leaves no log to say where it was.
func TestAReadThatNeverEndsIsStoppedAtTheLimit(t *testing.T) {
	t.Setenv(standsForRead, "1")
	self, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	programs := t.TempDir()
	name := released.program
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if err := os.WriteFile(filepath.Join(programs, name), self, 0o755); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	ctx, stop := context.WithCancelCause(t.Context())
	go func() {
		// Connected, and never answered.
		if conn, err := listener.Accept(); err == nil {
			defer conn.Close()
			stop(errLimit)
			<-t.Context().Done()
		}
	}()
	host, port, _ := net.SplitHostPort(listener.Addr().String())
	if _, err := process(ctx, programs, server{host: host, port: port})(line{statement: tabularDense}, released, false); !errors.Is(err, errLimit) {
		t.Errorf("the read ended with %v, want %v", err, errLimit)
	}
}
