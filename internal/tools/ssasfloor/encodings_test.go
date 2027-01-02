package main

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// The floor's job under each value of the key response_encoding (#597; the
// SSAS reader spec, section 11).

// underEach is a line under each response encoding over the ten rows of grid.
var underEach = line{statement: grid.statement, how: underEachEncoding, arms: underEachValue, rounds: 3, encodings: true}

// encoded answers a line under each response encoding: 0.3.2 in 10 s with
// 8 s of the server's CPU, text in 7 s with 6 s, binary in 4 s with 2 s.
// The times of the rounds differ by a tenth of those, so that a least and a
// most are told from the middle.
type encoded struct {
	digests map[string]string // by arm; "same" where none is given
	asked   []string
}

func (f *encoded) read(_ line, a arm, digest bool) (reading, error) {
	n := 0
	for _, was := range f.asked {
		if strings.HasPrefix(was, a.name+" ") {
			n++
		}
	}
	f.asked = append(f.asked, fmt.Sprintf("%s %d", a.name, n))
	seconds, cpu := 10.0, 8.0
	switch a.asks {
	case "text":
		seconds, cpu = 7, 6
	case "binary":
		seconds, cpu = 4, 2
	}
	if a == thisBuild {
		seconds, cpu = 7, 6
	}
	if a == driver {
		seconds, cpu = 8, 5
	}
	// Rounds 1, 2 and 3 of an arm that asks: the figure, a tenth less, a
	// tenth more.
	if a.asks != "" && !digest {
		by := []float64{1, 0.9, 1.1}[(n-1)%3]
		seconds, cpu = seconds*by, cpu*by
	}
	r := reading{Rows: 10, Columns: 5, Seconds: seconds, ServerCPU: cpu, PeakMemory: 100 << 20, Commit: "c0ffee", DuckDB: "v9"}
	if digest && !a.drops {
		r.Digest = "same"
		if d := f.digests[a.name]; d != "" {
			r.Digest = d
		}
	}
	return r, nil
}

// An arm under a value of the key has its read asked for it, and an arm of
// the default path, or of the release, has its read asked for nothing.
func TestAnArmUnderAResponseEncodingAsksItsReadForIt(t *testing.T) {
	at := server{host: "localhost", port: "2383"}
	for a, want := range map[arm]string{underBinary: "binary", underText: "text", thisBuild: "", released: ""} {
		args := command(context.Background(), "builds", at, underEach, a, true).Args
		i := slices.Index(args, "-response-encoding")
		switch {
		case want == "" && i >= 0:
			t.Errorf("%s: its read is asked for a response encoding: %q", a.name, args)
		case want != "" && (i < 0 || i+1 >= len(args) || args[i+1] != want):
			t.Errorf("%s: its read is not asked for %s: %q", a.name, want, args)
		}
	}
	if underBinary.program != thisBuild.program || underText.program != thisBuild.program {
		t.Error("the arms under a response encoding are not the build the ratio is of")
	}
}

// Each of the floor's four statements has its line under each value of the
// key, three counted rounds against 0.3.2, in the job of the floor's own
// statements, after the four and before any line beside a playback.
func TestTheLinesUnderEachResponseEncoding(t *testing.T) {
	var got []string
	for _, l := range lines {
		if !l.encodings {
			continue
		}
		if l.reported || l.headroom || l.rounds != 3 || !slices.Equal(l.arms, []arm{released, underText, underBinary}) {
			t.Errorf("%s, %s: %d rounds of %v", l.mode, l.title(), l.rounds, l.arms)
		}
		got = append(got, l.mode+", "+l.title()+": "+l.file)
	}
	want := []string{
		"tabular, dense under each response encoding: tabular-dense.mdx",
		"tabular, mostly empty under each response encoding: tabular-mostly-empty.mdx",
		"multidimensional, dense under each response encoding: multidimensional-dense.mdx",
		"multidimensional, mostly empty under each response encoding: multidimensional-mostly-empty.mdx",
	}
	if !slices.Equal(got, want) {
		t.Errorf("the lines under each response encoding are %q, want %q", got, want)
	}
	for _, mode := range []string{tabular, multidimensional} {
		var order []string
		for _, l := range chosen(mode, partFloor, "") {
			switch {
			case l.encodings:
				order = append(order, "encodings")
			case l.headroom:
				order = append(order, "headroom")
			default:
				order = append(order, "floor")
			}
		}
		if want := []string{"floor", "floor", "encodings", "encodings", "headroom", "headroom", "headroom", "headroom"}; !slices.Equal(order, want) {
			t.Errorf("%s: the floor's job measures %q, want %q", mode, order, want)
		}
		for _, l := range chosen(mode, partReported, "") {
			if l.encodings {
				t.Errorf("%s: %s is in the job of what is reported", mode, l.title())
			}
		}
	}
}

// The digests of the extract tables are compared under binary too: what
// binary lands must be what 0.3.2 and text land, whatever the times.
func TestALineUnderEachResponseEncodingFailsWhenBinaryLandsOtherRows(t *testing.T) {
	f := &encoded{digests: map[string]string{underBinary.name: "other"}}
	text, err := floor([]line{underEach}, f.read, "A Processor 9000", &strings.Builder{})
	if err == nil || !strings.Contains(err.Error(), "0.3.2 and this build, binary landed not the same rows") {
		t.Errorf("the job's error is %v", err)
	}
	if len(f.asked) != 3 {
		t.Errorf("a statement whose arms landed other rows was timed: %q", f.asked)
	}
	if !strings.Contains(text, "| dense | | | | | | **failed**: 0.3.2 and this build, binary landed not the same rows") {
		t.Errorf("the summary does not say that the line failed:\n%s", text)
	}
}

// The summary sets the two values side by side for each statement: each
// one's time, its ratio over 0.3.2's, and binary's over text's.
func TestTheSummarySetsTheTwoResponseEncodingsSideBySide(t *testing.T) {
	text, err := floor([]line{underEach}, (&encoded{}).read, "A Processor 9000", &strings.Builder{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"### The floor's statements under each response encoding",
		"3 counted rounds",
		"| statement | rows | columns | 0.3.2, middle | text, middle | binary, middle | text over 0.3.2, middle (least to most) | binary over 0.3.2, middle (least to most) | binary over text, middle (least to most) |",
		"| dense | 10 | 5 | 10.00 s | 7.00 s | 4.00 s | 0.70 (0.63 to 0.77) | 0.40 (0.36 to 0.44) | 0.57 (0.57 to 0.57) |",
		"- this build, binary is commit `c0ffee` with DuckDB v9.",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the summary does not contain %q:\n%s", want, text)
		}
	}
	// The line is in no table of another kind of line.
	if strings.Contains(text, "### The floor's statements\n") || strings.Contains(text, "### Reported beside them") {
		t.Errorf("the line is in another table:\n%s", text)
	}
}

// The server's CPU under each response encoding is set over the other
// arm's, round by round, as a ratio with its least and its most.
func TestTheSummaryGivesTheServersCPUUnderEachResponseEncodingAsARatio(t *testing.T) {
	beside := line{statement: grid.statement, how: withDriver, arms: besideADriver, rounds: 3, reported: true}
	text, err := floor([]line{underEach, beside}, (&encoded{}).read, "A Processor 9000", &strings.Builder{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"### The server's CPU under each response encoding, over the other arm's",
		"| dense under each response encoding | 0.3.2 | this build, text | 8.00 s | 0.00 s | 6.00 s | 0.00 s | 0.75 (0.68 to 0.83) |",
		"| dense under each response encoding | 0.3.2 | this build, binary | 8.00 s | 0.00 s | 2.00 s | 0.00 s | 0.25 (0.23 to 0.28) |",
		"| dense beside the .NET driver | the .NET driver | this build | 5.00 s | 0.00 s | 6.00 s | 0.00 s | 1.20 (1.20 to 1.20) |",
		"| dense beside the .NET driver | the .NET driver | this build, binary | 5.00 s | 0.00 s | 2.00 s | 0.00 s | 0.40 (0.36 to 0.44) |",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the summary does not contain %q:\n%s", want, text)
		}
	}
	// A line with no arm under a response encoding has no ratio there.
	only, err := floor([]line{grid}, slow().read, "A Processor 9000", &strings.Builder{})
	if err != nil || strings.Contains(only, "The server's CPU under each response encoding") {
		t.Errorf("a job of no such line has the section, %v:\n%s", err, only)
	}
}

// The driver's lines read the statement under binary too, beside the
// default path, so that the server's CPU under binary is beside the
// driver's in the rounds the default path's is.
func TestTheDriversLinesReadUnderBinaryToo(t *testing.T) {
	n := 0
	for _, l := range lines {
		if l.how != withDriver {
			continue
		}
		n++
		if !slices.Equal(l.arms, []arm{driver, thisBuild, underBinary}) || !l.reported || l.rounds != 3 {
			t.Errorf("%s, %s: %d rounds of %v", l.mode, l.title(), l.rounds, l.arms)
		}
	}
	if n != 4 {
		t.Errorf("%d lines beside the driver, want the floor's four statements", n)
	}
	beside := line{statement: grid.statement, how: withDriver, arms: besideADriver, rounds: 3, reported: true}
	text, err := floor([]line{beside}, (&encoded{}).read, "A Processor 9000", &strings.Builder{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"| dense beside the .NET driver | 10 | 5 | the .NET driver | 8.00 s | 7.00 s | 0.88 (0.88 to 0.88) |",
		"| dense beside the .NET driver, binary | 10 | 5 | the .NET driver | 8.00 s | 4.00 s | 0.50 (0.45 to 0.55) |",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the summary does not contain %q:\n%s", want, text)
		}
	}
}
