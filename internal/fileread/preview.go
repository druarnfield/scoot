package fileread

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/druarnfield/scoot/internal/conversion"
	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/sqltext"
)

// The preview of a CSV data file (file sources spec #394, section 22): what
// it holds beside what a run would make of it. The file is read by the read
// a run makes of it, Read.Into, but with every value kept as the file writes
// it, so what is malformed is found by the same reader and worded by it.
// Each value is then converted by the conversion a run uses, one at a time,
// which also says what a value lost and which did not fit.

// Preview is what one CSV data file holds, and what a run would make of it.
type Preview struct {
	// Columns are where each of the read's columns was found, in its order.
	Columns []PreviewColumn
	// NotLoaded are the file's columns no column of the read takes. Columns
	// with no name at a header's end are left out, as a run passes them over.
	NotLoaded []HeaderColumn
	// Complete says the file was read to its end. Records is then how many
	// records it holds, and First the first of them.
	Complete bool
	Records  int64
	First    []PreviewRecord
	// Failure is what a run that reads the file fails with, in its words: a
	// column the file lacks, a malformed record, or values that do not fit.
	// It is nil when a run would read it.
	Failure error
}

// PreviewColumn is where one column of the read was found.
type PreviewColumn struct {
	// Found are the file's columns that fit it: one, or none, or the several
	// that make it fail.
	Found []HeaderColumn
	// Loads says a run loads the column from what was found, or fills it with
	// NULL because it is optional and the file lacks it.
	Loads bool
}

// HeaderColumn is one column of a data file: its place, from 1, and its
// header as the file writes it, empty in a file with no header.
type HeaderColumn struct {
	Place  int
	Header string
}

// PreviewRecord is one record: its number, from 1, and a value for each
// column of the read.
type PreviewRecord struct {
	Number int64
	Values []PreviewValue
}

// PreviewValue is one value of a record and what became of it.
type PreviewValue struct {
	// InFile is the value as the file writes it; nil when there is none.
	InFile *string
	// Became is the converted value as text; nil for NULL, and for a value
	// that does not fit.
	Became *string
	// Rounded says the converted value has fewer digits than the file writes,
	// and TimeDropped that a date's time, other than midnight, was dropped.
	Rounded, TimeDropped bool
	// Misfit says why the value does not fit, in the words of the run's
	// report; empty when it fits.
	Misfit string
}

// Preview reads the read's one CSV data file and shows its first records,
// at most so many of them, or all when most is negative. Every record is
// read and converted, whatever is shown. The error is of a preview that could
// not be made; a file a run would fail on is no error, but Preview.Failure.
func (r Read) Preview(ctx context.Context, db *duck.DB, most int) (Preview, error) {
	if r.Format != CSV || len(r.Files) != 1 {
		return Preview{}, fmt.Errorf("a preview of records is of one %s file", CSV)
	}
	var header []string
	written := r
	written.FirstRecord = func(texts []string) { header = texts }
	written.Columns = make([]Column, len(r.Columns))
	for i, c := range r.Columns {
		written.Columns[i] = Column{Name: c.Name, AsWritten: true, Nullable: true, Header: c.Header, Position: c.Position, Optional: c.Optional}
	}
	number := r.unusedName("record_number")
	written.RowColumns = []RowColumn{{Name: number, From: RowNumber}}
	written.FileFinished = nil

	const table = "scoot_preview"
	_, err := written.Into(ctx, db, table)
	if ctx.Err() != nil {
		return Preview{}, context.Cause(ctx)
	}
	out := r.found(header, err != nil)
	if err != nil {
		out.Failure = err
		return out, nil
	}
	defer func() {
		// Best effort: the table goes with the DuckDB if this fails.
		_, _ = db.ExecContext(context.WithoutCancel(ctx), "DROP TABLE IF EXISTS "+table)
	}()
	out.Complete = true
	if err := r.previewRecords(ctx, db, table, number, most, &out); err != nil {
		if ctx.Err() != nil {
			err = context.Cause(ctx)
		}
		return Preview{}, err
	}
	return out, nil
}

// unusedName is a name no column of the read has.
func (r Read) unusedName(name string) string {
	for _, c := range r.Columns {
		if strings.EqualFold(c.Name, name) {
			return r.unusedName(name + "_")
		}
	}
	return name
}

// found sets each column of the read against the file's first record, each
// alone, so that one that fails hides no other. failed says the read failed:
// a file with no record at all then lacks every column.
func (r Read) found(first []string, failed bool) Preview {
	fields := make([]field, len(first))
	for i, text := range first {
		fields[i] = field{text: text}
	}
	at := func(place int) HeaderColumn {
		if r.CSV.NoHeader {
			return HeaderColumn{Place: place + 1}
		}
		return HeaderColumn{Place: place + 1, Header: first[place]}
	}
	var out Preview
	taken := map[int]bool{}
	for _, c := range r.Columns {
		column := PreviewColumn{Loads: !failed || c.Optional}
		if len(first) > 0 {
			column = c.foundIn(fields, r.CSV.NoHeader, at)
		}
		for _, h := range column.Found {
			taken[h.Place] = true
		}
		out.Columns = append(out.Columns, column)
	}
	named := len(first)
	for !r.CSV.NoHeader && named > 0 && first[named-1] == "" {
		named--
	}
	for place := range named {
		if !taken[place+1] {
			out.NotLoaded = append(out.NotLoaded, at(place))
		}
	}
	return out
}

// foundIn is where one column is in a file by its first record.
func (c Column) foundIn(first []field, noHeader bool, at func(place int) HeaderColumn) PreviewColumn {
	find := match
	if noHeader {
		find = func(columns []Column, first []field) ([]int, error) { return matchPlaces(columns, len(first)) }
	}
	places, err := find([]Column{c}, first)
	switch {
	case err == nil && places[0] == absent:
		return PreviewColumn{Loads: true}
	case err == nil:
		return PreviewColumn{Found: []HeaderColumn{at(places[0])}, Loads: true}
	}
	var out PreviewColumn
	if noHeader {
		return out
	}
	for place, f := range first {
		if key := HeaderKey(f.text); key != "" && c.fits(key) {
			out.Found = append(out.Found, at(place))
		}
	}
	return out
}

// previewRecords converts the records the table holds as the file writes
// them, and keeps the first.
func (r Read) previewRecords(ctx context.Context, db *duck.DB, table, number string, most int, out *Preview) error {
	// one converts a value, and all gathers what did not fit of its column.
	one, all := make([]*conversion.Column, len(r.Columns)), make([]*conversion.Column, len(r.Columns))
	selected := []string{sqltext.DuckName(number)}
	for i, c := range r.Columns {
		column, err := conversion.NewColumn(c.spec(r.Block))
		if err != nil {
			return fmt.Errorf("column %s: %w", c.Name, err)
		}
		column.From(r.Files[0].Name)
		one[i], all[i] = column.Another(), column
		selected = append(selected, sqltext.DuckName(c.Name))
	}
	statement := "SELECT " + strings.Join(selected, ", ") + " FROM " + table + " ORDER BY 1"
	duck.Trace(ctx, statement)
	rows, err := db.QueryContext(ctx, statement)
	if err != nil {
		return err
	}
	defer rows.Close()
	var record int64
	texts, into := make([]sql.NullString, len(one)), []any{&record}
	for i := range texts {
		into = append(into, &texts[i])
	}
	for rows.Next() {
		if err := rows.Scan(into...); err != nil {
			return err
		}
		out.Records++
		shown := most < 0 || out.Records <= int64(most)
		var values []PreviewValue
		if shown {
			values = make([]PreviewValue, len(one))
		}
		for i, column := range one {
			column.NextBatch()
			at := conversion.Place{Record: record}
			if texts[i].Valid {
				column.Field([]byte(texts[i].String), at)
			} else {
				column.Absent(at)
			}
			if shown {
				values[i] = previewValue(column, texts[i])
			}
			if misfits := column.TakeMisfits(); misfits.Count > 0 {
				all[i].AddMisfits(misfits)
			}
		}
		if shown {
			out.First = append(out.First, PreviewRecord{Number: record, Values: values})
		}
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	out.Failure = misfits(r.Files, r.Columns, all)
	return nil
}

// previewValue is the one value a column holds beside the text it came from.
func previewValue(column *conversion.Column, text sql.NullString) PreviewValue {
	var v PreviewValue
	if text.Valid {
		in := text.String
		v.InFile = &in
	}
	if count, first := column.Misfits(); count > 0 {
		v.Misfit = first[0].String()
	} else if !column.IsNull(0) {
		became := column.Written(0)
		lost := column.Lost(0, []byte(text.String))
		v.Became, v.Rounded, v.TimeDropped = &became, lost == conversion.Rounded, lost == conversion.TimeDropped
	}
	return v
}

// asWritten is the type a column kept as the file writes it is read as.
const asWritten = "nvarchar(max)"

// spec is a column's declaration as the conversion takes it.
func (c Column) spec(block Block) conversion.Spec {
	if c.AsWritten {
		return conversion.Spec{Type: asWritten, AsWritten: true}
	}
	return conversion.Spec{Type: c.Type, NotNull: !c.Nullable, Keys: c.Keys, Block: block}
}

// staged is the DuckDB type the column's values are staged as.
func (c Column) staged() string {
	typ := c.Type
	if c.AsWritten {
		typ = asWritten
	}
	// Validated, so it parses.
	declared, _ := definition.ParseWritableType(typ)
	return declared.DuckDB()
}
