package extract_test

// A transfer an FTP server says was cut, through the attempts at a data file
// (ADR 0020): the server's session is still good, and the file is fetched
// again all the same, on a new connection and from its first byte.

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/druarnfield/scoot/internal/extract"
	"github.com/druarnfield/scoot/internal/filesource"
	"github.com/druarnfield/scoot/internal/ftpsource"
	"github.com/druarnfield/scoot/internal/ftpsource/ftptest"
)

func TestATransferTheFTPServerSaysWasCutIsTriedAgainOnANewConnection(t *testing.T) {
	for name, c := range map[string]struct {
		reply string
		// cuts is how many transfers are cut before one is whole.
		cuts, connections int32
		// noSize is a server that has no SIZE.
		noSize bool
		says   string
	}{
		"cut twice":                     {"426 Failure writing network stream.", 2, 3, false, ""},
		"cut every time":                {"426 Failure writing network stream.", 9, 3, false, `after 3 attempts: the data file orders.csv could not be fetched: the server says "426 Failure writing network stream."`},
		"the server cannot read a disk": {"451 Failure reading local file.", 9, 1, false, `the data file orders.csv could not be fetched: the server says "451 Failure reading local file."`},
		// What is in the buffers between the two counts as sent for the server,
		// so it can say this of a transfer that was cut after it. The size it
		// gave before the fetch tells (#456).
		"cut twice, and the server says whole":      {"226 Transfer complete.", 2, 3, false, ""},
		"cut every time, and the server says whole": {"226 Transfer complete.", 9, 3, false, "after 3 attempts: the data file orders.csv could not be fetched: 9 of the 8896 bytes that the server gave as its size arrived, though the server called the transfer whole: it was cut short on the way, or the file shrank meanwhile"},
		// Without a size only the count against the listing tells, and it
		// cannot tell a cut from a file that shrank.
		"cut, and a server without SIZE says whole": {"226 Transfer complete.", 9, 1, true, "the data file orders.csv changed while it was fetched or its transfer was cut short: its listing gave it 8,896 bytes and 9 bytes arrived; nothing of it is loaded"},
	} {
		t.Run(name, func(t *testing.T) {
			var transfers atomic.Int32
			fake := &ftptest.Fake{
				Cut:    func(string) (int, string, bool) { return 9, c.reply, transfers.Add(1) <= c.cuts },
				Answer: func(command, _ string) (string, bool) { return "502 Not here.", c.noSize && command == "SIZE" },
			}
			rows, connections, retried, err := extractOverFTP(t, fake)
			if c.says == "" && (err != nil || rows != 2000) {
				t.Errorf("got %d rows and %v, want 2,000", rows, err)
			}
			if c.says != "" && (err == nil || !strings.Contains(err.Error(), c.says)) {
				t.Errorf("got %v, want an error that says %s", err, c.says)
			}
			if connections != c.connections || retried != c.connections-1 {
				t.Errorf("%d connections were made and %d attempts tried again, want %d and %d", connections, retried, c.connections, c.connections-1)
			}
		})
	}
}

// A file that shrank is a file that changed, whenever it did: before the
// server gave its size, when that is what arrives and nothing is fetched
// again, or after, when the next attempt finds it so.
func TestAFileThatShrankOnAnFTPServerFailsAsChanged(t *testing.T) {
	small := ftptest.File{Name: "orders.csv", Content: orders(100), Modified: listedAt}
	const changed = "the data file orders.csv changed while it was fetched or its transfer was cut short: its listing gave it 8,896 bytes and 295 bytes arrived; nothing of it is loaded"
	for name, c := range map[string]struct {
		arrange     func(*ftptest.Fake)
		connections int32
		says        string
	}{
		"before its size was given": {func(f *ftptest.Fake) {
			f.Answer = func(command, _ string) (string, bool) {
				if command == "SIZE" {
					f.Put(small)
				}
				return "", false
			}
		}, 1, changed},
		"after its size was given": {func(f *ftptest.Fake) {
			f.Cut = func(string) (int, string, bool) {
				f.Put(small)
				return len(small.Content), "226 Transfer complete.", true
			}
		}, 2, "after 2 attempts: " + changed},
	} {
		t.Run(name, func(t *testing.T) {
			fake := &ftptest.Fake{}
			c.arrange(fake)
			_, connections, retried, err := extractOverFTP(t, fake)
			if err == nil || !strings.HasPrefix(err.Error(), c.says) {
				t.Errorf("got %v, want an error that starts %s", err, c.says)
			}
			if connections != c.connections || retried != c.connections-1 {
				t.Errorf("%d connections were made and %d attempts tried again, want %d and %d", connections, retried, c.connections, c.connections-1)
			}
		})
	}
}

// extractOverFTP extracts orders.csv, a file of 2,000 rows, from the server,
// and gives its rows, the connections that were made and the attempts that
// were tried again.
func extractOverFTP(t *testing.T, fake *ftptest.Fake) (rows int64, connections, retried int32, err error) {
	t.Helper()
	var dialled, again atomic.Int32
	cfg := fake.Serve(t, ftptest.File{Name: "orders.csv", Content: orders(2000), Modified: listedAt}).Config(".")
	db := duckDB(t)
	conn, err := extract.OverDriver(context.Background(), db, func(ctx context.Context) (filesource.Driver, error) {
		dialled.Add(1)
		return ftpsource.Connect(ctx, cfg)
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(conn.Close)
	query, err := conn.Open(context.Background(), extract.Query{Files: &extract.Files{
		Pattern: "orders.csv", Format: "csv", Columns: []extract.FileColumn{{Name: "id", Type: "int", Nullable: true}},
	}}, extract.Options{Progress: extract.Progress{Retried: func(extract.Retry) { again.Add(1) }}})
	if err != nil {
		t.Fatal(err)
	}
	rows, err = query.Extract(context.Background(), "stage")
	return rows, dialled.Load(), again.Load(), err
}
