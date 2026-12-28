package fileread_test

// encoding: windows-1252 (the fix pass of spec #394, entry 2 of the owner's
// rulings): what Excel on Windows saves a CSV file in. It is Latin-1 with
// the euro sign, the curly quotes and the long dashes where Latin-1 has
// control characters; latin-1 stays strict.

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/fileread"
)

func TestACSVFileInWindows1252IsReadWithItsEuroSignsAndCurlyQuotes(t *testing.T) {
	db := duckDB(t)
	two := columns("a nvarchar(40)", "b nvarchar(40)")
	keys := fileread.CSVKeys{Encoding: "windows-1252"}
	// Bytes as Excel writes them: 0x80 the euro sign, 0x93 and 0x94 curly
	// quotes, 0x96 an en dash, 0x92 a curly apostrophe, 0xe9 é as in Latin-1.
	got, err := readOne(t, db, "prices.csv", "a,b\n\x80 12,50,\x93caf\xe9\x94 \x96 the buyer\x92s\n", fileread.CSVKeys{Encoding: "windows-1252", Delimiter: ";"}, columns("a,b nvarchar(80)")...)
	if want := []string{`"€ 12,50,“café” – the buyer’s"`}; err != nil || strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("read %q (%v), want %q", got, err, want)
	}
	// Every byte from 0x80 to 0x9f that Windows-1252 gives a character.
	const all = "\x80\x82\x83\x84\x85\x86\x87\x88\x89\x8a\x8b\x8c\x8e\x91\x92\x93\x94\x95\x96\x97\x98\x99\x9a\x9b\x9c\x9e\x9f"
	got, err = readOne(t, db, "prices.csv", "a,b\n"+all+",\xa3\xff\n", keys, two...)
	if want := `"€‚ƒ„…†‡ˆ‰Š‹ŒŽ‘’“”•–—˜™š›œžŸ" | "£ÿ"`; err != nil || len(got) != 1 || got[0] != want {
		t.Errorf("read %q (%v), want %s", got, err, want)
	}
	// A file long enough to cross the reader's buffers, every character of
	// it three bytes of UTF-8.
	long := strings.Repeat("\x80", 300_000)
	got, err = readOne(t, db, "prices.csv", "a,b\n"+long+",x\n", keys, columns("a nvarchar(max)", "b nvarchar(40)")...)
	if want := `"` + strings.Repeat("€", 300_000) + `" | "x"`; err != nil || len(got) != 1 || got[0] != want {
		t.Errorf("a long value of euro signs: %d rows (%v), and not the value written", len(got), err)
	}
	// The five bytes it gives none are refused, by name.
	for _, b := range []string{"\x81", "\x8d", "\x8f", "\x90", "\x9d"} {
		_, err := readOne(t, db, "prices.csv", "a,b\n1,2\n3,"+b+"\n", keys, two...)
		want := "the data file prices.csv could not be read: record 2 holds the byte 0x" + strings.ToLower(strings.ToUpper(hex(b[0]))) + ", which is no character in Windows-1252"
		if err == nil || !strings.HasPrefix(err.Error(), want) {
			t.Errorf("the byte %q: %v\nwant %s", b, err, want)
		}
	}
}

func hex(b byte) string {
	const digits = "0123456789abcdef"
	return string([]byte{digits[b>>4], digits[b&15]})
}

// latin-1 is as strict as it was, and now says which encoding has the byte.
func TestLatin1StillRefusesTheBytesOnlyWindows1252Has(t *testing.T) {
	db := duckDB(t)
	_, err := readOne(t, db, "prices.csv", "a,b\n1,\x805\n", fileread.CSVKeys{Encoding: "latin-1"}, columns("a nvarchar(20)", "b nvarchar(20)")...)
	want := "the data file prices.csv could not be read: record 1 holds the byte 0x80, which is no character in Latin-1: where the file is Windows-1252, as Excel on Windows saves one, declare encoding: windows-1252"
	if err == nil || err.Error() != want {
		t.Errorf("got  %v\nwant %s", err, want)
	}
}
