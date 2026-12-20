package duck_test

// PROTOTYPE (#163): throwaway. Prints what the embedded DuckDB says of
// itself, on whatever platform the test runs.

import (
	"database/sql"
	"testing"

	_ "github.com/duckdb/duckdb-go/v2"
)

func TestPrototypePlatform(t *testing.T) {
	db, err := sql.Open("duckdb", "")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, q := range []string{
		"PRAGMA platform",
		"SELECT version()",
		"SELECT current_setting('extension_directory')",
		"SELECT current_setting('temp_directory')",
		"SELECT string_agg(extension_name, ',' ORDER BY extension_name) FROM duckdb_extensions() WHERE loaded",
	} {
		var v sql.NullString
		if err := db.QueryRow(q).Scan(&v); err != nil {
			t.Errorf("%s: %v", q, err)
			continue
		}
		t.Logf("%s => %q", q, v.String)
	}
}
