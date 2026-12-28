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
		says              string
	}{
		"cut twice":                     {"426 Failure writing network stream.", 2, 3, ""},
		"cut every time":                {"426 Failure writing network stream.", 9, 3, `after 3 attempts: the data file orders.csv could not be fetched: the server says "426 Failure writing network stream."`},
		"the server cannot read a disk": {"451 Failure reading local file.", 9, 1, `the data file orders.csv could not be fetched: the server says "451 Failure reading local file."`},
		// What is in the buffers between the two counts as sent for the server,
		// so it can say this of a transfer that was cut after it. Only the count
		// of the bytes tells, and it cannot tell a cut from a file that shrank.
		"cut, and the server says whole": {"226 Transfer complete.", 9, 1, "the data file orders.csv changed while it was fetched or its transfer was cut short: its listing gave it 8,896 bytes and 9 bytes arrived; nothing of it is loaded"},
	} {
		t.Run(name, func(t *testing.T) {
			var transfers, connections atomic.Int32
			fake := &ftptest.Fake{Cut: func(string) (int, string, bool) { return 9, c.reply, transfers.Add(1) <= c.cuts }}
			cfg := fake.Serve(t, ftptest.File{Name: "orders.csv", Content: orders(2000), Modified: listedAt}).Config(".")
			db := duckDB(t)
			conn, err := extract.OverDriver(context.Background(), db, func(ctx context.Context) (filesource.Driver, error) {
				connections.Add(1)
				return ftpsource.Connect(ctx, cfg)
			})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(conn.Close)
			var retried atomic.Int32
			query, err := conn.Open(context.Background(), extract.Query{Files: &extract.Files{
				Pattern: "orders.csv", Format: "csv", Columns: []extract.FileColumn{{Name: "id", Type: "int", Nullable: true}},
			}}, extract.Options{Progress: extract.Progress{Retried: func(extract.Retry) { retried.Add(1) }}})
			if err != nil {
				t.Fatal(err)
			}
			rows, err := query.Extract(context.Background(), "stage")
			if c.says == "" && (err != nil || rows != 2000) {
				t.Errorf("got %d rows and %v, want 2,000", rows, err)
			}
			if c.says != "" && (err == nil || !strings.Contains(err.Error(), c.says)) {
				t.Errorf("got %v, want an error that says %s", err, c.says)
			}
			if got := connections.Load(); got != c.connections || retried.Load() != c.connections-1 {
				t.Errorf("%d connections were made and %d attempts tried again, want %d and %d", got, retried.Load(), c.connections, c.connections-1)
			}
		})
	}
}
