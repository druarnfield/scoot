package duck_test

// A query's text read a chunk at a time, in place (#430): how a CSV file's
// fields cross from DuckDB to Go.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/duck"
)

func TestAQuerysTextIsReadAChunkAtATimeInItsOrder(t *testing.T) {
	db := open(t)
	const rows = 10_000
	query := fmt.Sprintf("SELECT CAST(i AS VARCHAR), CASE WHEN i %% 3 = 0 THEN NULL ELSE repeat('é', CAST(i %% 40 AS INTEGER)) END FROM range(%d) t(i)", rows)
	var chunks []*duck.TextChunk
	seen := 0
	err := db.ReadText(context.Background(), query, func(text *duck.TextRows) error {
		// Every chunk is held until the last is read: a chunk is its
		// holder's, whatever is read after it.
		for {
			chunk, err := text.Next()
			if err != nil {
				return err
			}
			if chunk == nil {
				break
			}
			chunks = append(chunks, chunk)
		}
		for _, chunk := range chunks {
			number, padding := chunk.Column(0), chunk.Column(1)
			for row := range chunk.Rows() {
				n, there := number.At(row)
				if !there || string(n) != fmt.Sprint(seen) {
					t.Fatalf("row %d holds %q, %v", seen, n, there)
				}
				pad, there := padding.At(row)
				if there != (seen%3 != 0) || string(pad) != map[bool]string{true: strings.Repeat("é", seen%40)}[there] {
					t.Fatalf("row %d holds the padding %q, %v", seen, pad, there)
				}
				seen++
			}
			chunk.Close()
		}
		return nil
	})
	if err != nil || seen != rows {
		t.Fatalf("read %d rows, %v; want %d", seen, err, rows)
	}
	if len(chunks) < 2 {
		t.Errorf("%d rows came in %d chunks, want several", rows, len(chunks))
	}
}

func TestAQueryDuckDBFailsPartWayGivesItsError(t *testing.T) {
	db := open(t)
	err := db.ReadText(context.Background(), "SELECT CAST(CAST('x' || i AS INTEGER) AS VARCHAR) FROM range(5) t(i)", func(text *duck.TextRows) error {
		for {
			chunk, err := text.Next()
			if chunk == nil {
				return err
			}
			chunk.Close()
		}
	})
	if err == nil || !strings.Contains(err.Error(), "Could not convert") {
		t.Errorf("got %v, want DuckDB's error", err)
	}
	if err := db.ReadText(context.Background(), "SELECT no_such_column", func(*duck.TextRows) error { return nil }); err == nil {
		t.Error("a query DuckDB refuses gave no error")
	}
}

func TestAColumnThatIsNotTextIsRefused(t *testing.T) {
	db := open(t)
	err := db.ReadText(context.Background(), "SELECT 'a', 1", func(*duck.TextRows) error {
		t.Error("the query was read")
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "column 2") {
		t.Errorf("got %v, want an error that names column 2", err)
	}
}

func TestAReadOfTextStopsWhenItsContextEnds(t *testing.T) {
	db := open(t)
	ctx, cancel := context.WithCancelCause(context.Background())
	why := errors.New("the run was cancelled")
	read := 0
	err := db.ReadText(ctx, "SELECT CAST(i AS VARCHAR) FROM range(100000000000) t(i)", func(text *duck.TextRows) error {
		for {
			chunk, err := text.Next()
			if chunk == nil {
				return err
			}
			chunk.Close()
			if read++; read == 3 {
				cancel(why)
			}
		}
	})
	if !errors.Is(err, why) {
		t.Errorf("got %v, want the cancel's cause", err)
	}
}

func open(t *testing.T) *duck.DB {
	t.Helper()
	db, err := duck.Open(context.Background(), duck.Options{TempDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}
