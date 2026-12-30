package local_test

// Parquet files Spark wrote, loaded (issue #434; file sources spec #394,
// section 9, ADR 0025). The files are committed beside the reader's tests,
// with the script that wrote them; the reader's own test reads every one.

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/druarnfield/scoot/internal/testdb"
)

// putSpark copies a file Spark wrote into the root, as in/orders.parquet.
func (s share) putSpark(t *testing.T, name string) {
	t.Helper()
	content, err := os.ReadFile(filepath.Join("..", "..", "fileread", "testdata", "spark-parquet", name))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(s.root, "in"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.root, "in", "orders.parquet"), content, 0o644); err != nil {
		t.Fatal(err)
	}
}

// One TIMESTAMP column of Spark's lands under two types: as datetime2(6)
// from the INT96 Spark writes unless told otherwise, and as datetimeoffset(6)
// from microseconds. Both hold the UTC time.
func TestAParquetFileSparkWroteLoadsUnderTheTypesOfTheTypeTable(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		file, lands string
		at          [3]string
	}{
		{"defaults.parquet", "datetime2(6)", [3]string{"2026-03-04 05:06:07.123456", "1969-12-31 23:59:59.999999", "9999-12-31 23:59:59.999999"}},
		{"timestamp-micros.parquet", "datetimeoffset(6)", [3]string{"2026-03-04 05:06:07.123456 +00:00", "1969-12-31 23:59:59.999999 +00:00", "9999-12-31 23:59:59.999999 +00:00"}},
	} {
		t.Run(c.file, func(t *testing.T) {
			t.Parallel()
			s := newParquetDrop(t, testdb.New(t), "in/orders.parquet", "full", "")
			s.putSpark(t, c.file)
			loaded(t, first(s.run(t)))
			sameLines(t, "the target's columns are", s.targetColumns(t), []string{
				"n int NULL", "flag bit NULL", "i8 smallint NULL", "i16 smallint NULL", "i32 int NULL", "i64 bigint NULL", "f32 real NULL", "f64 float NULL",
				"small decimal(9,2) NULL", "middle decimal(18,4) NULL", "wide decimal(38,10) NULL", "day date NULL",
				"at " + c.lands + " NULL", "at_local datetime2(6) NULL", "name nvarchar(4000) NULL", "photo varbinary(8000) NULL",
				"nothing nvarchar(4000) NULL", "never " + c.lands + " NULL",
			})
			// Style 3 writes a float with every digit it needs to be told
			// from any other.
			text := func(c string) string { return "CONVERT(nvarchar(100), " + c + ")" }
			sameLines(t, "the target holds", s.targetRows(t, "n", text("n"), text("flag"), text("i8"), text("i16"), text("i32"), text("i64"),
				"CONVERT(nvarchar(100), f32, 3)", "CONVERT(nvarchar(100), f64, 3)", text("small"), text("middle"), text("wide"), "CONVERT(nvarchar(100), day, 23)",
				"CONVERT(nvarchar(100), at, 121)", "CONVERT(nvarchar(100), at_local, 121)", "name", "CONVERT(nvarchar(100), photo, 1)", "nothing", text("never")), []string{
				"1 | 1 | -8 | -16 | -32 | -64 | 1.2500000000000000e+000 | 1.1250000000000000e+000 | 1234567.89 | 12345678.1234 | 1234567890123456789012345678.0123456789 | 2026-03-04 | " +
					c.at[0] + " | 2026-03-04 05:06:07.123456 | héllo | 0x0001 | NULL | NULL",
				"2 | 0 | -128 | -32768 | -2147483648 | -9223372036854775808 | -5.0000000000000000e-001 | -1.5000000000000000e+000 | -9999999.99 | -99999999999999.9999 | -9999999999999999999999999999.9999999999 | 1969-12-31 | " +
					c.at[1] + " | 1969-12-31 23:59:59.999999 |  | 0x | NULL | NULL",
				"3 | 1 | 127 | 32767 | 2147483647 | 9223372036854775807 | 1.6777216000000000e+007 | 9.0071992547409920e+015 | 9999999.99 | 99999999999999.9999 | 9999999999999999999999999999.9999999999 | 9999-12-31 | " +
					c.at[2] + " | 9999-12-31 23:59:59.999999 | 日本語 | 0xFF | NULL | NULL",
				"4 | NULL | NULL | NULL | NULL | NULL | NULL | NULL | NULL | NULL | NULL | NULL | NULL | NULL | NULL | NULL | NULL | NULL",
			})
		})
	}
}
