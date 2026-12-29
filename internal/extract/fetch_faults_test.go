package extract_test

// What scoot does when a fetch stalls, drops, or meets a file that is
// changing (ADR 0020; file sources spec #394, section 13; issue #422),
// against a file source in this process: no container stops at an exact
// byte. The kind is nobody's: what is held here every remote kind has.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/extract"
	"github.com/druarnfield/scoot/internal/filesource"
	"github.com/druarnfield/scoot/internal/filesource/fakesource"
)

// listedAt is the modified time of every file a case puts.
var listedAt = time.Date(2026, 12, 20, 9, 30, 0, 0, time.UTC)

// orders is a CSV file of the ids from 1 to n.
func orders(n int) []byte {
	var b strings.Builder
	b.WriteString("id\n")
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "%d\n", i)
	}
	return []byte(b.String())
}

// faulty is a source query over a fake file source, and what the extract
// told of its fetches.
type faulty struct {
	t      *testing.T
	db     *duck.DB
	server *fakesource.Server
	conn   *extract.Connection
	query  *extract.SourceQuery

	mu      sync.Mutex
	retried []extract.Retry
	fetched []extract.Fetched
}

// overFake connects to the server and opens the files a pattern picks.
func overFake(t *testing.T, server *fakesource.Server, pattern string) *faulty {
	t.Helper()
	f := &faulty{t: t, db: duckDB(t), server: server}
	conn, err := extract.OverDriver(context.Background(), f.db, func(ctx context.Context) (filesource.Driver, error) {
		driver, err := server.Connect(ctx)
		if errors.Is(err, fakesource.ErrRefused) {
			return nil, fmt.Errorf("%w: %w", extract.ErrLoginRefused, err)
		}
		return driver, err
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(conn.Close)
	f.conn = conn
	progress := extract.Progress{
		Retried: func(r extract.Retry) {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.retried = append(f.retried, r)
		},
		FilesFetched: func(got extract.Fetched) {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.fetched = append(f.fetched, got)
		},
	}
	f.query, err = conn.Open(context.Background(), extract.Query{Files: &extract.Files{
		Pattern: pattern, Format: "csv", Columns: []extract.FileColumn{{Name: "id", Type: "int", Nullable: true}},
	}}, extract.Options{Progress: progress})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// spill is the directory the fetched copies are under.
func (f *faulty) spill() string {
	f.t.Helper()
	dir, err := f.db.TempDir(context.Background())
	if err != nil {
		f.t.Fatal(err)
	}
	return dir
}

// copies are the fetched copies left in the folders of them: every file but
// a folder's lock.
func (f *faulty) copies() []string {
	f.t.Helper()
	found, err := filepath.Glob(filepath.Join(f.spill(), "fetched-*", "[0-9]*"))
	if err != nil {
		f.t.Fatal(err)
	}
	return found
}

// nothingLeft fails the test unless a failed extract left no table and no
// fetched copy.
func (f *faulty) nothingLeft() {
	f.t.Helper()
	if n := tables(f.t, f.db); n != 0 {
		f.t.Errorf("the failed extract left %d tables", n)
	}
	if left := f.copies(); len(left) != 0 {
		f.t.Errorf("the failed extract left the fetched copies %v", left)
	}
}

func TestAConnectionCutPartWayIsTriedAgainOnANewConnectionFromTheFirstByte(t *testing.T) {
	server := fakesource.New()
	server.Put("orders.csv", orders(20000), listedAt)
	server.Put("returns.csv", orders(3), listedAt)
	// Twice it is cut, at two places: an attempt that went on from where
	// the one before it stopped would give rows twice, or too few.
	server.Fail("orders.csv", fakesource.Fault{After: 70000, Then: fakesource.Cut}, fakesource.Fault{After: 9, Then: fakesource.Cut})
	f := overFake(t, server, "*.csv")

	rows, err := f.query.Extract(context.Background(), "stage")
	if err != nil {
		t.Fatal(err)
	}
	if rows != 20003 {
		t.Errorf("the extract has %d rows, want the 20,000 of orders.csv and the 3 of returns.csv", rows)
	}
	var ids, sum int64
	if err := f.db.QueryRowContext(context.Background(), "SELECT count(DISTINCT id), sum(id) FROM stage").Scan(&ids, &sum); err != nil {
		t.Fatal(err)
	}
	if ids != 20000 || sum != 20000*20001/2+6 {
		t.Errorf("the extract has %d ids that sum to %d: not each row of each file once", ids, sum)
	}
	if got := server.Fetches("orders.csv"); got != 3 {
		t.Errorf("orders.csv was fetched %d times, want 3", got)
	}
	// The first connection, and a new one for each attempt after a cut one.
	if got := server.Connections(); got != 3 {
		t.Errorf("the server was connected to %d times, want 3", got)
	}
	if len(f.retried) != 2 {
		t.Fatalf("%d attempts were told of as tried again, want 2: %+v", len(f.retried), f.retried)
	}
	for i, r := range f.retried {
		if r.File != "orders.csv" || r.Attempt != i+1 || r.Of != 3 || r.Err == nil || !strings.Contains(r.Err.Error(), "the connection to the fake server was lost") {
			t.Errorf("retry %d was told as %+v", i+1, r)
		}
	}
	hashes := map[string]string{}
	for _, read := range f.query.FilesRead() {
		hashes[read.Name] = read.SHA256
	}
	if want := sha256Of(orders(20000)); hashes["orders.csv"] != want {
		t.Errorf("the hash of orders.csv is %s, want that of its bytes from the first to the last, %s", hashes["orders.csv"], want)
	}
	if len(f.fetched) != 1 || f.fetched[0].Files != 2 {
		t.Errorf("the fetch was told of as %+v, want once, of 2 files", f.fetched)
	}
	if left := f.copies(); len(left) != 0 {
		t.Errorf("the extract left the fetched copies %v", left)
	}
}

func sha256Of(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

// failed extracts and returns the error, which there must be.
func (f *faulty) failed() error {
	f.t.Helper()
	rows, err := f.query.Extract(context.Background(), "stage")
	if err == nil {
		f.t.Fatalf("the extract read %d rows and did not fail", rows)
	}
	return err
}

func TestAFileWhoseConnectionIsLostThreeTimesFailsTheExtractNamingIt(t *testing.T) {
	server := fakesource.New()
	server.Put("orders.csv", orders(100), listedAt)
	cut := fakesource.Fault{After: 50, Then: fakesource.Cut}
	server.Fail("orders.csv", cut, cut, cut, cut)
	f := overFake(t, server, "orders.csv")

	err := f.failed()
	for _, want := range []string{"after 3 attempts", "the data file orders.csv could not be fetched", "the connection to the fake server was lost"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the failure is %q, want it to say %q", err, want)
		}
	}
	if got := server.Fetches("orders.csv"); got != 3 {
		t.Errorf("orders.csv was fetched %d times, want 3 and no more", got)
	}
	if len(f.retried) != 2 {
		t.Errorf("%d attempts were told of as tried again, want 2: the third is the failure", len(f.retried))
	}
	f.nothingLeft()
}

func TestASourceThatSendsNoByteForTheLimitIsALostConnectionAndTheFileIsTriedAgain(t *testing.T) {
	server := fakesource.New()
	server.Put("orders.csv", orders(100), listedAt)
	// As a library that takes no context: only the closed connection ends
	// the fetch.
	server.Deaf()
	server.Fail("orders.csv", fakesource.Fault{After: 50, Then: fakesource.Stall})
	f := overFake(t, server, "orders.csv")
	extract.Silence(t, 250*time.Millisecond)

	started := time.Now()
	rows, err := f.query.Extract(context.Background(), "stage")
	if err != nil {
		t.Fatal(err)
	}
	if rows != 100 {
		t.Errorf("the extract has %d rows, want 100", rows)
	}
	if took := time.Since(started); took < 250*time.Millisecond {
		t.Errorf("the extract took %s: the stalled fetch was given up before the limit of 250ms", took)
	}
	if len(f.retried) != 1 || !strings.Contains(f.retried[0].Err.Error(), "no byte of it arrived for 250ms, so the connection was taken for lost") {
		t.Errorf("the attempts tried again are %+v, want the one that stalled", f.retried)
	}
	if got := server.Connections(); got != 2 {
		t.Errorf("the server was connected to %d times, want 2", got)
	}
}

func TestASourceThatStallsAtEveryAttemptFailsTheExtract(t *testing.T) {
	server := fakesource.New()
	server.Put("orders.csv", orders(100), listedAt)
	server.Deaf()
	stall := fakesource.Fault{Then: fakesource.Stall}
	server.Fail("orders.csv", stall, stall, stall)
	f := overFake(t, server, "orders.csv")
	extract.Silence(t, 100*time.Millisecond)

	err := f.failed()
	if !strings.Contains(err.Error(), "after 3 attempts: the data file orders.csv could not be fetched: no byte of it arrived for 100ms") {
		t.Errorf("the failure is %q", err)
	}
	if open := server.Open(); open != 0 {
		t.Errorf("%d connections are still open under fetches that were given up", open)
	}
	f.nothingLeft()
}

func TestALoginTheSourceRefusesIsNotAskedAgain(t *testing.T) {
	server := fakesource.New()
	server.Put("orders.csv", orders(100), listedAt)
	// The password is changed while the run is under way.
	server.Fail("orders.csv", fakesource.Fault{After: 50, Then: fakesource.Cut, Do: server.RefuseLogins})
	f := overFake(t, server, "orders.csv")

	err := f.failed()
	if !errors.Is(err, extract.ErrLoginRefused) {
		t.Errorf("the failure is %q, want the refused login", err)
	}
	// The first connection, and the one that was refused: no third.
	if got := server.Connections(); got != 2 {
		t.Errorf("the server was connected to %d times, want 2: a refused login is asked once", got)
	}
	f.nothingLeft()
}

func TestANewConnectionThatCannotBeMadeIsAnAttemptThatFailed(t *testing.T) {
	server := fakesource.New()
	server.Put("orders.csv", orders(100), listedAt)
	server.Fail("orders.csv", fakesource.Fault{After: 50, Then: fakesource.Cut, Do: func() { server.Down(1) }})
	f := overFake(t, server, "orders.csv")

	if rows, err := f.query.Extract(context.Background(), "stage"); err != nil || rows != 100 {
		t.Fatalf("the extract read %d rows, %v, want 100 at the third attempt", rows, err)
	}
	if len(f.retried) != 2 || !strings.Contains(f.retried[1].Err.Error(), "no new connection to the source could be made: the fake server is down") {
		t.Errorf("the attempts tried again are %+v", f.retried)
	}
	if got := server.Fetches("orders.csv"); got != 2 {
		t.Errorf("orders.csv was fetched %d times, want 2: the second attempt reached nothing", got)
	}
}

// The bytes that arrive are counted against the listing. More than it gave is
// a file that changed. Fewer may also be a transfer cut short of which the
// server said nothing, and the message names both. Neither is tried again.
func TestAFileWhoseBytesAreNotItsListedSizeFailsTheExtractAndIsNotTriedAgain(t *testing.T) {
	whole := orders(100)
	for name, c := range map[string]struct {
		arrange func(*fakesource.Server)
		want    string
	}{
		"fewer arrive": {
			func(s *fakesource.Server) { s.Fail("orders.csv", fakesource.Fault{After: 120, Then: fakesource.Short}) },
			"the data file orders.csv changed while it was fetched or its transfer was cut short: its listing gave it 295 bytes and 120 bytes arrived; nothing of it is loaded: run again, which cures both",
		},
		"more arrive": {
			func(s *fakesource.Server) { s.Put("orders.csv", orders(200), listedAt) },
			"the data file orders.csv changed while it was fetched: its listing gave it 295 bytes and 695 bytes arrived; nothing of it is loaded: run again once it is whole",
		},
	} {
		t.Run(name, func(t *testing.T) {
			server := fakesource.New()
			server.Put("orders.csv", whole, listedAt)
			f := overFake(t, server, "orders.csv")
			c.arrange(server)

			err := f.failed()
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("the failure is %q, want %q", err, c.want)
			}
			if got := server.Fetches("orders.csv"); got != 1 || len(f.retried) != 0 {
				t.Errorf("orders.csv was fetched %d times and %d attempts were tried again, want one fetch", got, len(f.retried))
			}
			f.nothingLeft()
		})
	}
}

// A file can change under a fetch and still arrive at its listed size, so
// the file set is listed again once it is fetched, and the two listings are
// compared.
func TestAFileWhoseListingDiffersOnceItIsFetchedFailsTheExtractAndIsNotTriedAgain(t *testing.T) {
	whole := orders(100)
	later := listedAt.Add(90 * time.Second)
	for name, c := range map[string]struct {
		during func(*fakesource.Server)
		want   string
	}{
		"it grows": {
			func(s *fakesource.Server) { s.Put("orders.csv", orders(200), later) },
			"the data file orders.csv changed while it was fetched: it was 295 bytes, modified at 2026-12-20 09:30:00.000000 UTC, before and 695 bytes, modified at 2026-12-20 09:31:30.000000 UTC, after; nothing of it is loaded",
		},
		"it is written again at the same size": {
			func(s *fakesource.Server) { s.Put("orders.csv", whole, later) },
			"the data file orders.csv changed while it was fetched: it was 295 bytes, modified at 2026-12-20 09:30:00.000000 UTC, before and 295 bytes, modified at 2026-12-20 09:31:30.000000 UTC, after",
		},
		"it grows and keeps its time": {
			func(s *fakesource.Server) { s.Put("orders.csv", orders(200), listedAt) },
			"before and 695 bytes, modified at 2026-12-20 09:30:00.000000 UTC, after",
		},
		"it is removed": {
			func(s *fakesource.Server) { s.Remove("orders.csv") },
			"the data file orders.csv changed while it was fetched: it is no longer there; nothing of it is loaded",
		},
	} {
		t.Run(name, func(t *testing.T) {
			server := fakesource.New()
			server.Put("orders.csv", whole, listedAt)
			server.Put("returns.csv", orders(3), listedAt)
			// Every byte of the file as it was listed arrives first.
			server.Fail("orders.csv", fakesource.Fault{After: len(whole), Do: func() { c.during(server) }})
			f := overFake(t, server, "*.csv")

			err := f.failed()
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("the failure is %q, want %q", err, c.want)
			}
			if got := server.Fetches("orders.csv"); got != 1 || len(f.retried) != 0 {
				t.Errorf("orders.csv was fetched %d times and %d attempts were tried again, want one fetch", got, len(f.retried))
			}
			f.nothingLeft()
		})
	}
}

// One file fetched for its hash while the file set is decided is held to
// the same: it is listed again, by its name.
func TestAFileFetchedForItsHashIsListedAgainAndItsCopyIsWhatTheExtractReads(t *testing.T) {
	server := fakesource.New()
	server.Put("in/orders.csv", orders(100), listedAt)
	server.Put("in/orders.csv.old", orders(5), listedAt)
	f := overFake(t, server, "in/orders.csv")

	server.Fail("in/orders.csv", fakesource.Fault{After: 295, Do: func() { server.Put("in/orders.csv", orders(100), listedAt.Add(time.Second)) }})
	if _, err := f.query.HashFile(context.Background(), "in/orders.csv"); err == nil || !strings.Contains(err.Error(), "the data file in/orders.csv changed while it was fetched") {
		t.Errorf("the hash of a file written again under its fetch gave %v", err)
	}
	if left := f.copies(); len(left) != 0 {
		t.Errorf("the copy of a file that changed was kept: %v", left)
	}

	// Run again: the listing is new, and the file stands still.
	f = overFake(t, server, "in/orders.csv")
	hashed, err := f.query.HashFile(context.Background(), "in/orders.csv")
	if err != nil {
		t.Fatal(err)
	}
	if want := sha256Of(orders(100)); hashed.SHA256 != want || !hashed.Modified.Equal(listedAt.Add(time.Second)) {
		t.Errorf("the file was hashed as %+v, want %s under the listing it was fetched by", hashed, want)
	}
	if rows, err := f.query.Extract(context.Background(), "stage"); err != nil || rows != 100 {
		t.Fatalf("the extract read %d rows, %v", rows, err)
	}
	if got := server.Fetches("in/orders.csv"); got != 2 {
		t.Errorf("in/orders.csv was fetched %d times over the two queries, want once each", got)
	}
}

func TestAConnectionLostBeforeTheSecondListingIsListedOnANewOne(t *testing.T) {
	server := fakesource.New()
	server.Put("orders.csv", orders(100), listedAt)
	server.Fail("orders.csv", fakesource.Fault{After: 295, Do: server.Drop})
	f := overFake(t, server, "orders.csv")

	if rows, err := f.query.Extract(context.Background(), "stage"); err != nil || rows != 100 {
		t.Fatalf("the extract read %d rows, %v, want 100", rows, err)
	}
	if got := server.Fetches("orders.csv"); got != 1 {
		t.Errorf("orders.csv was fetched %d times, want once: only the listing was lost", got)
	}
	if len(f.retried) != 1 || f.retried[0].File != "" {
		t.Errorf("the attempts tried again are %+v, want the listing's", f.retried)
	}
}

// No end of a stream is the end of a file: only a fetch with no error is a
// whole file, even when every listed byte arrived before the error.
func TestAFetchThatEndsInAnEndOfFileErrorIsNotAWholeFile(t *testing.T) {
	whole := orders(100)
	for name, after := range map[string]int{"part way": 120, "at the last byte": len(whole)} {
		t.Run(name, func(t *testing.T) {
			server := fakesource.New()
			server.Put("orders.csv", whole, listedAt)
			server.Fail("orders.csv", fakesource.Fault{After: after, Then: fakesource.EndOfFile})
			f := overFake(t, server, "orders.csv")

			err := f.failed()
			if !strings.Contains(err.Error(), "the data file orders.csv could not be fetched: unexpected EOF") {
				t.Errorf("the failure is %q", err)
			}
			if read := f.query.FilesRead(); len(read) != 0 {
				t.Errorf("the extract says it read %+v", read)
			}
			f.nothingLeft()
		})
	}
}

// Cancel is the context alone (ADR 0012): the libraries of some kinds take
// none for a fetch, so the connection is closed under it.
func TestACancelClosesTheConnectionUnderAFetchAndTheExtractStopsWithinFiveSeconds(t *testing.T) {
	server := fakesource.New()
	server.Put("orders.csv", orders(100), listedAt)
	server.Deaf()
	server.Fail("orders.csv", fakesource.Fault{After: 50, Then: fakesource.Stall})
	f := overFake(t, server, "orders.csv")

	stopped := errors.New("the operator stopped the run")
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	result := make(chan error, 1)
	go func() {
		_, err := f.query.Extract(ctx, "stage")
		result <- err
	}()
	// The fetch is under way, and silent.
	for deadline := time.Now().Add(10 * time.Second); server.Fetches("orders.csv") == 0; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the fetch never began")
		}
	}
	time.Sleep(50 * time.Millisecond)
	cancel(stopped)
	cancelled := time.Now()
	select {
	case err := <-result:
		if !errors.Is(err, stopped) {
			t.Errorf("the cancelled extract gave %v, want the cancel's cause", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the extract had not stopped 5 seconds after the cancel")
	}
	if took := time.Since(cancelled); took > 2*time.Second {
		t.Errorf("the extract stopped %s after the cancel", took)
	}
	if open := server.Open(); open != 0 {
		t.Errorf("%d connections are open after the cancel: the fetch's was not closed under it", open)
	}
	if len(f.retried) != 0 {
		t.Errorf("a cancelled fetch was tried again: %+v", f.retried)
	}
	f.nothingLeft()
}

func TestAFileSetLargerThanTheFreeSpaceFailsBeforeAnyByteIsFetchedGivingBothNumbers(t *testing.T) {
	server := fakesource.New()
	server.Put("orders.csv", orders(100), listedAt)   // 295 bytes
	server.Put("returns.csv", orders(1000), listedAt) // 3,896 bytes
	f := overFake(t, server, "*.csv")
	var asked string
	free := uint64(4190)
	extract.FreeSpace(t, func(dir string) (uint64, error) {
		asked = dir
		return free, nil
	})

	err := f.failed()
	want := "the disk has too little room for the fetched copies: the 2 data files to fetch take 4,191 bytes together, and " + f.spill() + " has 4,190 bytes free; nothing was fetched"
	if !strings.Contains(err.Error(), want) {
		t.Errorf("the failure is %q, want %q", err, want)
	}
	if filepath.Dir(asked) != filepath.Clean(f.spill()) {
		t.Errorf("the free space was read of %s, want of the folder under %s", asked, f.spill())
	}
	if got := server.Fetches("orders.csv") + server.Fetches("returns.csv"); got != 0 {
		t.Errorf("%d fetches were begun on a disk too full for the file set", got)
	}
	f.nothingLeft()

	// Room for exactly the file set is room enough.
	free = 4191
	f = overFake(t, server, "*.csv")
	if rows, err := f.query.Extract(context.Background(), "stage"); err != nil || rows != 1100 {
		t.Errorf("with 4,191 bytes free the extract read %d rows, %v", rows, err)
	}
}

func TestADiskWhoseFreeSpaceCannotBeReadIsFetchedTo(t *testing.T) {
	server := fakesource.New()
	server.Put("orders.csv", orders(100), listedAt)
	f := overFake(t, server, "orders.csv")
	extract.FreeSpace(t, func(string) (uint64, error) { return 0, errors.New("the file system does not say") })
	if rows, err := f.query.Extract(context.Background(), "stage"); err != nil || rows != 100 {
		t.Errorf("the extract read %d rows, %v", rows, err)
	}
}

// A scoot that was killed deleted nothing. Its folder holds no lock any
// more, and the next fetch removes it.
func TestAFetchRemovesTheFoldersOfFetchedCopiesThatNobodyHolds(t *testing.T) {
	server := fakesource.New()
	server.Put("orders.csv", orders(100), listedAt)
	f := overFake(t, server, "orders.csv")
	leftover := filepath.Join(f.spill(), "fetched-0000000")
	if err := os.MkdirAll(leftover, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(leftover, "000001-orders.csv"), orders(5), 0o600); err != nil {
		t.Fatal(err)
	}
	spilled := filepath.Join(f.spill(), "duckdb_temp_storage.tmp")
	if err := os.WriteFile(spilled, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	if rows, err := f.query.Extract(context.Background(), "stage"); err != nil || rows != 100 {
		t.Fatalf("the extract read %d rows, %v", rows, err)
	}
	if _, err := os.Stat(leftover); !os.IsNotExist(err) {
		t.Errorf("the folder nobody holds is still there after a fetch: %v", err)
	}
	if _, err := os.Stat(spilled); err != nil {
		t.Errorf("the fetch touched a file of DuckDB's: %v", err)
	}
	if left, _ := filepath.Glob(filepath.Join(f.spill(), "fetched-*")); len(left) != 0 {
		t.Errorf("the extract left the folders %v", left)
	}
}
