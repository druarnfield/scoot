package engine_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
)

// The lines of a made-up private key, the last too short to be redacted alone.
var keyLines = []string{
	"-----BEGIN MADE UP KEY-----",
	"bm90IGEga2V5LCBvbmx5IGEgZmlyc3QgbGluZQ",
	"it's a second line, with a quote",
	"ab==",
	"-----END MADE UP KEY-----",
}

func TestASecretOfManyLinesIsRedactedWholeAndLineByLine(t *testing.T) {
	for name, newline := range map[string]string{"unix": "\n", "windows": "\r\n"} {
		t.Run(name, func(t *testing.T) {
			key := strings.Join(keyLines, newline) + newline
			r := engine.NewRedactor(key)

			// The whole text is one secret, the short line in it included.
			if got := r.String("cannot parse " + key + "as a key"); got != "cannot parse ***as a key" {
				t.Errorf("the whole text: %q", got)
			}
			for _, line := range keyLines {
				want := "bad line *** in the key"
				if len(line) < engine.MinRedactedLength {
					want = "bad line " + line + " in the key"
				}
				if got := r.String("bad line " + line + " in the key"); got != want {
					t.Errorf("the line %q alone: %q, want %q", line, got, want)
				}
			}
			if got := r.String("in SQL: 'it''s a second line, with a quote'"); got != "in SQL: '***'" {
				t.Errorf("a line as a SQL literal: %q", got)
			}
			// As Go quotes it, the line breaks are no longer line breaks.
			quoted := r.String(fmt.Sprintf("cannot parse %q", key))
			for _, line := range keyLines {
				if len(line) >= engine.MinRedactedLength && strings.Contains(quoted, line) {
					t.Errorf("the quoted text shows the line %q: %s", line, quoted)
				}
			}
		})
	}
}

func TestALineOfASecretIsRedactedWithoutTheSpaceAroundIt(t *testing.T) {
	r := engine.NewRedactor("first-line\n    second-line  \n")
	if got := r.String("found second-line there"); got != "found *** there" {
		t.Errorf("got %q", got)
	}
	// The space of a secret of one line is part of it.
	r = engine.NewRedactor("  one-line  ")
	if got := r.String("[  one-line  ] and [one-line]"); got != "[***] and [one-line]" {
		t.Errorf("one line: %q", got)
	}
}
