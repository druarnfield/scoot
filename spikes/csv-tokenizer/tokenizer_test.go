package csvtokenizer

import (
	"errors"
	"strings"
	"testing"
)

// fieldsOf tokenizes every record of text and writes each field in
// brackets, a field that is not there as <null>, with | between records.
func fieldsOf(t *testing.T, text string) string {
	t.Helper()
	var r record
	var out []string
	buf := []byte(text)
	for at := 0; at < len(buf); {
		next, err := r.read(buf, at, true)
		if err != nil {
			return "error: " + err.Error()
		}
		var record strings.Builder
		for _, f := range r.fields {
			if f.null() {
				record.WriteString("<null>")
				continue
			}
			record.WriteString("[" + string(r.value(buf, f)) + "]")
		}
		out = append(out, record.String())
		at = next
	}
	return strings.Join(out, "|")
}

func TestARecordIsTokenized(t *testing.T) {
	for _, c := range []struct{ text, want string }{
		{"a,b,c\n", "[a][b][c]"},
		{"a,b\r\nc,d\r\n", "[a][b]|[c][d]"},
		{"a,b\nc,d", "[a][b]|[c][d]"},
		{"a,,\"\"\n", "[a]<null>[]"},
		{"\"a,b\",\"c\nd\"\n", "[a,b][c\nd]"},
		{"\"say \"\"hi\"\"\",\"\"\"\"\n", `[say "hi"]["]`},
		{"5\" nail,a\"b\"\n", `[5" nail][a"b"]`},
		{"a,\n", "[a]<null>"},
		{"a,", "[a]<null>"},
		{"\n", "<null>"},
		{"\"a\"b\n", "error: " + errAfterQuote.Error()},
		{"\"a\n", "error: " + errOpenQuote.Error()},
		{"a\rb\n", "error: " + errLoneReturn.Error()},
	} {
		if got := fieldsOf(t, c.text); got != c.want {
			t.Errorf("%q: got %s, want %s", c.text, got, c.want)
		}
	}
}

// A record cut short asks for more bytes at every cut, and never reads a
// part of it as the whole.
func TestARecordCutShortAsksForMore(t *testing.T) {
	text := []byte("ab,\"c\"\"d\ne\",\"f\"\r\nnext")
	var r record
	for cut := 1; cut < len(text)-4; cut++ {
		if _, err := r.read(text[:cut], 0, false); !errors.Is(err, errMore) {
			t.Errorf("cut at %d: %v", cut, err)
		}
	}
	next, err := r.read(text, 0, false)
	if err != nil || string(text[next:]) != "next" {
		t.Errorf("the whole record: next %d, %v", next, err)
	}
}

// Wherever a file is cut, the state found for the cut by following the
// quotes of what is before it leads to the same record starts as reading
// the file from its first byte.
func TestARangeStartsWhereTheFileSaysItDoes(t *testing.T) {
	text := []byte("1,\"a\nb\",c\n2,5\" nail,\"\"\"\n\"\"x\"\n3,\"\",d\"\n4,\"e\"\"\",\"\n\n\"\n5,f,g\n")
	var starts []int
	var r record
	for at := 0; at < len(text); {
		starts = append(starts, at)
		next, err := r.read(text, at, true)
		if err != nil {
			t.Fatal(err)
		}
		at = next
	}
	for cut := 1; cut < len(text); cut++ {
		want := len(text)
		for _, s := range starts {
			if s > cut {
				want = s
				break
			}
		}
		s := after(text[:cut], 0, unquoted)
		if got := firstRecord(text, cut, s); got != want {
			t.Errorf("cut at %d, state %d: the next record starts at %d, not %d", cut, s, want, got)
		}
		// And by way of a cut before it, as the ranges are gone through.
		for mid := 1; mid < cut; mid++ {
			if via := after(text[:cut], mid, after(text[:mid], 0, unquoted)); via != s {
				t.Errorf("cut at %d by way of %d: state %d, not %d", cut, mid, via, s)
			}
		}
	}
}
