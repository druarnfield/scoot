package ssas_test

// The time limit and cancel (SSAS spec #123, sections 6 and 8): a statement
// has a deadline from the moment it is sent until its last row is read, and
// a statement stopped by it, or by a cancel, leaves none of its rows.

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/ssas"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// stalled is a fake that answers the statement with a schema block, this
// many rows and then silence, the socket left open.
func stalled(t *testing.T, rows int) *xmlatest.Server {
	t.Helper()
	whole := manyRows(rows + 1)
	srv := xmlatest.Start(t, xmlatest.Options{})
	srv.Stall(statement, whole[:strings.LastIndex(whole, "<row>")])
	return srv
}

// staging is a Stage call running on its own goroutine.
type staging struct {
	db      *duck.DB
	started time.Time
	done    chan error
}

func startStage(ctx context.Context, t *testing.T, st *ssas.Statement) *staging {
	t.Helper()
	s := &staging{db: duckDB(t), started: time.Now(), done: make(chan error, 1)}
	go func() {
		_, err := st.Stage(ctx, s.db, "extract", ssas.Staging{Names: serverNames(st)})
		s.done <- err
	}()
	return s
}

// stopped is the error Stage gave, which it must give within the bound of
// being started. A stopped statement leaves none of its rows.
func (s *staging) stopped(t *testing.T, bound time.Duration) error {
	t.Helper()
	select {
	case err := <-s.done:
		if err == nil {
			t.Fatal("Stage succeeded")
		}
		if took := time.Since(s.started); took > bound {
			t.Errorf("Stage returned after %s, want within %s", took, bound)
		}
		if got := tables(t, s.db); len(got) != 0 {
			t.Errorf("the stopped statement left %v", got)
		}
		return err
	case <-time.After(bound + 5*time.Second):
		t.Fatalf("Stage had not returned %s after it was started", bound+5*time.Second)
		return nil
	}
}

// isTheTimeLimit fails the test unless the error is the time limit's and
// says so, and is not a cancel.
func isTheTimeLimit(t *testing.T, err error, limit time.Duration) {
	t.Helper()
	var reached *ssas.TimeLimitError
	if !errors.As(err, &reached) || reached.Limit != limit {
		t.Fatalf("the error is not the time limit of %s: %v", limit, err)
	}
	if !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		t.Errorf("the error must be a deadline and not a cancel: %v", err)
	}
	if !strings.Contains(err.Error(), "time limit") {
		t.Errorf("the error does not say the time limit was reached: %v", err)
	}
}

// A statement whose rows stop coming is stopped at its time limit: the
// stage fails with an error that says so, the socket is closed and no table
// is left.
func TestAStatementPastItsTimeLimitIsStoppedAndSaysSo(t *testing.T) {
	const limit = time.Second
	srv := stalled(t, 3000)
	st, err := open(t, srv).Query(context.Background(), statement, limit)
	if err != nil {
		t.Fatal(err)
	}
	err = startStage(context.Background(), t, st).stopped(t, 4*time.Second)
	isTheTimeLimit(t, err, limit)
	srv.AwaitDisconnect(t)
}

// The limit is worded in minutes, as a project file gives it.
func TestTheTimeLimitErrorNamesTheLimit(t *testing.T) {
	for limit, want := range map[time.Duration]string{
		time.Minute:            "the statement reached its time limit of 1 minute and was stopped",
		30 * time.Minute:       "the statement reached its time limit of 30 minutes and was stopped",
		250 * time.Millisecond: "the statement reached its time limit of 250ms and was stopped",
	} {
		if got := (&ssas.TimeLimitError{Limit: limit}).Error(); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

// The limit runs from the moment the statement is sent: a server that
// sends no byte fails Query itself at the limit.
func TestTheTimeLimitCoversTheWaitForTheSchemaBlock(t *testing.T) {
	const limit = 200 * time.Millisecond
	srv := xmlatest.Start(t, xmlatest.Options{})
	srv.Stall(statement, "")
	started := time.Now()
	_, err := open(t, srv).Query(context.Background(), statement, limit)
	if took := time.Since(started); took > 3*time.Second {
		t.Errorf("Query returned after %s", took)
	}
	isTheTimeLimit(t, err, limit)
	srv.AwaitDisconnect(t)
}

// The limit does not start again when the rows start to be staged: time
// that passed since the statement was sent is spent.
func TestTheTimeLimitIsNotStartedAgainByStage(t *testing.T) {
	const limit = 2 * time.Second
	st, err := open(t, stalled(t, 3)).Query(context.Background(), statement, limit)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(1500 * time.Millisecond)
	// Half a second of the limit is left; a limit started again would take two.
	err = startStage(context.Background(), t, st).stopped(t, 1500*time.Millisecond)
	isTheTimeLimit(t, err, limit)
}

// The limit is reached whoever the statement is waiting on. With every row
// sent and nobody taking them, the socket is still closed at the limit, and
// a stage that starts after it fails as the time limit.
func TestTheTimeLimitIsReachedWhileNobodyTakesTheRows(t *testing.T) {
	const limit = time.Second
	srv := serve(t, manyRows(50_000))
	st, err := open(t, srv).Query(context.Background(), statement, limit)
	if err != nil {
		t.Fatal(err)
	}
	srv.AwaitDisconnect(t)
	err = startStage(context.Background(), t, st).stopped(t, 3*time.Second)
	isTheTimeLimit(t, err, limit)
}

// isTheCancel fails the test unless the error is a cancel and not the time
// limit.
func isTheCancel(t *testing.T, err error) {
	t.Helper()
	var reached *ssas.TimeLimitError
	if !errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.As(err, &reached) {
		t.Errorf("the error must be a cancel and not the time limit: %v", err)
	}
}

// Cancelling stops a stage whose table function is waiting on an empty
// queue: the server sent the schema block and no row. The error is the
// cancel, distinct from the time limit, and the socket is closed.
func TestCancellingStopsAStageWhoseFunctionWaitsOnAnEmptyQueue(t *testing.T) {
	srv := stalled(t, 0)
	st, err := open(t, srv).Query(context.Background(), statement, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := startStage(ctx, t, st)
	select {
	case err := <-s.done:
		t.Fatalf("Stage returned while the server was silent: %v", err)
	case <-time.After(200 * time.Millisecond):
	}
	cancel()
	isTheCancel(t, s.stopped(t, 2*time.Second))
	srv.AwaitDisconnect(t)
}

// A cancel with a cause of its own is reported with it.
func TestACancelIsReportedWithItsCause(t *testing.T) {
	st, err := open(t, stalled(t, 0)).Query(context.Background(), statement, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	why := errors.New("the run was interrupted")
	ctx, cancel := context.WithCancelCause(context.Background())
	s := startStage(ctx, t, st)
	time.AfterFunc(100*time.Millisecond, func() { cancel(why) })
	if err := s.stopped(t, 2*time.Second); !errors.Is(err, why) {
		t.Errorf("the error does not hold the cause: %v", err)
	}
}
