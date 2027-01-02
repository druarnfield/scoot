package main

import (
	"strings"
	"testing"
)

// The headroom and the split of a read under binary (#597): the floor's
// statements beside a playback of the binary reply.

// besideItsBinaryPlayback is a line of the headroom under binary over the
// ten rows of grid.
var besideItsBinaryPlayback = line{statement: grid.statement, how: withBinaryPlayback, arms: besideBinaryPlayback, rounds: 3, headroom: true}

// inBinary answers a line of the headroom as playingBack does, with the
// reply heard as compressed binary XML where the read asked for binary, and
// the rows read in the part of the binary tokens and not in XML's.
func inBinary(f *playingBack) reader {
	return func(l line, a arm, digest bool) (reading, error) {
		r, err := f.read(l, a, digest)
		if a.asks != asksBinary {
			return r, err
		}
		if r.Below != nil {
			r.Below.Type = "application/sx+xpress"
		}
		if r.Split != nil {
			parts := map[string]int64{}
			for name, n := range r.Split.Parts {
				parts[name] = n
			}
			parts["tokens"], parts["xml"] = parts["xml"]-1, 1
			r.Split.Parts = parts
		}
		return r, err
	}
}

// A statement beside its binary playback is a line of its own in the
// summary, told from the text one by its name, and its split has the part
// of the binary tokens.
func TestTheHeadroomAndTheSplitAreReportedUnderBinaryToo(t *testing.T) {
	text, err := floor([]line{besideItsPlayback, besideItsBinaryPlayback}, inBinary(&playingBack{}), "A Processor 9000", &strings.Builder{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"| statement | read from | whole, middle | waiting for bytes | unsealing | decompression | XML | binary tokens | values | batches | waiting for DuckDB | the rest | samples |",
		"**binary tokens**",
		"| dense | 10 | 8.00 s | 1 | 2.00 s | 5 | 4.00 (4.00 to 4.00) |",
		"| dense, binary | 10 | 8.00 s | 1 | 2.00 s | 5 | 4.00 (4.00 to 4.00) |",
		"| dense | the server | 8.80 s | 50.0% | 5.0% | 10.0% | 20.0% | 0.0% | 6.0% | 4.0% | 3.0% | 2.0% | 300 |",
		"| dense, binary | the server | 8.80 s | 50.0% | 5.0% | 10.0% | 1.0% | 19.0% | 6.0% | 4.0% | 3.0% | 2.0% | 300 |",
		"| dense, binary | the playback | 2.20 s | 4.0% | 10.0% | 20.0% | 1.0% | 39.0% | 12.0% | 8.0% | 4.0% | 2.0% | 300 |",
		"| dense, binary | the server | 63.2% | 26.3% | 10.5% |",
		"- dense, binary: the reply is 52000000 bytes below the seal, in 7200 frames and 7200 DIME records, of the type application/sx+xpress",
		"- dense: the reply is 52000000 bytes below the seal, in 7200 frames and 7200 DIME records, of the type application/xml+xpress",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the summary does not contain %q:\n%s", want, text)
		}
	}
}

// A line under binary whose reply came as text is not reported as binary's:
// the build that measures hears the reply's TYPE below the seal.
func TestALineUnderBinaryFailsWhenItsReplyCameAsText(t *testing.T) {
	text, err := floor([]line{besideItsBinaryPlayback}, (&playingBack{}).read, "A Processor 9000", &strings.Builder{})
	if err == nil || !strings.Contains(err.Error(), "this build, measuring asked for binary, and the reply came as application/xml+xpress, not application/sx+xpress") {
		t.Errorf("the job's error is %v", err)
	}
	if !strings.Contains(text, "**failed**") {
		t.Errorf("the summary does not say that the line failed:\n%s", text)
	}
	// A line that names no response encoding is held to no TYPE.
	if _, err := floor([]line{besideItsPlayback}, inBinary(&playingBack{}), "A Processor 9000", &strings.Builder{}); err != nil {
		t.Errorf("a line on the default path: %v", err)
	}
}

// The two lines of one statement each keep a recording of their own, so
// that the playback of one is never the other's reply.
func TestTheBinaryReplyIsRecordedApartFromTheTextOne(t *testing.T) {
	kept := &recordings{folder: "builds"}
	text, binary := kept.file(besideItsPlayback), kept.file(besideItsBinaryPlayback)
	if text == binary || !strings.HasSuffix(binary, "-binary") || strings.ContainsAny(binary, " ,") {
		t.Errorf("the recordings are kept in %q and %q", text, binary)
	}
	empty := besideItsBinaryPlayback
	empty.name = "mostly empty"
	if got := kept.file(empty); got == binary {
		t.Errorf("two statements are recorded in %q", got)
	}
}
