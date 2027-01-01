package local_test

// A connection to a remote file source that dies before a listing (issue
// #451), end to end against an ftp server in the test's own process, which
// hangs up when it is told to.

import (
	"context"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/ftpsource/ftptest"
)

// twoFeeds is a project with two pipelines on one ftp source, a_orders and
// then b_returns, whose server hangs up when it is first asked for the folder
// of b_returns, once: as one does that gave the connection up meanwhile. From
// then on it refuses the login, when refuses is set.
func twoFeeds(t *testing.T, refuses bool) (ftpDrop, *ftptest.Fake) {
	t.Helper()
	var hungUp atomic.Bool
	fake := &ftptest.Fake{MLSD: true, Answer: func(command, argument string) (string, bool) {
		switch {
		case command == "CWD" && strings.HasSuffix(argument, "/returns") && hungUp.CompareAndSwap(false, true):
			return "", true
		case command == "PASS" && refuses && hungUp.Load():
			return "530 Login incorrect.", true
		}
		return "", false
	}}
	r := newFTPDrop(t, fake.Serve(t,
		ftptest.File{Name: "in/orders-1.csv", Content: []byte(mondayOrders), Modified: ftpMonday},
		ftptest.File{Name: "returns/returns-1.csv", Content: []byte(tuesdayOrders), Modified: ftpTuesday}), ".")
	pipeline := func(files, target string) string {
		return "source: drop\nfiles: " + files + "\nformat: csv\ntarget: " + r.f.Table(target) + "\nstrategy: append\n" + ordersColumns
	}
	writeIn(t, r.dir, map[string]string{
		"pipelines/a_orders.yaml":  pipeline("in/orders-*.csv", "a_orders"),
		"pipelines/b_returns.yaml": pipeline("returns/returns-*.csv", "b_returns"),
		"pipelines/c_returns.yaml": pipeline("returns/returns-*.csv", "c_returns"),
	})
	return r, fake
}

func logins(fake *ftptest.Fake) int {
	n := 0
	for _, command := range fake.Commands() {
		if command == "PASS" {
			n++
		}
	}
	return n
}

var feeds = []string{"a_orders", "b_returns", "c_returns"}

func TestAPlanConnectsAgainWhenItsConnectionToAFileSourceDiedBetweenTwoPipelines(t *testing.T) {
	t.Parallel()
	r, fake := twoFeeds(t, false)
	result, err := local.New(engine.Options{LookupEnv: env(r.vars)}).Plan(context.Background(), engine.PlanRequest{ProjectDir: r.dir, Select: feeds})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range feeds {
		if p := planned(t, result, name); p.Block != nil {
			t.Errorf("%s is blocked: %+v", name, p.Block)
		}
	}
	if got := logins(fake); got != 2 {
		t.Errorf("the plan logged in %d times, want twice: at first, and once its connection had died", got)
	}
}

// The new login may be the one that is refused: its answer is the source's,
// and the pipelines after it do not ask for another. They give the answer and
// not the attempts, of which they made none.
func TestALoginRefusedForAListingIsNotAskedAgain(t *testing.T) {
	t.Parallel()
	const refused = "530 Login incorrect."
	// saysAttempts holds that only the pipeline that made attempts says so.
	saysAttempts := func(t *testing.T, name, message string) {
		t.Helper()
		if made := name == "b_returns"; strings.Contains(message, "after 2 attempts: ") != made || strings.Contains(message, "attempt") != made {
			t.Errorf("%s says %q; it made attempts: %t", name, message, made)
		}
		if start := "the source drop could not be connected to: could not log in: "; name == "c_returns" && !strings.HasPrefix(message, start) {
			t.Errorf("%s says %q, want it to start %q", name, message, start)
		}
	}
	t.Run("in a plan", func(t *testing.T) {
		t.Parallel()
		r, fake := twoFeeds(t, true)
		result, err := local.New(engine.Options{LookupEnv: env(r.vars)}).Plan(context.Background(), engine.PlanRequest{ProjectDir: r.dir, Select: feeds})
		if err != nil {
			t.Fatal(err)
		}
		for name, code := range map[string]engine.PipelineErrorCode{"b_returns": engine.BlockSourceMetadataFailed, "c_returns": engine.BlockSourceUnreachable} {
			if p := blockedBy(t, result, name, code); !strings.Contains(p.Block.Message, refused) {
				t.Errorf("%s is blocked with %q, want what the server said", name, p.Block.Message)
			} else {
				saysAttempts(t, name, p.Block.Message)
			}
		}
		if got := logins(fake); got != 2 {
			t.Errorf("the plan logged in %d times, want twice: the first login and the one refused", got)
		}
	})
	t.Run("in a run", func(t *testing.T) {
		t.Parallel()
		r, fake := twoFeeds(t, true)
		result, _, err := runWith(t, env(r.vars), engine.RunRequest{ProjectDir: r.dir, Select: feeds}, nil)
		if err != nil {
			t.Fatal(err)
		}
		var codes []engine.PipelineErrorCode
		for _, p := range result.Pipelines {
			if p.Error != nil {
				codes = append(codes, p.Error.Code)
				if !strings.Contains(p.Error.Message, refused) {
					t.Errorf("%s failed with %q, want what the server said", p.Pipeline, p.Error.Message)
				}
				saysAttempts(t, p.Pipeline, p.Error.Message)
			}
		}
		if want := []engine.PipelineErrorCode{engine.BlockSourceMetadataFailed, engine.BlockSourceUnreachable}; !slices.Equal(codes, want) {
			t.Errorf("the pipelines failed with %v, want %v", codes, want)
		}
		// One for each of the first two pipeline runs, and the one refused.
		if got := logins(fake); got != 3 {
			t.Errorf("the run logged in %d times, want 3", got)
		}
	})
}

// A run connects afresh for each pipeline, and its first listing can lose
// that connection too.
func TestARunListsAgainWhenItsFirstListingLosesTheConnection(t *testing.T) {
	t.Parallel()
	r, _ := twoFeeds(t, false)
	result, evs, err := runWith(t, env(r.vars), engine.RunRequest{ProjectDir: r.dir, Select: []string{"b_returns"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if p := loaded(t, result); *p.RowsInserted != 1 {
		t.Errorf("the run inserted %d rows, want 1", *p.RowsInserted)
	}
	retried := eventsOf(evs, engine.EventAttemptRetried)
	if len(retried) != 1 || !strings.Contains(retried[0].Message, "attempt 1 of 3") || !strings.Contains(retried[0].Message, "the connection to 127.0.0.1 was lost") {
		t.Errorf("the attempts tried again are %+v, want the listing's", retried)
	}
}
