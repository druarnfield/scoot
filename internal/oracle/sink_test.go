package oracle_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	go_ora "github.com/sijms/go-ora/v3"
	"github.com/sijms/go-ora/v3/converters"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/oracle"
	"github.com/druarnfield/scoot/internal/tablefunc"
)

// The decoders' seam is bytes in, typed columns out (Go drivers spec #209,
// "Testing Decisions"): a test gives a decoder the bytes of a result, by
// hand or from a server through go-ora's raw sink, lands its batches in a
// DuckDB table through the shared table function, and reads the table.

// landed is the DuckDB table a result was decoded into.
type landed struct {
	t   *testing.T
	db  *duck.DB
	dec *oracle.Decoder
}

// table is the name of the table a result lands in.
const tableName = "decoded"

// pushed makes a reader, which tablefunc asks for a batch at a time, of
// rows that are pushed at a sink, as go-ora pushes a fetch: feed runs on a
// goroutine of its own and waits, at the row that fills a batch, for the
// next.
type pushed struct {
	dec  *oracle.Decoder
	feed func(sink go_ora.RawSink) error

	start sync.Once
	next  chan *tablefunc.Batch
	done  chan result
	stop  chan struct{}
	once  sync.Once
}

type result struct {
	more bool
	err  error
}

var errStopped = errors.New("the DuckDB statement stopped reading")

func (p *pushed) Read(b *tablefunc.Batch) (bool, error) {
	p.start.Do(func() {
		go func() {
			var batch *tablefunc.Batch
			select {
			case batch = <-p.next:
			case <-p.stop:
				return
			}
			p.dec.Into(batch)
			p.dec.AfterRow = func() error {
				if !batch.Full() {
					return nil
				}
				p.done <- result{more: true}
				select {
				case batch = <-p.next:
					p.dec.Into(batch)
					return nil
				case <-p.stop:
					return errStopped
				}
			}
			p.done <- result{err: p.feed(p.dec)}
		}()
	})
	p.next <- b
	r := <-p.done
	return r.more, r.err
}

func (p *pushed) Stop() { p.once.Do(func() { close(p.stop) }) }

// land decodes the rows feed pushes, of these columns, into a DuckDB table.
func land(t *testing.T, columns []go_ora.RawColumn, coders oracle.StringCoders, feed func(sink go_ora.RawSink) error) (*landed, error) {
	t.Helper()
	dec, err := oracle.NewDecoder(columns, coders)
	if err != nil {
		return nil, err
	}
	db, err := duck.Open(context.Background(), duck.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	p := &pushed{dec: dec, feed: feed, next: make(chan *tablefunc.Batch), done: make(chan result), stop: make(chan struct{})}
	defer p.Stop()
	if _, err := tablefunc.Run(context.Background(), db, tablefunc.Statement{Table: tableName}, dec.Columns(), p); err != nil {
		return nil, err
	}
	return &landed{t: t, db: db, dec: dec}, nil
}

// rows gives hand-made rows to a sink: a nil value is a NULL, and repeat
// stands for a value the server did not send again.
func rows(rows ...[]any) func(go_ora.RawSink) error {
	return func(sink go_ora.RawSink) error {
		for _, row := range rows {
			for col, v := range row {
				var err error
				switch v := v.(type) {
				case nil:
					err = sink.RawValue(col, nil)
				case []byte:
					err = sink.RawValue(col, v)
				case repeated:
					err = sink.RawRepeat(col)
				default:
					panic(fmt.Sprintf("a %T is no value of a hand-made row", v))
				}
				if err != nil {
					return err
				}
			}
			if err := sink.RawRowEnd(); err != nil {
				return err
			}
		}
		return nil
	}
}

type repeated struct{}

var repeat = repeated{}

// hexBytes is the bytes a string of hex digits names; spaces are ignored.
func hexBytes(s string) []byte {
	var b []byte
	if _, err := fmt.Sscanf(strings.ReplaceAll(s, " ", ""), "%x", &b); err != nil {
		panic(err)
	}
	return b
}

// text is the result of a DuckDB query over the landed table, each row its
// values as DuckDB prints them, joined by " | ", and a NULL written NULL.
// Order the query.
func (l *landed) text(query string, args ...any) []string {
	l.t.Helper()
	rs, err := l.db.QueryContext(context.Background(), "SELECT CAST(COLUMNS(*) AS VARCHAR) FROM ("+query+")", args...)
	if err != nil {
		l.t.Fatalf("%s\n%v", query, err)
	}
	defer rs.Close()
	names, _ := rs.Columns()
	var out []string
	for rs.Next() {
		cells := make([]sql.NullString, len(names))
		into := make([]any, len(names))
		for i := range cells {
			into[i] = &cells[i]
		}
		if err := rs.Scan(into...); err != nil {
			l.t.Fatalf("%s\n%v", query, err)
		}
		row := make([]string, len(cells))
		for i, c := range cells {
			row[i] = "NULL"
			if c.Valid {
				row[i] = c.String
			}
		}
		out = append(out, strings.Join(row, " | "))
	}
	if err := rs.Err(); err != nil {
		l.t.Fatalf("%s\n%v", query, err)
	}
	return out
}

// types is the landed table's columns, each "name TYPE".
func (l *landed) types() []string {
	l.t.Helper()
	return l.text("SELECT column_name || ' ' || data_type FROM information_schema.columns WHERE table_name = '" + tableName + "' ORDER BY ordinal_position")
}

func same(t *testing.T, what string, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("%s: %d rows, want %d\n got: %q\nwant: %q", what, len(got), len(want), got, want)
		return
	}
	for i := range got {
		if got[i] != want[i] {
			t.Errorf("%s, row %d:\n got: %s\nwant: %s", what, i+1, got[i], want[i])
		}
	}
}

// noCoders is the string coders of a result with no column in a character
// set of the database's.
type noCoders struct{}

func (noCoders) GetStringCoder(id, form int) (converters.IStringConverter, error) {
	return nil, fmt.Errorf("no coder for character set %d", id)
}

// The type codes go-ora gives a result's columns, as its types package
// names them.
const (
	tVarchar, tNumber, tLong, tDate, tRaw, tLongRaw, tLongVarChar, tChar = 1, 2, 8, 12, 23, 24, 94, 96
	tBinaryFloat, tBinaryDouble, tTimestamp, tTimestampTZ, tTimestampLTZ = 100, 101, 180, 181, 231
	tBoolean                                                             = 252
)
