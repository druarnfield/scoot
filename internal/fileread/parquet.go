package fileread

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/druarnfield/scoot/internal/conversion"
	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/sqltext"
)

// Parquet is the format of a data file that states its columns' types (file
// sources spec #394, section 9, ADR 0025).
const Parquet = "parquet"

// Footer is what a Parquet file's footer states of its columns: no row of
// the file is read to learn it.
type Footer struct {
	// File is the data file's name.
	File string
	// Columns are the file's columns, in its order. A nested column is one.
	Columns []FooterColumn
}

// FooterColumn is one column a footer states.
type FooterColumn struct {
	// Name is the column's name exactly as the file writes it.
	Name string
	// Type is the type the file states, in the one spelling the definition
	// package gives a Parquet type.
	Type string
}

// ReadFooter reads a Parquet file's footer.
func ReadFooter(ctx context.Context, db *duck.DB, file DataFile) (Footer, error) {
	return readFooter(ctx, db, file)
}

// NoFileColumn fails a file one of whose columns has the name of one of the
// pipeline's file columns, as every format's reader does.
func (f Footer) NoFileColumn(fileColumns []string) error {
	if err := noFileColumn(fileColumns, f.names()); err != nil {
		return fmt.Errorf("the data file %s %w", f.File, err)
	}
	return nil
}

func (f Footer) names() []string {
	names := make([]string, len(f.Columns))
	for i, c := range f.Columns {
		names[i] = c.Name
	}
	return names
}

// querier is a DuckDB, or one connection to it.
type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func readFooter(ctx context.Context, db querier, file DataFile) (Footer, error) {
	if err := named(file); err != nil {
		return Footer{}, err
	}
	from := onlyFile(file.Path)
	schema := "SELECT name, type, type_length, num_children, converted_type, scale, precision, logical_type FROM parquet_schema(" + from + ")"
	duck.Trace(ctx, schema)
	rows, err := db.QueryContext(ctx, schema)
	if err != nil {
		return Footer{}, unreadableParquet(ctx, file, err)
	}
	defer rows.Close()
	var elements []schemaElement
	for rows.Next() {
		var e schemaElement
		if err := rows.Scan(&e.name, &e.physical, &e.length, &e.children, &e.converted, &e.scale, &e.precision, &e.logical); err != nil {
			return Footer{}, unreadableParquet(ctx, file, err)
		}
		elements = append(elements, e)
	}
	if err := rows.Err(); err != nil {
		return Footer{}, unreadableParquet(ctx, file, err)
	}
	// How DuckDB will read each column says whether a time or a timestamp is
	// adjusted to UTC, which an old file states with no logical type.
	described := "SELECT column_type FROM (DESCRIBE SELECT * FROM read_parquet(" + from + "))"
	duck.Trace(ctx, described)
	types, err := db.QueryContext(ctx, described)
	if err != nil {
		return Footer{}, unreadableParquet(ctx, file, err)
	}
	defer types.Close()
	var read []string
	for types.Next() {
		var t string
		if err := types.Scan(&t); err != nil {
			return Footer{}, unreadableParquet(ctx, file, err)
		}
		read = append(read, t)
	}
	if err := types.Err(); err != nil {
		return Footer{}, unreadableParquet(ctx, file, err)
	}

	footer := Footer{File: file.Name}
	// The first element is the root, and the elements after it are the
	// columns in order, each followed by everything nested in it.
	for at := 1; at < len(elements); at = past(elements, at) {
		e := elements[at]
		utc := false
		if i := len(footer.Columns); i < len(read) {
			utc = strings.Contains(read[i], "WITH TIME ZONE") || strings.Contains(read[i], "TZ")
		}
		footer.Columns = append(footer.Columns, FooterColumn{Name: e.name.String, Type: e.typ(utc)})
	}
	if len(footer.Columns) != len(read) {
		return Footer{}, fmt.Errorf("the data file %s cannot be read: its footer states %d columns and scoot's DuckDB reads %d",
			file.Name, len(footer.Columns), len(read))
	}
	return footer, nil
}

// past is the place of the first element after the one at a place and
// everything nested in it.
func past(elements []schemaElement, at int) int {
	next := at + 1
	for range elements[at].children.Int64 {
		if next >= len(elements) {
			break
		}
		next = past(elements, next)
	}
	return next
}

// unreadableParquet is the failure of a file whose footer DuckDB would not
// read. DuckDB names the file by its path on this machine, which is taken
// out: a data file is named as its source lists it.
func unreadableParquet(ctx context.Context, file DataFile, err error) error {
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	said := strings.TrimSpace(strings.SplitN(err.Error(), "\n", 2)[0])
	if strings.Contains(said, "Unsupported converted type (20)") {
		return fmt.Errorf("the data file %s cannot be read: it has a BSON column, and scoot's DuckDB reads no file that has one, whatever the pipeline lists", file.Name)
	}
	said = strings.ReplaceAll(strings.ReplaceAll(said, "'"+file.Path+"'", file.Name), file.Path, file.Name)
	return fmt.Errorf("%s: %s", notReadable(file), said)
}

func notReadable(file DataFile) string {
	return fmt.Sprintf("the data file %s is not a Parquet file scoot's DuckDB can read", file.Name)
}

// unreadableRows is the failure of a file whose footer was read and whose
// rows DuckDB would not read.
func unreadableRows(ctx context.Context, file DataFile, err error) error {
	err = unreadableParquet(ctx, file, err)
	if ctx.Err() != nil {
		return err
	}
	return &rowsError{what: notReadable(file), said: err.Error()}
}

// schemaElement is one element of a footer's schema, as DuckDB's
// parquet_schema gives it.
type schemaElement struct {
	name, physical, converted, logical sql.NullString
	length, children, scale, precision sql.NullInt64
}

// typ is the element's type in the definition package's spelling. utc says
// DuckDB reads it as adjusted to UTC.
func (e schemaElement) typ(utc bool) string {
	logical, _, _ := strings.Cut(e.logical.String, "(")
	converted := e.converted.String
	if e.children.Int64 > 0 {
		return e.nested(logical)
	}
	zone := ""
	if utc {
		zone = ",UTC"
	}
	switch {
	case logical == "TimeType" || converted == "TIME_MILLIS" || converted == "TIME_MICROS":
		return "TIME(" + e.unit("TIME_MILLIS", "TIME_MICROS") + zone + ")"
	case logical == "TimestampType" || converted == "TIMESTAMP_MILLIS" || converted == "TIMESTAMP_MICROS":
		return "TIMESTAMP(" + e.unit("TIMESTAMP_MILLIS", "TIMESTAMP_MICROS") + zone + ")"
	case logical == "DecimalType" || converted == "DECIMAL":
		return fmt.Sprintf("DECIMAL(%d,%d)", e.precision.Int64, e.scale.Int64)
	case logical == "StringType" || converted == "UTF8":
		return "STRING"
	case logical == "DateType" || converted == "DATE":
		return "DATE"
	case logical == "UUIDType":
		return "UUID"
	case logical == "Float16Type":
		return "FLOAT16"
	}
	switch converted {
	case "INT_8", "INT_16", "INT_32", "INT_64", "UINT_8", "UINT_16", "UINT_32", "UINT_64":
		return strings.Replace(converted, "_", "", 1)
	case "ENUM", "JSON", "BSON", "INTERVAL":
		return converted
	}
	switch logical {
	case "IntType":
		return e.integer()
	case "":
	default:
		// EnumType, JsonType, NullType, and whatever a later format adds.
		return strings.ToUpper(strings.TrimSuffix(logical, "Type"))
	}
	if e.physical.String == "FIXED_LEN_BYTE_ARRAY" {
		return fmt.Sprintf("FIXED_LEN_BYTE_ARRAY(%d)", e.length.Int64)
	}
	return e.physical.String
}

// nested is the type of an element that has children: a list, a map, a
// struct, or whatever logical type a group states.
func (e schemaElement) nested(logical string) string {
	switch converted := e.converted.String; {
	case converted == "LIST" || logical == "ListType":
		return "LIST"
	case converted == "MAP" || converted == "MAP_KEY_VALUE" || logical == "MapType":
		return "MAP"
	case logical != "":
		return strings.ToUpper(strings.TrimSuffix(logical, "Type"))
	}
	return "STRUCT"
}

// unit is the unit of a time or a timestamp, from its logical type or from
// the converted type an older file states it with.
func (e schemaElement) unit(millis, micros string) string {
	switch {
	case strings.Contains(e.logical.String, "NANOS=NanoSeconds()"):
		return "NANOS"
	case strings.Contains(e.logical.String, "MICROS=MicroSeconds()") || e.converted.String == micros:
		return "MICROS"
	case strings.Contains(e.logical.String, "MILLIS=MilliSeconds()") || e.converted.String == millis:
		return "MILLIS"
	}
	return "?"
}

// integer is the type of an integer that has a logical type and no
// converted type. DuckDB prints the width as the one byte it is.
func (e schemaElement) integer() string {
	_, after, _ := strings.Cut(e.logical.String, "bitWidth=")
	width := 0
	if after != "" {
		width = int(after[0])
	}
	name := "INT"
	if strings.Contains(e.logical.String, "isSigned=0") {
		name = "UINT"
	}
	switch width {
	case 8, 16, 32, 64:
		return fmt.Sprintf("%s%d", name, width)
	}
	return e.physical.String
}

// parquet reads every Parquet file of the set into a new DuckDB table, with
// DuckDB's own reader on one connection whose time zone is UTC: a timestamp
// adjusted to UTC is then converted as the instant it is, whatever zone the
// machine is in (ADR 0025). The row columns follow the data's, as in every
// format: a Parquet file gives a row its number, from 1, and no sheet.
func (r Read) parquet(ctx context.Context, db *duck.DB, duckTable string) (rows int64, err error) {
	if len(r.Columns) == 0 {
		return 0, errors.New("a read of data files needs at least one column")
	}
	ofRows, err := r.rowColumns()
	if err != nil {
		return 0, err
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		return 0, fmt.Errorf("a connection to DuckDB: %w", err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "SET TimeZone = 'UTC'"); err != nil {
		return 0, fmt.Errorf("setting DuckDB's time zone to UTC: %w", err)
	}
	made := false
	defer func() {
		// Best effort: the connection goes back as it came, and a failed
		// read leaves no table.
		background := context.WithoutCancel(ctx)
		_, _ = conn.ExecContext(background, "RESET TimeZone")
		if err != nil && made {
			_, _ = conn.ExecContext(background, "DROP TABLE IF EXISTS "+sqltext.DuckName(duckTable))
		}
	}()

	unfit := &MisfitError{}
	for _, file := range r.Files {
		started := time.Now()
		footer, err := readFooter(ctx, conn, file)
		if err != nil {
			return 0, err
		}
		selected, checked, err := r.parquetColumns(footer, file)
		if err != nil {
			return 0, err
		}
		from, number := parquetRows(file), ""
		if len(ofRows) > 0 {
			from, number = footer.numbered(file)
		}
		for _, c := range ofRows {
			selected = append(selected, number+" AS "+sqltext.DuckName(c.Name))
		}
		misfits, err := parquetMisfits(ctx, conn, file, footer, checked)
		if err != nil {
			return 0, err
		}
		if unfit.Add(misfits); unfit.Values > 0 {
			continue // every file is looked at before the read fails
		}
		does := "INSERT INTO " + sqltext.DuckName(duckTable)
		if !made {
			does = "CREATE TABLE " + sqltext.DuckName(duckTable) + " AS"
		}
		statement := fmt.Sprintf("%s SELECT %s FROM %s", does, strings.Join(selected, ", "), from)
		duck.Trace(ctx, statement)
		result, err := conn.ExecContext(ctx, statement)
		if err != nil {
			return 0, unreadableRows(ctx, file, err)
		}
		made = true
		read, err := result.RowsAffected()
		if err != nil {
			return 0, fmt.Errorf("the data file %s: %w", file.Name, err)
		}
		rows += read
		if r.FileFinished != nil {
			r.FileFinished(Finished{File: file.Name, Rows: read, Bytes: file.Size, Took: max(time.Since(started), 1)})
		}
	}
	if unfit.Values > 0 {
		return 0, unfit
	}
	return rows, nil
}

// onlyFile is a file's path as a DuckDB statement names that file and no
// other. DuckDB reads a path as a pattern, in which `*`, `?` and `[` match
// other names: a file named x[1].parquet would be read as x1.parquet beside
// it. A path with none of them is opened as it is written. In one that has
// any, each is written as a set of that one character.
func onlyFile(path string) string {
	if !strings.ContainsAny(path, patternCharacters) {
		return sqltext.String(path)
	}
	var b strings.Builder
	for _, r := range path {
		if strings.ContainsRune(patternCharacters, r) {
			b.WriteString("[" + string(r) + "]")
			continue
		}
		b.WriteRune(r)
	}
	return sqltext.String(b.String())
}

// patternCharacters are what makes DuckDB read a path as a pattern.
const patternCharacters = "*?["

// named fails a Parquet file that no DuckDB statement can name: a pattern
// parts a path at a backslash on every system and has no spelling for one, so
// where a backslash is a character of a name, a path that holds one beside a
// character of a pattern matches nothing or another file.
func named(file DataFile) error {
	if filepath.Separator != '\\' && strings.Contains(file.Path, `\`) && strings.ContainsAny(file.Path, patternCharacters) {
		return fmt.Errorf("the data file %s cannot be read: its path has a backslash and one of * ? [ in it, and scoot's DuckDB cannot name such a Parquet file: give the file, or the folder it is in, a name without the backslash", file.Name)
	}
	return nil
}

// parquetRows is a Parquet file's rows, as a statement reads from them.
func parquetRows(file DataFile) string {
	return "read_parquet(" + onlyFile(file.Path) + ")"
}

// numbered is a Parquet file's rows with the number of each: what a
// statement reads from, and the expression that is the number, from 1.
//
// DuckDB counts the rows itself, in a column it names file_row_number, and
// refuses to for a file that holds a column of that name. The rows of such a
// file are counted as they come, which is the file's order.
func (f Footer) numbered(file DataFile) (from, number string) {
	has := func(name string) bool {
		return slices.ContainsFunc(f.Columns, func(c FooterColumn) bool { return strings.EqualFold(c.Name, name) })
	}
	if !has("file_row_number") {
		return "read_parquet(" + onlyFile(file.Path) + ", file_row_number = true)", "CAST(file_row_number + 1 AS BIGINT)"
	}
	name := "scoot_row_number"
	for has(name) {
		name += "_"
	}
	return "(SELECT *, row_number() OVER () AS " + name + " FROM " + parquetRows(file) + ")", name
}

// checkedColumn is a column of a Parquet file whose values are converted to
// a declared type that is not the file's own.
type checkedColumn struct {
	// listed is the column's name in the pipeline, and inFile in the file.
	listed, inFile string
	// fileType is the type the file states, declared the type the pipeline
	// declares and duckType the DuckDB type that is staged as.
	fileType, declared, duckType string
}

// parquetColumns is what the read selects from one file for each listed
// column, and the columns whose conversion must be tested first.
func (r Read) parquetColumns(footer Footer, file DataFile) (selected []string, checked []checkedColumn, err error) {
	if err := footer.NoFileColumn(r.FileColumns); err != nil {
		return nil, nil, err
	}
	for _, c := range r.Columns {
		as := " AS " + sqltext.DuckName(c.Name)
		target := ""
		if c.Type != "" {
			declared, err := definition.ParseWritableType(c.Type)
			if err != nil {
				return nil, nil, fmt.Errorf("column %s: %w", c.Name, err)
			}
			target = declared.DuckDB()
		}
		var found []FooterColumn
		for _, has := range footer.Columns {
			if strings.EqualFold(has.Name, c.Name) {
				found = append(found, has)
			}
		}
		switch {
		case len(found) > 1:
			return nil, nil, twice(file.Name, c.Name, found)
		case len(found) == 0 && !c.Optional:
			return nil, nil, fmt.Errorf("the data file %s has no column %s: its columns are %s", file.Name, c.Name, list(shown(footer.names()), "and"))
		case len(found) == 0:
			if target == "" {
				target, _ = definition.ParquetStaged(c.FileType)
			}
			if target == "" {
				return nil, nil, fmt.Errorf("the data file %s has no column %s, which is optional, and nothing gives its type: give %s a type under the pipeline's columns",
					file.Name, c.Name, c.Name)
			}
			selected = append(selected, "CAST(NULL AS "+target+")"+as)
			continue
		}
		has := found[0]
		staged, ok := definition.ParquetStaged(has.Type)
		switch {
		case !ok:
			return nil, nil, fmt.Errorf("the data file %s has the column %s as %s, a type with no SQL Server type: leave %s out of the pipeline's columns",
				file.Name, has.Name, has.Type, c.Name)
		case target == "" && c.FileType != "" && c.FileType != has.Type:
			return nil, nil, fmt.Errorf("the data file %s has the column %s as %s, and its file set was compared with %s as %s: the file changed since its footer was read",
				file.Name, has.Name, has.Type, c.Name, c.FileType)
		case target == "":
			target = staged
		case target != staged:
			checked = append(checked, checkedColumn{listed: c.Name, inFile: has.Name, fileType: has.Type, declared: c.Type, duckType: target})
		}
		selected = append(selected, "CAST("+sqltext.DuckName(has.Name)+" AS "+target+")"+as)
	}
	return selected, checked, nil
}

// parquetMisfits are the values of one file that do not convert to the types
// declared for them, by column, each with the first of them as the
// conversion keeps a value of text that does not fit. A value that converts
// with less precision is not one.
func parquetMisfits(ctx context.Context, db querier, file DataFile, footer Footer, checked []checkedColumn) (*MisfitError, error) {
	unfit := &MisfitError{Files: 1, File: file.Name}
	if len(checked) == 0 {
		return unfit, nil
	}
	fails := func(c checkedColumn) string {
		name := sqltext.DuckName(c.inFile)
		return fmt.Sprintf("%s IS NOT NULL AND TRY_CAST(%s AS %s) IS NULL", name, name, c.duckType)
	}
	counts := make([]string, len(checked))
	for i, c := range checked {
		counts[i] = "count(*) FILTER (WHERE " + fails(c) + ")"
	}
	statement := "SELECT " + strings.Join(counts, ", ") + " FROM " + parquetRows(file)
	duck.Trace(ctx, statement)
	failed, into := make([]int64, len(checked)), make([]any, len(checked))
	for i := range failed {
		into[i] = &failed[i]
	}
	if err := db.QueryRowContext(ctx, statement).Scan(into...); err != nil {
		return nil, unconvertible(ctx, file, checked, err)
	}
	from, number := footer.numbered(file)
	for i, c := range checked {
		if failed[i] == 0 {
			continue
		}
		column := ColumnMisfits{Name: c.listed, Type: c.declared, Misfits: conversion.Misfits{Count: failed[i]}}
		first := fmt.Sprintf("SELECT %s, CAST(%s AS VARCHAR) FROM %s WHERE %s ORDER BY 1 LIMIT %d",
			number, sqltext.DuckName(c.inFile), from, fails(c), conversion.Kept)
		duck.Trace(ctx, first)
		rows, err := db.QueryContext(ctx, first)
		if err != nil {
			return nil, unreadableRows(ctx, file, err)
		}
		for rows.Next() {
			var record int64
			var value string
			if err := rows.Scan(&record, &value); err != nil {
				rows.Close()
				return nil, unreadableRows(ctx, file, err)
			}
			column.First = append(column.First, conversion.Misfit{
				File: file.Name, Place: conversion.Place{Record: record}, Value: conversion.Shown(value), Reason: "is " + c.fileType + " and does not convert",
			})
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return nil, unreadableRows(ctx, file, err)
		}
		unfit.Values += failed[i]
		unfit.Columns = append(unfit.Columns, column)
	}
	return unfit, nil
}

// unconvertible is the failure of a file one of whose columns DuckDB has no
// conversion for into the type declared, which DuckDB says before it reads a
// row.
func unconvertible(ctx context.Context, file DataFile, checked []checkedColumn, err error) error {
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	said := strings.TrimSpace(strings.SplitN(err.Error(), "\n", 2)[0])
	said = strings.ReplaceAll(strings.ReplaceAll(said, "'"+file.Path+"'", file.Name), file.Path, file.Name)
	types := make([]string, len(checked))
	for i, c := range checked {
		types[i] = fmt.Sprintf("%s, %s in the file, to %s", c.listed, c.fileType, c.declared)
	}
	what := fmt.Sprintf("the data file %s has a column whose type does not convert to the type declared for it (%s)", file.Name, strings.Join(types, "; "))
	return &rowsError{what: what, said: what + ": " + said}
}
