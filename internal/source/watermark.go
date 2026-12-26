package source

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"regexp"
	"strconv"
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
	// ReadAs is the type the value was read as, as a Watermark's SourceType,
	// when that is not the type the column has now; empty when it is.
	ReadAs string
	// Also are ranges of the column that are read as well, besides the rows
	// from the value on.
	Also []Range
}

// Range is a range of a column's values, both ends included. Each end is a
// value read from the column as its type is now, written as a Watermark's
// value is.
type Range struct {
	Low, High string
}

// WatermarkTime is how the value of a date and time is written, as a layout
// of package time: six decimals and no time zone.
const WatermarkTime = "2006-01-02 15:04:05.000000"

// startWhere is the WHERE clause of a start, given its comparison and the two
// ends of each of its ranges. A row with no value there is always read: no
// watermark is ever past it.
func startWhere(quoted, atOrPast string, nullable bool, also [][2]string) string {
	where := " WHERE " + quoted + " >= " + atOrPast
	if nullable {
		where += " OR " + quoted + " IS NULL"
	}
	for _, ends := range also {
		where += " OR (" + quoted + " >= " + ends[0] + " AND " + quoted + " <= " + ends[1] + ")"
	}
	return where
}

// sqlServerStart is the WHERE clause of a start in SQL Server's SQL; empty
// for a read of the whole table.
//
// The value is compared in the column's own type. Every read cuts a value
// down and never up (a seventh digit, a datetime's 300ths of a second), so
// what is read starts at the row the value came from, or just before it. One
// read as another type is cut down to the column's first. The high end of a
// range takes in what a read cuts down to it.
func sqlServerStart(s *Start) string {
	if s == nil {
		return ""
	}
	c := s.Column
	also := make([][2]string, len(s.Also))
	for i, r := range s.Also {
		high := r.High
		if strings.EqualFold(c.Type, "datetime2") && c.Scale > 6 {
			// Every seventh digit that was cut off.
			high += "9"
		}
		also[i] = [2]string{sqlServerValue(c, r.Low), sqlServerValue(c, high)}
	}
	return startWhere(sqltext.Bracket(c.Name), sqlServerValue(c, SQLServerCut(*s)), c.Nullable, also)
}

// sqlServerValue is a value of a column, written as a Watermark's value is, in
// SQL Server's SQL and in the column's own type.
func sqlServerValue(c Column, at string) string {
	typ := strings.ToLower(c.Type)
	value := sqltext.NString(at)
	switch typ {
	case "decimal", "numeric":
		return fmt.Sprintf("CAST(%s AS %s(%d,%d))", value, typ, c.Precision, c.Scale)
	case "datetime2":
		return fmt.Sprintf("CAST(%s AS datetime2(%d))", value, c.Scale)
	case "datetime", "smalldatetime":
		// Neither can be read from six decimals.
		return fmt.Sprintf("CAST(CAST(%s AS datetime2(6)) AS %s)", value, typ)
	case "date":
		return "CAST(" + sqltext.NString(at[:len("2006-01-02")]) + " AS date)"
	case "timestamp", "rowversion":
		return "0x" + at
	}
	return "CAST(" + value + " AS " + typ + ")"
}

// SQLServerCut is the value a start in SQL Server compares with: the start's
// own, unless it was read as another type than the column has now. It is then
// cut down to what the column can hold.
func SQLServerCut(s Start) string {
	at := s.Value
	if s.ReadAs == "" {
		return at
	}
	switch strings.ToLower(s.Column.Type) {
	case "tinyint", "smallint", "int", "bigint":
		return cutNumber(&s, 0)
	case "money", "smallmoney":
		return cutNumber(&s, 4)
	case "decimal", "numeric":
		return cutNumber(&s, s.Column.Scale)
	case "datetime2":
		at = cutTime(at, s.Column.Scale)
		if s.ReadAs == "datetime" {
			// Its 300ths become whole thousandths below compatibility
			// level 130.
			at = cutTime(at, 3)
		}
	case "datetime":
		// Every hundredth of a second is a value of its own, and not every
		// thousandth.
		at = cutTime(at, 2)
	case "smalldatetime":
		at = at[:len("2006-01-02 15:04")] + ":00.000000"
	case "date":
		at = at[:len("2006-01-02")] + " 00:00:00.000000"
	}
	return at
}

// oracleStart is the same as sqlServerStart in Oracle's SQL.
func oracleStart(s *Start) string {
	if s == nil {
		return ""
	}
	c, value := s.Column, OracleCut(*s)
	given := givenBack(s)
	if c.Type == "NUMBER" && s.ReadAs != "" && !c.Unconstrained {
		// What was rounded when it was read is given back in the cut.
		value = oracleValue(c, value, "", false)
	} else {
		value = oracleValue(c, value, given, false)
	}
	// A range's ends were read from the column as it is now.
	now := Start{Column: c}
	also := make([][2]string, len(s.Also))
	for i, r := range s.Also {
		also[i] = [2]string{oracleValue(c, r.Low, givenBack(&now), false), oracleValue(c, r.High, givenBack(&now), true)}
	}
	return startWhere(oracleQuote(c.Name), value, c.Nullable, also)
}

// oracleValue is a value of a column, written as a Watermark's value is, in
// Oracle's SQL. given is what a read of a NUMBER may have rounded away, which
// the low end of what is read is put below the value by and the high end
// above it. high says the value is the high end of a range: a timestamp there
// takes in the digits past the sixth, which a read cuts off.
func oracleValue(c Column, value, given string, high bool) string {
	switch {
	case c.Type == "NUMBER":
		switch {
		case given == "":
		case high:
			value += " + " + given
		default:
			value += " - " + given
		}
		return value
	case c.Type == "DATE":
		return "TO_DATE(" + sqltext.String(value[:len("2006-01-02 15:04:05")]) + ", 'YYYY-MM-DD HH24:MI:SS')"
	}
	if digits, _, ok := OracleTimestamp(c.Type); high && (!ok || digits > 6) {
		return "TO_TIMESTAMP(" + sqltext.String(value+"999") + ", 'YYYY-MM-DD HH24:MI:SS.FF9')"
	}
	return "TO_TIMESTAMP(" + sqltext.String(value) + ", 'YYYY-MM-DD HH24:MI:SS.FF6')"
}

// OracleCut is SQLServerCut for a column of Oracle, by the type it has there or
// the one a query's column is read as.
func OracleCut(s Start) string {
	c := s.Column
	switch {
	case c.Type == "DATE":
		return cutTime(s.Value, 0)
	case s.ReadAs == "" || c.Unconstrained || strings.EqualFold(c.Type, unconstrainedRead):
		return s.Value
	case OracleWatermark(c) == FamilyNumber || OracleQueryWatermark(c) == FamilyNumber:
		return cutNumber(&s, c.Scale)
	}
	// A type that does not say its digits is cut to the second.
	digits, _, _ := OracleTimestamp(c.Type)
	return cutTime(s.Value, digits)
}

// unconstrainedRead is what an Oracle query's NUMBER with no precision is read
// as.
const unconstrainedRead = "DECIMAL(38,10)"

// oracleNumber is an Oracle NUMBER as a watermark's type writes it, with its
// scale when it has one.
var oracleNumber = regexp.MustCompile(`^NUMBER(?:\((?:\*|[0-9]+),(-?[0-9]{1,3})\))?$`)

// givenBack is what a start is put below the value, so that no row between it
// and the one it came from is missed; empty for most types. Two reads round,
// which can be up, and half of their last place is given back: an Oracle
// NUMBER with no precision, which is staged with 10 places, and one with more
// than the 38 places a decimal can have. It goes by the type the value was
// read as.
func givenBack(s *Start) string {
	unconstrained, scale := s.Column.Unconstrained, s.Column.Scale
	if s.ReadAs != "" {
		parts := oracleNumber.FindStringSubmatch(s.ReadAs)
		unconstrained = parts != nil && parts[1] == "" || s.ReadAs == unconstrainedRead
		scale = 0
		if parts != nil {
			scale, _ = strconv.Atoi(parts[1])
		}
	}
	switch {
	case unconstrained:
		return "5E-11"
	case scale > 38:
		return "5E-39"
	}
	return ""
}

// cutNumber is a start's value cut down to a scale: the greatest number of the
// scale that is not above it. What the source's conversion made of a value at
// or past it, cut or rounded, is not below that.
func cutNumber(s *Start, scale int) string {
	scale = min(scale, 38)
	v, ok := new(big.Rat).SetString(s.Value)
	if !ok {
		return s.Value
	}
	cut := func(v *big.Rat) string {
		power := powerOfTen(scale)
		scaled := new(big.Rat).Mul(v, power)
		// Div rounds down for a divisor above zero.
		whole := new(big.Int).Div(scaled.Num(), scaled.Denom())
		return new(big.Rat).Quo(new(big.Rat).SetInt(whole), power).FloatString(max(scale, 0))
	}
	if given := givenBack(s); given != "" {
		less, _ := new(big.Rat).SetString(given)
		if lower := cut(new(big.Rat).Sub(v, less)); HoldsWatermark(s.Column, lower) {
			return lower
		}
		// The value is the least the column can hold.
	}
	return cut(v)
}

// cutTime is a date and time, written as WatermarkTime, cut down to its first
// digits after the second.
func cutTime(value string, digits int) string {
	if digits >= 6 {
		return value
	}
	return value[:len(value)-6+digits] + strings.Repeat("0", 6-digits)
}

func powerOfTen(n int) *big.Rat {
	power := new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(max(n, -n))), nil))
	if n < 0 {
		power.Inv(power)
	}
	return power
}

// HoldsWatermark says a column's type can hold a watermark's value, which it
// always can unless the column had a wider type when the value was read. A
// value that would have to be rounded at the very end of the type's range
// counts as one it cannot hold.
func HoldsWatermark(c Column, value string) bool {
	switch strings.ToLower(c.Type) {
	case "tinyint":
		return inRange(value, 0, "0", "255")
	case "smallint":
		return inRange(value, 0, "32768", "32767")
	case "int":
		return inRange(value, 0, "2147483648", "2147483647")
	case "bigint":
		return inRange(value, 0, "9223372036854775808", "9223372036854775807")
	case "smallmoney":
		return inRange(value, 4, "2147483648", "2147483647")
	case "money":
		return inRange(value, 4, "9223372036854775808", "9223372036854775807")
	case "decimal", "numeric", "number":
		if c.Unconstrained {
			return true
		}
		// A NUMBER(*,s) has 38 digits.
		greatest := strings.Repeat("9", cmp.Or(c.Precision, 38))
		return inRange(value, c.Scale, greatest, greatest)
	case "smalldatetime":
		return value >= "1900-01-01" && value < "2079-06-06 23:59"
	case "datetime":
		return value >= "1753-01-01"
	}
	return true
}

// inRange says a number, rounded away from zero to a scale, has at most the
// digits given, without its point: least is those of the lowest value, and
// greatest those of the highest.
func inRange(value string, scale int, least, greatest string) bool {
	v, ok := new(big.Rat).SetString(value)
	if !ok {
		return false
	}
	limit, _ := new(big.Int).SetString(greatest, 10)
	if v.Sign() < 0 {
		limit.SetString(least, 10)
	}
	// Rounded away from zero it is past the limit exactly when it is past it
	// unrounded, since the limit is whole.
	return v.Abs(v).Mul(v, powerOfTen(scale)).Cmp(new(big.Rat).SetInt(limit)) <= 0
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
