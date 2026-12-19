package ssas_test

import (
	"testing"

	"github.com/druarnfield/scoot/internal/ssas"
)

// Each literal form of the SSAS spec #123, section 11, in both languages.
// The expected text is the table's, written out.
func TestAChunkValueIsRenderedAsALiteralOfTheStatementsLanguage(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		statement string
		value     ssas.ChunkValue
		dax, mdx  string
	}{
		"text":           {"a <<chunk>> b", ssas.ChunkValue{Type: "text", Text: "North"}, `a "North" b`, `a "North" b`},
		"text, quoted":   {"<<chunk>>", ssas.ChunkValue{Type: "text", Text: `6" nail`}, `"6"" nail"`, `"6"" nail"`},
		"integer":        {"x = <<chunk>>", ssas.ChunkValue{Type: "integer", Text: "202601"}, "x = 202601", "x = 202601"},
		"integer, below": {"<<chunk>>", ssas.ChunkValue{Type: "integer", Text: "-7"}, "-7", "-7"},
		"date":           {"d = <<chunk>>", ssas.ChunkValue{Type: "date", Text: "2026-02-01"}, "d = DATE(2026,2,1)", `d = CDate("2026-02-01")`},
		"raw text":       {"[D].&[<<chunk:raw>>]", ssas.ChunkValue{Type: "text", Text: "a]b]"}, "[D].&[a]]b]]]", "[D].&[a]]b]]]"},
		"raw integer":    {"[D].&[<<chunk:raw>>]", ssas.ChunkValue{Type: "integer", Text: "2026"}, "[D].&[2026]", "[D].&[2026]"},
		"raw date":       {"[D].&[<<chunk:raw>>]", ssas.ChunkValue{Type: "date", Text: "2026-02-01"}, "[D].&[2026-02-01]", "[D].&[2026-02-01]"},
		"raw text keeps its quotes": {
			"&[<<chunk:raw>>]", ssas.ChunkValue{Type: "text", Text: `6" nail`}, `&[6" nail]`, `&[6" nail]`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := ssas.Render(tc.statement, "dax", tc.value); got != tc.dax {
				t.Errorf("DAX: got %q, want %q", got, tc.dax)
			}
			if got := ssas.Render(tc.statement, "mdx", tc.value); got != tc.mdx {
				t.Errorf("MDX: got %q, want %q", got, tc.mdx)
			}
		})
	}
}

// The value goes in at the placeholder and nowhere else: every placeholder
// of either form is filled, the rest of the statement is as written, and a
// value that itself reads as a placeholder is not filled in turn.
func TestAChunkValueGoesInAtThePlaceholderAndNowhereElse(t *testing.T) {
	t.Parallel()
	statement := "EVALUATE FILTER(T, T[k] = <<chunk>> || T[n] = \"<chunk>\" && <<chunks>>) -- <<chunk:raw>> << chunk >> <<chunk>>"
	value := ssas.ChunkValue{Type: "text", Text: "<<chunk:raw>><<chunk>>"}
	want := "EVALUATE FILTER(T, T[k] = \"<<chunk:raw>><<chunk>>\" || T[n] = \"<chunk>\" && <<chunks>>) -- <<chunk:raw>><<chunk>> << chunk >> \"<<chunk:raw>><<chunk>>\""
	if got := ssas.Render(statement, "dax", value); got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	const plain = "EVALUATE T"
	if got := ssas.Render(plain, "mdx", value); got != plain {
		t.Errorf("a statement with no placeholder: got %q", got)
	}
}
