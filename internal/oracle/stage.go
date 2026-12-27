package oracle

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	go_ora "github.com/sijms/go-ora/v3"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/numtext"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/sqltext"
	"github.com/druarnfield/scoot/internal/tablefunc"
)

// Stage reads a table's rows into a new DuckDB table through the generated
// SELECT, as one stream and one statement, from the start when one is given,
// and returns how many it read.
// Each column is staged in the form its target type takes, but for a
// timestamp of seven to nine digits, staged as the text Oracle printed.
// Beside each column of dates is its companion (source.OracleCompanion).
// The rows so far are counted into the context's counter (duck.CountRows).
func (d *Database) Stage(ctx context.Context, duckTable string, object source.OracleObject, columns []source.Column, start *source.Start) (int64, error) {
	reads := make([]read, len(columns))
	for i, flag := range source.OracleEmptyFlags(columns) {
		c := columns[i]
		digits, local, timestamp := source.OracleTimestamp(c.Type)
		reads[i] = read{
			name: c.Name, flag: flag,
			// Arrives as exact text.
			double: c.Type == "FLOAT",
			rowid:  c.Type == "ROWID" || c.Type == "UROWID",
			// Read as the UTC wall clock; put at +00:00.
			utc: timestamp && local && digits <= 6,
		}
	}
	return d.stage(ctx, duckTable, source.OracleSelect(object, columns, start), reads, nil)
}

// read is one column of an extract, and what in the statement's result it
// is read from.
type read struct {
	// name is the extract column's name, and the result column's.
	name string
	// flag is the hidden result column straight after it that tells an
	// empty LOB from a NULL one; empty when there is none.
	flag string
	// double says the column's exact text is staged as a DOUBLE.
	double bool
	// utc says the column is the UTC wall clock of a TIMESTAMP WITH LOCAL
	// TIME ZONE, read through SYS_EXTRACT_UTC.
	utc bool
	// rowid says the column is a row id, read through ROWIDTOCHAR.
	rowid bool
}

// cancelWait is how long a cancelled read, of rows or of metadata, waits for
// the driver to hear of it from the server before it returns without it. The
// connection is closed either way.
const cancelWait = 2 * time.Second

// stage sends the statement and lands its rows: go-ora hands each value's
// bytes to scoot's decoders, which fill the batches of the shared table
// function, and one DuckDB statement makes the table of them through the
// stage expressions. described is the statement's result, when it is
// already known.
func (d *Database) stage(ctx context.Context, duckTable, statement string, reads []read, described []resultColumn) (int64, error) {
	if described == nil {
		var err error
		if described, err = d.describe(ctx, statement); err != nil {
			return 0, err
		}
	}
	raw := make([]go_ora.RawColumn, len(described))
	for i, c := range described {
		raw[i] = c.RawColumn
	}
	d.mu.Lock()
	conn := d.conn
	d.mu.Unlock()
	if conn == nil {
		return 0, &Error{Text: errClosed.Error(), Cause: errClosed}
	}
	dec, err := NewDecoder(raw, conn)
	if err != nil {
		return 0, &Error{Text: err.Error(), Cause: err}
	}
	selected, err := stageSelect(reads, described, dec)
	if err != nil {
		return 0, &Error{Text: err.Error(), Cause: err}
	}
	duck.Trace(ctx, statement)
	r := newReader(ctx, d, statement, dec)
	defer r.cancel()
	n, err := tablefunc.Run(ctx, d.db, tablefunc.Statement{Table: duckTable, Select: selected}, dec.Columns(), r)
	r.Stop()
	if !r.started.Load() {
		// DuckDB never asked for a row.
		close(r.finished)
	}
	select {
	case <-r.finished:
	case <-time.After(cancelWait):
		// The driver has not come back from the server. Nothing waits for
		// it: its socket is closed, which ends the wait, and the connection
		// is closed after a read that failed.
		d.socket.cut()
		if err == nil {
			err = errors.New("the Oracle driver did not finish the read")
		}
	}
	if err != nil {
		return 0, d.stageFailed(ctx, err, r)
	}
	return n, nil
}

// stageFailed words why a read failed.
func (d *Database) stageFailed(ctx context.Context, err error, r *reader) error {
	if ctx.Err() == nil {
		if column, found := unfit(err); found {
			return &Error{Text: fmt.Sprintf("column %s holds a NUMBER that does not fit %s, which is where a NUMBER with no precision lands: it has 29 or more digits before the decimal point; cast it in a query, or declare the column's type under the pipeline's columns", column, definition.UnconstrainedNumber)}
		}
		var decode *DecodeError
		if !errors.As(err, &decode) && lost(err) {
			e := d.failed(ctx, err, reading).(*Error)
			e.Text += ", after " + numtext.Count(r.rows.Load(), "row") + " had arrived"
			return e
		}
	}
	return d.failed(ctx, err, reading)
}

// unfitMark opens the message of the DuckDB error a NUMBER that does not
// fit decimal(38,10) is failed with; the column's name follows it in hex,
// so that no name can be mistaken for the end of it.
const unfitMark = "scoot-unfit-number:"

// unfit reads the column out of that error.
func unfit(err error) (column string, found bool) {
	_, rest, found := strings.Cut(err.Error(), unfitMark)
	if !found {
		return "", false
	}
	end := strings.IndexFunc(rest, func(r rune) bool { return !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f') })
	if end >= 0 {
		rest = rest[:end]
	}
	name, err := hex.DecodeString(rest)
	return string(name), err == nil
}

// stageSelect is the select list of the DuckDB statement over the decoder's
// columns: each extract column in the DuckDB type it has always been staged
// in, so the extract table is column for column what it was, and after each
// column of dates its companion.
func stageSelect(reads []read, described []resultColumn, dec *Decoder) (string, error) {
	names := make([]string, len(reads))
	for i, r := range reads {
		names[i] = r.name
	}
	columns := dec.Columns()
	var items []string
	at := 0
	for _, r := range reads {
		if at >= len(described) || described[at].Name != r.name {
			return "", fmt.Errorf("the result of the statement sent is not the columns asked for: column %d is not %s", at+1, r.name)
		}
		c := described[at]
		value := columns[dec.Value(at)]
		q := sqltext.DuckName(value.Name)
		expr := q
		var mapped string
		if as, err := definition.FromOracleResult([]definition.OracleResultColumn{c.reported()}); err == nil {
			mapped = as[0].Type
		}
		var flag string
		if r.flag != "" {
			at++
			if at >= len(described) || described[at].Name != r.flag {
				return "", fmt.Errorf("the result of the statement sent is not the columns asked for: column %d is not the hidden column of %s", at+1, r.name)
			}
			// 0 for a LOB that is not NULL, however the number arrives.
			flag = "CAST(" + sqltext.DuckName(columns[dec.Value(at)].Name) + " AS VARCHAR) = '0'"
		}
		switch value.Kind {
		case tablefunc.Text:
			switch {
			case mapped == strings.ToUpper(definition.UnconstrainedNumber):
				// The cast the read has always made, which a value of 29 or more
				// integer digits fails; the error names the column and not
				// the value.
				cast := "TRY_CAST(" + q + " AS " + mapped + ")"
				expr = fmt.Sprintf("CASE WHEN %s IS NULL OR %s IS NOT NULL THEN %s ELSE error(%s) END",
					q, cast, cast, sqltext.String(unfitMark+hex.EncodeToString([]byte(r.name))))
			case strings.HasPrefix(mapped, "DECIMAL("):
				expr = "CAST(" + q + " AS " + mapped + ")"
			case r.double:
				expr = "CAST(" + q + " AS DOUBLE)"
			case r.rowid:
				expr = extendedRowID(q)
			case flag != "":
				expr = "CASE WHEN " + q + " IS NULL AND " + flag + " THEN '' ELSE " + q + " END"
			}
		case tablefunc.Bytes:
			if flag != "" {
				expr = "CASE WHEN " + q + " IS NULL AND " + flag + " THEN ''::BLOB ELSE " + q + " END"
			}
		case tablefunc.Double:
			if c.DataType == typeBinaryFloat {
				expr = "CAST(" + q + " AS FLOAT)"
			}
		case tablefunc.Timestamp:
			if r.utc || c.DataType == typeTimestampLTZ {
				expr = "timezone('UTC', " + q + ")"
			}
		}
		items = append(items, expr+" AS "+sqltext.DuckName(r.name))
		if position, has := dec.Companion(at - boolInt(r.flag != "")); has {
			companion := sqltext.DuckName(columns[position].Name)
			if r.utc {
				// The decoder saw a plain TIMESTAMP: the check shows the
				// zone the column is put at.
				companion += " || ' +00:00'"
			}
			items = append(items, companion+" AS "+sqltext.DuckName(source.OracleCompanion(names, r.name)))
		}
		at++
	}
	if at != len(described) {
		return "", fmt.Errorf("the result of the statement sent has %d columns, and %d were asked for", len(described), at)
	}
	return strings.Join(items, ", "), nil
}

// rowIDDigits are the digits Oracle writes an extended row id in, 0 to 63.
const rowIDDigits = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"

// extendedRowID is a row id in the 18 characters of the extended form,
// which is the form every row id has always landed in. Oracle prints one
// that names no data object, as a row id written by hand does, in the
// restricted form, block.row.file in hexadecimal (00000000.0001.0000): the
// same three numbers, written out in the extended form's digits after an
// object of zero. Any other row id is already as Oracle prints it.
func extendedRowID(q string) string {
	digits := func(hexFrom, hexLength, count int) string {
		n := fmt.Sprintf("CAST('0x' || substr(%s, %d, %d) AS BIGINT)", q, hexFrom, hexLength)
		parts := make([]string, count)
		for i := range parts {
			parts[i] = fmt.Sprintf("substr('%s', ((%s >> %d) & 63) + 1, 1)", rowIDDigits, n, 6*(count-1-i))
		}
		return strings.Join(parts, " || ")
	}
	return fmt.Sprintf(`CASE WHEN regexp_full_match(%s, '[0-9A-F]{8}\.[0-9A-F]{4}\.[0-9A-F]{4}') THEN 'AAAAAA' || %s || %s || %s ELSE %s END`,
		q, digits(15, 4, 3), digits(1, 8, 6), digits(10, 4, 3), q)
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// reader is the read as the shared table function asks for it, a batch at a
// time, of rows go-ora pushes at a sink a fetch at a time: the statement
// runs on a goroutine of its own, which waits, at the row that fills a
// batch, for the next.
type reader struct {
	ctx       context.Context
	cancel    context.CancelFunc
	d         *Database
	statement string
	dec       *Decoder

	start   sync.Once
	started atomic.Bool
	next    chan *tablefunc.Batch
	// done has room for the last result, which may find nobody reading.
	done     chan result
	stopped  chan struct{}
	stopOnce sync.Once
	// finished is closed when the statement's goroutine has returned.
	finished chan struct{}
	// cancelled is set when the context is done: the sink looks at it at
	// every 64th row.
	cancelled atomic.Bool
	rows      atomic.Int64
}

type result struct {
	more bool
	err  error
}

var errStopped = errors.New("the DuckDB statement stopped reading")

func newReader(ctx context.Context, d *Database, statement string, dec *Decoder) *reader {
	r := &reader{
		d: d, statement: statement, dec: dec,
		next: make(chan *tablefunc.Batch), done: make(chan result, 1),
		stopped: make(chan struct{}), finished: make(chan struct{}),
	}
	r.ctx, r.cancel = context.WithCancel(ctx)
	context.AfterFunc(r.ctx, func() { r.cancelled.Store(true) })
	return r
}

// Read fills one batch.
func (r *reader) Read(b *tablefunc.Batch) (bool, error) {
	r.start.Do(func() {
		r.started.Store(true)
		go r.feed()
	})
	select {
	case r.next <- b:
	case <-r.stopped:
		return false, errStopped
	}
	select {
	case got := <-r.done:
		return got.more, got.err
	case <-r.stopped:
		// The driver may never come back from the server.
		return false, errStopped
	}
}

// Stop ends the read: the context it runs under is cancelled, which
// interrupts the statement on the server.
func (r *reader) Stop() {
	r.stopOnce.Do(func() {
		close(r.stopped)
		r.cancel()
	})
}

// feed runs the statement with the decoder as the connection's sink. It
// holds the connection until the statement has ended.
func (r *reader) feed() {
	defer close(r.finished)
	r.d.mu.Lock()
	defer r.d.mu.Unlock()
	var batch *tablefunc.Batch
	select {
	case batch = <-r.next:
	case <-r.stopped:
		return
	}
	r.dec.Into(batch)
	rows := int64(0)
	r.dec.AfterRow = func() error {
		rows++
		// A cancel is looked for at every 64th row, not at each as the
		// spec says, for the read floor: 64 rows pass in a fraction of a
		// millisecond (ADR 0015, cancel on Oracle).
		if rows&63 == 0 && r.cancelled.Load() {
			r.rows.Store(rows)
			return context.Cause(r.ctx)
		}
		if !batch.Full() {
			return nil
		}
		r.rows.Store(rows)
		select {
		case r.done <- result{more: true}:
		case <-r.stopped:
			return errStopped
		}
		select {
		case batch = <-r.next:
			r.dec.Into(batch)
			return nil
		case <-r.stopped:
			return errStopped
		}
	}
	err := r.run()
	r.rows.Store(rows)
	select {
	case r.done <- result{err: err}:
	default:
		// A Read that was stopped left a result unread: nobody reads now.
	}
}

// run sends the statement and fetches every row of it into the sink. A done
// context ends the execute and the fetch alike.
func (r *reader) run() error {
	conn := r.d.conn
	if conn == nil {
		return errClosed
	}
	conn.SetRawSink(r.dec)
	defer conn.SetRawSink(nil)
	rows, err := conn.QueryContext(r.ctx, r.statement, nil)
	if err != nil {
		return err
	}
	defer rows.Close()
	return conn.DrainRawContext(r.ctx, rows.(*go_ora.DataSet))
}
