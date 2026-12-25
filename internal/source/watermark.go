package source

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/druarnfield/scoot/internal/sqltext"
)

// Family is the type family of a watermark: what its value is written and
// compared as. The names are part of the watermark's format.
type Family string

const (
	FamilyNumber     Family = "number"
	FamilyDatetime   Family = "datetime"
	FamilyRowversion Family = "rowversion"
)

// SQLServerWatermark is the family of a watermark on a SQL Server column, or
// empty for a column that cannot carry one: a string, whose order is its
// collation's, a float, which is not exact, and a time of day or a time with
// an offset.
func SQLServerWatermark(c Column) Family {
	switch strings.ToLower(c.Type) {
	case "tinyint", "smallint", "int", "bigint", "decimal", "numeric", "money", "smallmoney":
		return FamilyNumber
	case "date", "smalldatetime", "datetime", "datetime2":
		return FamilyDatetime
	case "timestamp", "rowversion":
		return FamilyRowversion
	}
	return ""
}

// OracleWatermark is the same for a column of an Oracle table. A timestamp
// with a time zone, a local one included, carries none.
func OracleWatermark(c Column) Family {
	switch c.Type {
	case "NUMBER":
		return FamilyNumber
	case "DATE":
		return FamilyDatetime
	}
	if _, local, ok := OracleTimestamp(c.Type); ok && !local {
		return FamilyDatetime
	}
	return ""
}

// OracleQueryWatermark is the same for a column of an Oracle query, whose Type
// is the DuckDB type it is read as. A VARCHAR is none, whatever it was in
// Oracle: a FLOAT and a timestamp with a time zone are read as one too.
func OracleQueryWatermark(c Column) Family {
	switch {
	case c.Type == "BIGINT", strings.HasPrefix(c.Type, "DECIMAL("):
		return FamilyNumber
	case c.Type == "TIMESTAMP":
		return FamilyDatetime
	}
	return ""
}

// Start says where the read of a table or a query starts: at a value of one of
// its columns, that value included. The value is a Watermark's.
type Start struct {
	Column Column
	Value  string
}

// WatermarkTime is how the value of a date and time is written, as a layout
// of package time: six decimals and no time zone.
const WatermarkTime = "2006-01-02 15:04:05.000000"

// startWhere is the WHERE clause of a start, given its comparison. A row
// with no value there is always read: no watermark is ever past it.
func startWhere(quoted, atOrPast string, nullable bool) string {
	where := " WHERE " + quoted + " >= " + atOrPast
	if nullable {
		where += " OR " + quoted + " IS NULL"
	}
	return where
}

// sqlServerStart is the WHERE clause of a start in SQL Server's SQL; empty
// for a read of the whole table.
//
// The value is compared in the column's own type. Every read cuts a value
// down and never up (a seventh digit, a datetime's 300ths of a second), so
// what is read starts at the row the value came from, or just before it.
func sqlServerStart(s *Start) string {
	if s == nil {
		return ""
	}
	c, value := s.Column, sqltext.NString(s.Value)
	typ := strings.ToLower(c.Type)
	switch typ {
	case "decimal", "numeric":
		value = fmt.Sprintf("CAST(%s AS %s(%d,%d))", value, typ, c.Precision, c.Scale)
	case "datetime2":
		value = fmt.Sprintf("CAST(%s AS datetime2(%d))", value, c.Scale)
	case "datetime", "smalldatetime":
		// Neither can be read from six decimals.
		value = fmt.Sprintf("CAST(CAST(%s AS datetime2(6)) AS %s)", value, typ)
	case "date":
		value = "CAST(" + sqltext.NString(s.Value[:len("2006-01-02")]) + " AS date)"
	case "timestamp", "rowversion":
		value = "0x" + s.Value
	default:
		value = "CAST(" + value + " AS " + typ + ")"
	}
	return startWhere(sqltext.Bracket(c.Name), value, c.Nullable)
}

// oracleStart is the same in Oracle's SQL.
func oracleStart(s *Start) string {
	if s == nil {
		return ""
	}
	c, value := s.Column, s.Value
	switch {
	case c.Type == "NUMBER" && c.Unconstrained:
		// The two reads that round, which can be up: to the 10 places an
		// unconstrained NUMBER is staged with, and to the 38 a decimal can
		// have. Half of the last place is given back, so that no row between
		// the rounded value and the one it came from is missed.
		value += " - 5E-11"
	case c.Type == "NUMBER" && c.Scale > 38:
		value += " - 5E-39"
	case c.Type == "NUMBER":
	case c.Type == "DATE":
		value = "TO_DATE(" + sqltext.String(value[:len("2006-01-02 15:04:05")]) + ", 'YYYY-MM-DD HH24:MI:SS')"
	default:
		value = "TO_TIMESTAMP(" + sqltext.String(value) + ", 'YYYY-MM-DD HH24:MI:SS.FF6')"
	}
	return startWhere(oracleQuote(c.Name), value, c.Nullable)
}

// WatermarkFormat is the format scoot writes a watermark in. The exact form
// of each format is in docs/maintainers/changing-the-records.md: read it
// before changing anything here. A released format never changes.
const WatermarkFormat = 1

// Watermark is a target's recorded watermark: the greatest value of one
// column among the rows a pipeline run extracted.
type Watermark struct {
	// Column is the column's name as the source spells it, and SourceType its
	// type there, written as a definition's source type is.
	Column     string
	Family     Family
	SourceType string
	// Value is the value, nil when no row had one: a number in full, a date
	// and time as WatermarkTime, a rowversion as its eight bytes in upper-case
	// hexadecimal.
	Value *string
	// Source is the source's name, and Reads what was read of it: the table
	// as the pipeline declares it, or the SHA-256 of the query's text.
	Source, Reads string
}

// watermarkDocument1 is a document of format 1. A pointer tells a missing key
// from an empty one; Value is null when there is none, and always there.
type watermarkDocument1 struct {
	Column     *string         `json:"column"`
	Family     *Family         `json:"family"`
	SourceType *string         `json:"source_type"`
	Value      json.RawMessage `json:"value"`
	Source     *string         `json:"source"`
	Reads      *string         `json:"reads"`
}

// Document is the watermark as a document of WatermarkFormat.
func (w Watermark) Document() (string, error) {
	value, err := json.Marshal(w.Value)
	if err != nil {
		return "", err
	}
	text, err := json.Marshal(watermarkDocument1{
		Column: &w.Column, Family: &w.Family, SourceType: &w.SourceType, Value: value, Source: &w.Source, Reads: &w.Reads,
	})
	return string(text), err
}

// ReadWatermark reads a document of a format. The error says why it cannot
// be read: the format is not one this engine knows, or the document is not of
// that format.
func ReadWatermark(format int64, document string) (Watermark, error) {
	switch format {
	case 1:
		return readWatermarkDocument1(document)
	}
	return Watermark{}, fmt.Errorf("it is in format %d, which this engine does not know", format)
}

func readWatermarkDocument1(document string) (Watermark, error) {
	notJSON := func(err error) (Watermark, error) {
		return Watermark{}, fmt.Errorf("its document is not the JSON of format 1: %w", err)
	}
	var doc watermarkDocument1
	decoder := json.NewDecoder(strings.NewReader(document))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&doc); err != nil {
		return notJSON(err)
	}
	if _, more := decoder.Token(); !errors.Is(more, io.EOF) {
		return notJSON(errors.New("something follows the document"))
	}
	for _, required := range []struct {
		key   string
		there bool
	}{
		{"column", doc.Column != nil}, {"family", doc.Family != nil}, {"source_type", doc.SourceType != nil},
		{"value", doc.Value != nil}, {"source", doc.Source != nil}, {"reads", doc.Reads != nil},
	} {
		if !required.there {
			return Watermark{}, fmt.Errorf("its document has no %s", required.key)
		}
	}
	w := Watermark{Column: *doc.Column, Family: *doc.Family, SourceType: *doc.SourceType, Source: *doc.Source, Reads: *doc.Reads}
	if err := json.Unmarshal(doc.Value, &w.Value); err != nil {
		return notJSON(err)
	}
	return w, w.checkValue()
}

var (
	numberValue     = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?$`)
	rowversionValue = regexp.MustCompile(`^[0-9A-F]{16}$`)
)

// checkValue says why the value is not written as its family's are. The value
// goes into the statement the next extract is read with, so nothing else may.
func (w Watermark) checkValue() error {
	var written func(string) bool
	switch w.Family {
	case FamilyNumber:
		written = numberValue.MatchString
	case FamilyDatetime:
		written = func(value string) bool {
			at, err := time.Parse(WatermarkTime, value)
			return err == nil && at.Format(WatermarkTime) == value
		}
	case FamilyRowversion:
		written = rowversionValue.MatchString
	default:
		return fmt.Errorf("its document has the family %q, which this engine does not know", w.Family)
	}
	if w.Value != nil && !written(*w.Value) {
		return fmt.Errorf("its document has the value %q, which is not written as a %s is", *w.Value, w.Family)
	}
	return nil
}
