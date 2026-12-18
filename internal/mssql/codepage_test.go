package mssql_test

import (
	"context"
	"slices"
	"testing"

	"github.com/druarnfield/scoot/internal/testdb"
)

// The step 1 spec, section 8 "The code-page test": the server is asked
// which code points of U+0000 to U+FFFF a collation's code page holds.
func TestCodePageAsksTheServerWhichCodePointsACollationHolds(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	ctx := context.Background()

	latin, err := f.Server().CodePage(ctx, "Latin1_General_CI_AS")
	if err != nil {
		t.Fatal(err)
	}
	for _, held := range []int{'A', '~', '\n', 0xE9, 0x20AC, 0x2122} {
		if !slices.Contains(latin, held) {
			t.Errorf("code page 1252 is said to lack U+%04X", held)
		}
	}
	// Ω is stored as O, Ł as L and a CJK character as ?: none is held.
	for _, lacked := range []int{0x3A9, 0x141, 0x4E2D, 0xD800, 0xFFFD} {
		if slices.Contains(latin, lacked) {
			t.Errorf("code page 1252 is said to hold U+%04X", lacked)
		}
	}
	if len(latin) < 200 || len(latin) > 300 {
		t.Errorf("code page 1252 is said to hold %d code points", len(latin))
	}

	greek, err := f.Server().CodePage(ctx, "Greek_CI_AS")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(greek, 0x3A9) || slices.Contains(greek, 0xE9) {
		t.Errorf("code page 1253 is said to lack Ω or to hold é")
	}

	if _, err := f.Server().CodePage(ctx, "No_Such_Collation"); err == nil {
		t.Error("a collation the server lacks gave no error")
	}
	if _, err := f.Server().CodePage(ctx, "x; DROP TABLE y"); err == nil {
		t.Error("a name that is not a collation's gave no error")
	}
}
