package sqltext_test

import (
	"testing"

	"github.com/druarnfield/scoot/internal/sqltext"
)

func TestEachQuoteDoublesItsOwnClosingCharacter(t *testing.T) {
	cases := []struct{ name, got, want string }{
		{"a bracketed name", sqltext.Bracket("a]b"), "[a]]b]"},
		{"a Unicode literal", sqltext.NString("it's"), "N'it''s'"},
		{"a literal", sqltext.String("it's"), "'it''s'"},
		{"a DuckDB name", sqltext.DuckName(`a"b`), `"a""b"`},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("%s: %s, want %s", c.name, c.got, c.want)
		}
	}
}

func TestAPlainNameIsLowerCaseLettersDigitsAndUnderscores(t *testing.T) {
	for name, want := range map[string]bool{"src_0": true, "mssql": true, "": false, "a b": false, "a;b": false, "A": false, "a'": false} {
		if got := sqltext.PlainName(name); got != want {
			t.Errorf("PlainName(%q) = %t, want %t", name, got, want)
		}
	}
}
