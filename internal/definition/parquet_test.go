package definition_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/source"
)

// Every row of the table of the file sources spec #394, section 9: a Parquet
// column with no declared type lands under the type its file states, and is
// staged as the DuckDB type scoot can write into it.
func TestAParquetColumnLandsUnderTheTypeItsFileStates(t *testing.T) {
	cases := []struct{ fileType, lands, staged string }{
		{"BOOLEAN", "bit", "BOOLEAN"},
		{"INT8", "smallint", "SMALLINT"},
		{"INT16", "smallint", "SMALLINT"},
		{"INT32", "int", "INTEGER"},
		{"INT64", "bigint", "BIGINT"},
		{"UINT8", "tinyint", "UTINYINT"},
		{"UINT16", "int", "INTEGER"},
		{"UINT32", "bigint", "BIGINT"},
		{"UINT64", "decimal(20,0)", "DECIMAL(20,0)"},
		{"FLOAT16", "real", "FLOAT"},
		{"FLOAT", "real", "FLOAT"},
		{"DOUBLE", "float", "DOUBLE"},
		{"DECIMAL(12,4)", "decimal(12,4)", "DECIMAL(12,4)"},
		{"DECIMAL(38,38)", "decimal(38,38)", "DECIMAL(38,38)"},
		{"DATE", "date", "DATE"},
		{"TIME(MILLIS)", "time(6)", "TIME"},
		{"TIME(MICROS)", "time(6)", "TIME"},
		{"TIME(NANOS)", "time(7)", "TIME_NS"},
		{"TIMESTAMP(MILLIS)", "datetime2(3)", "TIMESTAMP"},
		{"TIMESTAMP(MICROS)", "datetime2(6)", "TIMESTAMP"},
		{"TIMESTAMP(NANOS)", "datetime2(7)", "TIMESTAMP_NS"},
		{"INT96", "datetime2(6)", "TIMESTAMP"},
		{"TIMESTAMP(MILLIS,UTC)", "datetimeoffset(3)", "TIMESTAMP WITH TIME ZONE"},
		{"TIMESTAMP(MICROS,UTC)", "datetimeoffset(6)", "TIMESTAMP WITH TIME ZONE"},
		{"TIMESTAMP(NANOS,UTC)", "datetimeoffset(7)", "TIMESTAMPTZ_NS"},
		{"STRING", "nvarchar(4000)", "VARCHAR"},
		{"ENUM", "nvarchar(4000)", "VARCHAR"},
		{"JSON", "nvarchar(4000)", "VARCHAR"},
		{"BYTE_ARRAY", "varbinary(8000)", "BLOB"},
		{"FIXED_LEN_BYTE_ARRAY(4)", "binary(4)", "BLOB"},
		{"FIXED_LEN_BYTE_ARRAY(8000)", "binary(8000)", "BLOB"},
		{"FIXED_LEN_BYTE_ARRAY(8001)", "varbinary(max)", "BLOB"},
		{"UUID", "uniqueidentifier", "UUID"},
	}
	for _, c := range cases {
		def, err := definition.FromParquetColumns([]source.Column{{Name: "c", Type: c.fileType}})
		if err != nil {
			t.Errorf("%s: %v", c.fileType, err)
			continue
		}
		// The file's REQUIRED mark is ignored: every column is nullable.
		want := []definition.Column{{Name: "c", Type: c.lands, Nullable: true, SourceType: c.fileType}}
		if !reflect.DeepEqual(def.Columns, want) {
			t.Errorf("%s: got %+v, want %+v", c.fileType, def.Columns, want)
		}
		if staged, ok := definition.ParquetStaged(c.fileType); !ok || staged != c.staged {
			t.Errorf("%s is staged as %q (%v), want %s", c.fileType, staged, ok, c.staged)
		}
	}
}

// A type with no SQL Server type is refused, and the error names each column
// with the type its file states and says how to go on.
func TestAParquetTypeWithNoSQLServerTypeIsRefusedByName(t *testing.T) {
	for _, fileType := range []string{
		"LIST", "STRUCT", "MAP", "INTERVAL", "TIME(MILLIS,UTC)", "TIME(MICROS,UTC)", "TIME(NANOS,UTC)",
		"DECIMAL(39,0)", "DECIMAL(40,10)", "BSON", "NULL", "VARIANT", "FIXED_LEN_BYTE_ARRAY(0)", "decimal(9,2)", "",
	} {
		_, err := definition.FromParquetColumns([]source.Column{{Name: "ok", Type: "INT32"}, {Name: "odd", Type: fileType}})
		var refused *definition.RefusedParquetTypes
		if fileType == "" {
			// A column whose type no file gave is the override's to type.
			if err != nil {
				t.Errorf("a column with no file type: %v", err)
			}
			continue
		}
		if !errors.As(err, &refused) {
			t.Errorf("%q: got %v, want it refused", fileType, err)
			continue
		}
		if want := []definition.RefusedColumn{{Column: "odd", Type: fileType}}; !reflect.DeepEqual(refused.Columns, want) {
			t.Errorf("%q: refused %+v, want %+v", fileType, refused.Columns, want)
		}
		if _, ok := definition.ParquetStaged(fileType); ok {
			t.Errorf("%q has a staged type and no SQL Server type", fileType)
		}
	}
	_, err := definition.FromParquetColumns([]source.Column{{Name: "tags", Type: "LIST"}, {Name: "big", Type: "DECIMAL(40,10)"}})
	want := "types with no SQL Server type: column tags is LIST, column big is DECIMAL(40,10), which has more than 38 digits; leave each out of the pipeline's columns, which then lists every column it loads"
	if err == nil || err.Error() != want {
		t.Errorf("the refusal reads\n  %v\nwant\n  %s", err, want)
	}
}

// Text and bytes have no length in a Parquet file, so each lands at the
// widest bounded type and carries the unknown_string_length warning.
func TestParquetTextAndBytesCarryTheUnknownLengthWarning(t *testing.T) {
	def, err := definition.FromParquetColumns([]source.Column{
		{Name: "id", Type: "INT64"}, {Name: "name", Type: "STRING"}, {Name: "kind", Type: "ENUM"}, {Name: "doc", Type: "JSON"},
		{Name: "photo", Type: "BYTE_ARRAY"}, {Name: "sum", Type: "FIXED_LEN_BYTE_ARRAY(32)"},
	})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, w := range def.Warnings {
		if w.Code != engine.WarnUnknownStringLength || w.Column == nil {
			t.Errorf("a warning %+v, want unknown_string_length on a column", w)
			continue
		}
		got = append(got, *w.Column)
	}
	if want := "name, kind, doc, photo"; strings.Join(got, ", ") != want {
		t.Errorf("the warning is on %s, want %s", strings.Join(got, ", "), want)
	}
	if want := "name is text whose length a Parquet file does not give, and lands as nvarchar(4000); declare its type under the pipeline's columns to give it its own"; def.Warnings[0].Message != want {
		t.Errorf("the warning reads\n  %s\nwant\n  %s", def.Warnings[0].Message, want)
	}
	if want := "photo is bytes whose length a Parquet file does not give, and lands as varbinary(8000); declare its type under the pipeline's columns to give it its own"; def.Warnings[3].Message != want {
		t.Errorf("the warning reads\n  %s\nwant\n  %s", def.Warnings[3].Message, want)
	}
}
