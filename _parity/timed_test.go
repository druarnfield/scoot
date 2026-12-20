package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// timed sets one timed query, whose every answer takes as long as given.
func timed(t *testing.T, forkTakes, scootTakes time.Duration) *harness {
	h := newHarness(t)
	const statement = "EVALUATE big"
	document := xmlatest.Rowset(typed, row1, row2)
	h.query("sales/timed/big.dax", statement, document, document)
	h.scoot.ReplyAfter(statement, document, scootTakes)
	// The sides take turns at going first, so that neither always finds
	// what the other has warmed.
	fork := h.turns[0]
	h.turns = []*xmlatest.Server{fork, h.scoot, h.scoot, fork, fork, h.scoot, h.scoot}
	h.delay = map[*xmlatest.Server]time.Duration{fork: forkTakes}
	return h
}

func TestScootSlowerThanTheBarFails(t *testing.T) {
	t.Parallel()
	h := timed(t, 0, time.Second)
	code, out := h.run("-timed")
	if code != 1 {
		t.Errorf("scoot slower: exit %d, want 1", code)
	}
	wantLine(t, out, "fail sales/timed/big.dax")
	wantLine(t, out, "time: ")
}

func TestScootWithinTheBarPasses(t *testing.T) {
	t.Parallel()
	h := timed(t, time.Second, 0)
	code, out := h.run("-timed")
	if code != 0 {
		t.Errorf("the fork slower: exit %d, want 0", code)
	}
	wantLine(t, out, "pass sales/timed/big.dax: 2 rows")
	if got := h.scoot.Stats().Statements; got != 3 {
		t.Errorf("scoot read the query %d times, want 3", got)
	}
}

func TestTheWholePathIsTimedOnceWithAProfile(t *testing.T) {
	t.Parallel()
	h := timed(t, time.Second, 0)
	profile := filepath.Join(t.TempDir(), "cpu")
	code, out := h.run("-timed", "-profile", profile)
	if code != 0 {
		t.Errorf("exit %d, want 0", code)
	}
	wantLine(t, out, "whole path, profiled: 2 rows")
	if info, err := os.Stat(profile); err != nil || info.Size() == 0 {
		t.Errorf("the profile: %v, %v", info, err)
	}
	if got := h.scoot.Stats().Statements; got != 4 {
		t.Errorf("scoot read the query %d times, want three and the profiled one", got)
	}
}

// A timed query is for -timed, and the others are not.
func TestATimedQueryIsNoPartOfThePlainRun(t *testing.T) {
	t.Parallel()
	h := timed(t, 0, 0)
	if code, out := h.run(); code != exitSetup || !strings.Contains(out, "holds no query") {
		t.Errorf("exit %d, want %d and that there is no query", code, exitSetup)
	}
}

// What the owner records of a real server: nothing in it is a name, a value,
// a count or a server's words.
func TestAVerdictHoldsNoNames(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	good := xmlatest.Rowset(typed, row1)
	h.query("sales/a.dax", "EVALUATE a", good, good)
	h.query("sales/b.dax", "EVALUATE b", good, xmlatest.Rowset(typed, row2))
	h.query("sales/c.dax", "EVALUATE c", good, xmlatest.Fault(xmlatest.Error{Code: 0xC10A0049, Description: "Sales is not there"}))

	code, out := h.run("-verdict")
	if want := "1 pass\n2 fail\n3 fail\nfail\n"; code != 1 || out != want {
		t.Errorf("exit %d, output %q; want 1 and %q", code, out, want)
	}

	if err := os.Mkdir(filepath.Join(h.queries, "margins"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(h.queries, "margins", "x.dax"), []byte("EVALUATE x"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out = h.run("-verdict")
	if code != exitSetup || regexp.MustCompile(`(?i)margins|sales`).MatchString(out) {
		t.Errorf("a set with no address: exit %d, output %q; want %d and no name", code, out, exitSetup)
	}
}

func TestAVerdictOfASetThatPasses(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	good := xmlatest.Rowset(typed, row1)
	h.query("sales/a.dax", "EVALUATE a", good, good)
	if code, out := h.run("-verdict"); code != 0 || out != "1 pass\npass\n" {
		t.Errorf("exit %d, output %q; want 0 and one pass", code, out)
	}
}
