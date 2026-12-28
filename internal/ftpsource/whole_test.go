package ftpsource_test

// A transfer that is cut on the way, of which the server says it was whole
// (flake6). vsftpd says 226 once the last byte has left it, and what is then
// in the buffers between it and scoot can still be lost: over plain FTP the
// data connection ends as a whole one does, and under TLS it does too when
// the cut comes between two records. The driver then has no error to give.
// A run counts the bytes against the listing (internal/extract), and that is
// held here through a run's own fetch, under each value of encrypt.

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/extract"
	"github.com/druarnfield/scoot/internal/ftpsource/ftptest"
	"github.com/druarnfield/scoot/internal/project"
)

func value[T string | int](v T) project.Value[T] {
	return project.Value[T]{Literal: v, Pos: project.Pos{Line: 1}}
}

func TestADataFileCutOnTheWayIsNeverReadShortWhateverTheServerSaysOfIt(t *testing.T) {
	// Small enough that the server has sent all of it before the relay cuts.
	const rows = 28000
	var content strings.Builder
	content.WriteString("id\n")
	for i := 1; i <= rows; i++ {
		fmt.Fprintf(&content, "%d\n", i)
	}
	eachEncrypt(t, func(t *testing.T, server ftptest.Server) {
		cfg := server.Config(ftptest.Root(t, ftptest.File{Name: "orders.csv", Content: []byte(content.String())}))
		r := newRelay(t, server)
		db, err := duck.Open(context.Background(), duck.Options{TempDir: t.TempDir()})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		declared := &project.FTPSource{
			Host: value(cfg.Host), Port: value(cfg.Port), User: value(cfg.User), Password: value(cfg.Password),
			Root: value(cfg.Root), Encrypt: value(cfg.Encrypt),
		}
		if cfg.Certificate != "" {
			declared.Certificate = value(cfg.Certificate)
		}
		src := &project.Source{Name: "drop", Type: project.SourceFTP, FTP: declared}
		conn, err := extract.Connect(context.Background(), db, src, func(string) (string, bool) { return "", false }, extract.ConnectOptions{Retry: true})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(conn.Close)
		var retried atomic.Int32
		query, err := conn.Open(context.Background(), extract.Query{Files: &extract.Files{
			Pattern: "orders.csv", Format: project.FormatCSV, Columns: []extract.FileColumn{{Name: "id", Type: "int", Nullable: true}},
		}}, extract.Options{Progress: extract.Progress{Retried: func(extract.Retry) { retried.Add(1) }}})
		if err != nil {
			t.Fatal(err)
		}
		// Only the data connection of the file brings so much. The relay cuts
		// one connection, so an attempt after it brings the whole file.
		r.CutAfter(100 << 10)
		got, err := query.Extract(context.Background(), "stage")
		if _, cuts := r.Counts(); cuts != 1 {
			t.Fatalf("the relay cut %d connections, want one", cuts)
		}
		const changed = "the data file orders.csv changed while it was fetched or its transfer was cut short: its listing gave it 156,897 bytes and "
		switch {
		case err == nil && got == rows && retried.Load() == 1:
			t.Log("the cut was told of, and a second attempt brought the whole file")
		case err != nil && got == 0 && retried.Load() == 0 && strings.Contains(err.Error(), changed) && strings.Contains(err.Error(), "nothing of it is loaded"):
			t.Logf("the server called the cut transfer whole, and the count of the bytes found it: %v", err)
		default:
			t.Errorf("got %d rows, %v and %d attempts tried again; want all %d rows after one more attempt, or a failure by the count of the bytes and no row",
				got, err, retried.Load(), rows)
		}
	})
}
