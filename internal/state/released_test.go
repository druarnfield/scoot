package state_test

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/state"
)

// releasedMigrations is the SHA-256 of each closed migration, the first
// first: its statements, joined as migrationSum joins them. A migration is
// added here when it is complete, before the first release that holds it
// (docs/maintainers/releasing.md, "Closing a migration"), and a line here is
// never changed.
var releasedMigrations = []string{
	// 1: v0.1.0.
	"ed1094df2c457bdad3f9de9ca5f47b005cbc59e8ae49eaa97d1f79f0e88791ce",
	// 2: the first release after v0.1.0.
	"82779b5106d5ecfe265bfa50a8300d4b27eeb337e25f543073fd9b6367e39ec1",
	// 3: the first release with merge.
	"3864351b32a7dd8f58cb84e902a288caab36bec2045b4e73f7f1a5377011baea",
	// 4: the first release with sweep.
	"96c8b381f0a49be2084333b70778cc86536d79e1ceb02aee875358c47d0ccb44",
	// 5: the first release with file sources.
	"c1b40d87af63c6d658646ad57acf7c2cebcd26533c0b2faf9c104fcb9f8fca11",
}

func migrationSum(statements []string) string {
	sum := sha256.Sum256([]byte(strings.Join(statements, "\nGO\n")))
	return hex.EncodeToString(sum[:])
}

// A released migration is never edited: some database may have applied it
// as it was, and would never see the change. A change is a new migration.
func TestAReleasedMigrationIsNeverEdited(t *testing.T) {
	t.Parallel()
	if len(state.Migrations) < len(releasedMigrations) {
		t.Fatalf("there are %d migrations, and %d are closed: one was removed", len(state.Migrations), len(releasedMigrations))
	}
	for i, want := range releasedMigrations {
		if got := migrationSum(state.Migrations[i]); got != want {
			t.Errorf("migration %d was edited after it was closed: its checksum is\n%s, and it was closed as\n%s\nput it back, and make the change a new migration", i+1, got, want)
		}
	}
}
