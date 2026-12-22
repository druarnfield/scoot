package testdb

import (
	"context"
	"database/sql"
	"testing"

	_ "github.com/duckdb/duckdb-go/v2" // the DuckDB a yardstick's extension is loaded into

	"github.com/druarnfield/scoot/internal/sqltext"
)

// Yardstick opens a DuckDB of the test's own with a community extension
// installed and loaded: what a floor is measured beside (Go drivers spec
// #209, "The floors and how each is measured"). It is not scoot's DuckDB,
// which loads none. The extension is fetched from the community repository
// into a directory of the test's, so it needs the network, and nothing but
// a measurement that is started by hand calls it. It returns the version
// DuckDB reports for the extension.
func Yardstick(t *testing.T, extension string) (*sql.DB, string) {
	t.Helper()
	if !sqltext.PlainName(extension) {
		t.Fatalf("%q is not an extension name", extension)
	}
	ctx := context.Background()
	db, err := sql.Open("duckdb", "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	for _, statement := range []string{
		"SET extension_directory = " + sqltext.String(t.TempDir()),
		"INSTALL " + extension + " FROM community",
		"LOAD " + extension,
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("install the extension to measure against: %s: %v", statement, err)
		}
	}
	var version string
	if err := db.QueryRowContext(ctx, "SELECT extension_version FROM duckdb_extensions() WHERE loaded AND extension_name = ?", extension).Scan(&version); err != nil {
		t.Fatalf("DuckDB reports no version for %s: %v", extension, err)
	}
	return db, version
}
