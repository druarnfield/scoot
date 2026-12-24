package state_test

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/state"
)

// releasedMigrations is the SHA-256 of each released migration, the first
// first: its statements, joined as migrationSum joins them. A migration is
// added here once the first release that holds it is published
// (docs/maintainers/releasing.md, "Saving a release's records"), and a line
// here is never changed.
var releasedMigrations = []string{
	// 1: v0.1.0.
	"ed1094df2c457bdad3f9de9ca5f47b005cbc59e8ae49eaa97d1f79f0e88791ce",
}

func migrationSum(statements []string) string {
	sum := sha256.Sum256([]byte(strings.Join(statements, "\nGO\n")))
	return hex.EncodeToString(sum[:])
}

// A released migration is never edited: some database has already applied it
// as it was, and would never see the change. A change is a new migration.
func TestAReleasedMigrationIsNeverEdited(t *testing.T) {
	t.Parallel()
	if len(state.Migrations) < len(releasedMigrations) {
		t.Fatalf("there are %d migrations, and %d are released: one was removed", len(state.Migrations), len(releasedMigrations))
	}
	for i, want := range releasedMigrations {
		if got := migrationSum(state.Migrations[i]); got != want {
			t.Errorf("migration %d was edited after its release: its checksum is\n%s, and it was released as\n%s\nput it back, and make the change a new migration", i+1, got, want)
		}
	}
}
