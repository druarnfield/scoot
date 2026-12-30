package fileread_test

// Parquet files Spark wrote (issue #434; file sources spec #394, section 9,
// ADR 0025). testdata/spark-parquet holds them with the script that wrote
// them, and its README says the version and the settings. Every other
// Parquet file of the tests is DuckDB's own. The values expected here are
// written out from the script's by hand.

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/fileread"
)

// sparkFile is one of the files Spark wrote.
func sparkFile(t testing.TB, name string) fileread.DataFile {
	t.Helper()
	path := filepath.Join("testdata", "spark-parquet", name)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return fileread.DataFile{Name: name, Path: path, Size: info.Size()}
}

// sparkRead is a file Spark wrote and what a read of it must give.
type sparkRead struct {
	file string
	// stated are the file's columns, each with the type its footer states.
	stated []string
	// lacks are the columns no read can load, left out of this one.
	lacks []string
	// holds are the staged table's columns with their DuckDB types, and its
	// rows. A timestamp adjusted to UTC is shown in Perth's time, 8 hours on.
	holds []string
}

// everydayReads are the reads of the files that hold the same rows under
// other settings of Spark. Only the TIMESTAMP column, named at, differs.
func everydayReads() []sparkRead {
	read := func(file, stated, staged string, at ...string) sparkRead {
		return sparkRead{file: file,
			stated: []string{"n INT32", "flag BOOLEAN", "i8 INT8", "i16 INT16", "i32 INT32", "i64 INT64", "f32 FLOAT", "f64 DOUBLE",
				"small DECIMAL(9,2)", "middle DECIMAL(18,4)", "wide DECIMAL(38,10)", "day DATE", "at " + stated, "at_local TIMESTAMP(MICROS)",
				"name STRING", "photo BYTE_ARRAY", "nothing STRING", "never " + stated},
			holds: []string{
				"n INTEGER, flag BOOLEAN, i8 SMALLINT, i16 SMALLINT, i32 INTEGER, i64 BIGINT, f32 FLOAT, f64 DOUBLE, " +
					"small DECIMAL(9,2), middle DECIMAL(18,4), wide DECIMAL(38,10), day DATE, at " + staged + ", at_local TIMESTAMP, " +
					"name VARCHAR, photo BLOB, nothing VARCHAR, never " + staged,
				`1 | true | -8 | -16 | -32 | -64 | 1.25 | 1.125 | 1234567.89 | 12345678.1234 | 1234567890123456789012345678.0123456789 | ` +
					`2026-03-04 | ` + at[0] + ` | 2026-03-04 05:06:07.123456 | "héllo" | \x00\x01 | NULL | NULL`,
				`2 | false | -128 | -32768 | -2147483648 | -9223372036854775808 | -0.5 | -1.5 | -9999999.99 | -99999999999999.9999 | -9999999999999999999999999999.9999999999 | ` +
					`1969-12-31 | ` + at[1] + ` | 1969-12-31 23:59:59.999999 | "" |  | NULL | NULL`,
				`3 | true | 127 | 32767 | 2147483647 | 9223372036854775807 | 16777216.0 | 9007199254740992.0 | 9999999.99 | 99999999999999.9999 | 9999999999999999999999999999.9999999999 | ` +
					`9999-12-31 | ` + at[2] + ` | 9999-12-31 23:59:59.999999 | "日本語" | \xFF | NULL | NULL`,
				"4 | " + strings.TrimSuffix(strings.Repeat("NULL | ", 17), " | "),
			}}
	}
	const zoned = "TIMESTAMP WITH TIME ZONE"
	// An INT96 holds the UTC time and does not say that it is one.
	utc := []string{"2026-03-04 05:06:07.123456", "1969-12-31 23:59:59.999999", "9999-12-31 23:59:59.999999"}
	return []sparkRead{
		read("defaults.parquet", "INT96", "TIMESTAMP", utc...),
		read("legacy-format.parquet", "INT96", "TIMESTAMP", utc...),
		read("timestamp-micros.parquet", "TIMESTAMP(MICROS,UTC)", zoned,
			"2026-03-04 13:06:07.123456+08", "1970-01-01 07:59:59.999999+08", "10000-01-01 07:59:59.999999+08"),
		// Spark itself cuts the value to the millisecond, toward the past.
		read("timestamp-millis.parquet", "TIMESTAMP(MILLIS,UTC)", zoned,
			"2026-03-04 13:06:07.123+08", "1970-01-01 07:59:59.999+08", "10000-01-01 07:59:59.999+08"),
	}
}

// A column that is NULL in every row and was never given a type, as SELECT
// NULL AS void makes, states that it has none: it is refused as any type
// with no SQL Server type is.
func TestAColumnSparkNeverGaveATypeIsRefused(t *testing.T) {
	t.Parallel()
	_, err := readParquet(t, untyped("n", "void"), sparkFile(t, "no-type-of-its-own.parquet"))
	want := "the data file no-type-of-its-own.parquet has the column void as NULL, a type with no SQL Server type: leave void out of the pipeline's columns"
	if err == nil || err.Error() != want {
		t.Errorf("got\n  %v\nwant\n  %s", err, want)
	}
}

// Files Spark wrote under both forms of a timestamp state two types for one
// column, so a file set that holds both differs. Under one declared type both
// give the same time.
func TestSparksTwoFormsOfATimestampDifferUntilATypeIsDeclared(t *testing.T) {
	t.Parallel()
	files := []fileread.DataFile{sparkFile(t, "defaults.parquet"), sparkFile(t, "timestamp-micros.parquet")}
	var set []fileread.Footer
	for _, file := range files {
		footer, err := fileread.ReadFooter(t.Context(), duckDB(t), file)
		if err != nil {
			t.Fatal(err)
		}
		set = append(set, footer)
	}
	if got, want := compared(untyped("n", "at"), set), "at: defaults.parquet has INT96, timestamp-micros.parquet has TIMESTAMP(MICROS,UTC)"; got != want {
		t.Errorf("the files compare as\n  %s\nwant\n  %s", got, want)
	}
	declared := columns("n int", "at datetime2(6)")
	if got, want := compared(declared, set), "n INT32, at INT96"; got != want {
		t.Errorf("with a type declared the files compare as\n  %s\nwant\n  %s", got, want)
	}
	got, err := readParquet(t, declared, files...)
	if err != nil {
		t.Fatal(err)
	}
	rows := []string{"1 | 2026-03-04 05:06:07.123456", "2 | 1969-12-31 23:59:59.999999", "3 | 9999-12-31 23:59:59.999999", "4 | NULL"}
	sameList(t, "the table holds", got, slices.Concat([]string{"n INTEGER, at TIMESTAMP"}, rows, rows))
}

// Spark stores a decimal as a whole number where it fits one, and as bytes
// of a fixed length in the older form. Both state one type, so what is
// stored is looked at here: the files are of the two forms they are kept for.
func TestTheSparkFilesHoldBothFormsOfADecimal(t *testing.T) {
	t.Parallel()
	db := duckDB(t)
	for file, want := range map[string]string{
		"defaults.parquet":      "small INT32, middle INT64, wide FIXED_LEN_BYTE_ARRAY",
		"legacy-format.parquet": "small FIXED_LEN_BYTE_ARRAY, middle FIXED_LEN_BYTE_ARRAY, wide FIXED_LEN_BYTE_ARRAY",
	} {
		var got string
		if err := db.QueryRowContext(t.Context(), "SELECT string_agg(name || ' ' || type, ', ') FROM parquet_schema(?) WHERE converted_type = 'DECIMAL'",
			sparkFile(t, file).Path).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%s stores %s, want %s", file, got, want)
		}
	}
}

func TestAParquetFileSparkWroteIsReadAsTheScriptWroteIt(t *testing.T) {
	t.Parallel()
	reads := append(everydayReads(),
		sparkRead{file: "behind-a-setting.parquet",
			stated: []string{"n INT32", "at_time TIME(MICROS)", "at_time_ns TIME(NANOS)", "at_ns TIMESTAMP(NANOS)", "at_utc_ns TIMESTAMP(NANOS,UTC)"},
			holds: []string{"n INTEGER, at_time TIME, at_time_ns TIME_NS, at_ns TIMESTAMP_NS, at_utc_ns TIMESTAMPTZ_NS",
				"1 | 05:06:07.123456 | 05:06:07.123456789 | 2026-03-04 05:06:07.123456789 | 2026-03-04 13:06:07.123456789+08",
				"2 | 23:59:59.999999 | 23:59:59.999999999 | 1969-12-31 23:59:59.999999999 | 1970-01-01 07:59:59.999999999+08",
				"3 | NULL | NULL | NULL | NULL"}},
		// An interval is a bare number in Spark's file: microseconds, or
		// months. A column never given a type states that it has none.
		sparkRead{file: "no-type-of-its-own.parquet",
			stated: []string{"n INT32", "void NULL", "span INT64", "months INT32"},
			lacks:  []string{"void"},
			holds:  []string{"n INTEGER, span BIGINT, months INTEGER", "1 | 93784500000 | 27", "2 | NULL | NULL"}},
	)
	for _, want := range reads {
		t.Run(want.file, func(t *testing.T) {
			t.Parallel()
			file := sparkFile(t, want.file)
			sameList(t, "the footer states", stated(t, file), want.stated)
			var names []string
			for _, column := range want.stated {
				if name, _, _ := strings.Cut(column, " "); !slices.Contains(want.lacks, name) {
					names = append(names, name)
				}
			}
			got, err := readParquet(t, untyped(names...), file)
			if err != nil {
				t.Fatal(err)
			}
			sameList(t, "the table holds", got, want.holds)
		})
	}
	// No file is there that no case reads.
	found, err := filepath.Glob(filepath.Join("testdata", "spark-parquet", "*.parquet"))
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != len(reads) {
		t.Errorf("the folder has %d Parquet files and the test reads %d", len(found), len(reads))
	}
}
