package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// fake answers each read from a table of seconds, in the order asked, and
// keeps what was asked.
type fake struct {
	seconds map[string][]float64 // by arm: the read not counted, then the rounds
	digests map[string]string    // by arm; "same" where none is given
	rows    int64
	fails   string // the read that fails, as asked says it
	asked   []string
}

func (f *fake) read(_ line, a arm, digest bool) (reading, error) {
	n := 0
	for _, was := range f.asked {
		if strings.HasPrefix(was, a.name+" ") {
			n++
		}
	}
	what := fmt.Sprintf("%s %d", a.name, n)
	if digest {
		what += " digest"
	}
	f.asked = append(f.asked, what)
	if what == f.fails {
		return reading{}, errors.New("the server went away")
	}
	r := reading{Rows: f.rows, Columns: 5, Seconds: f.seconds[a.name][n], PeakMemory: 100 << 20, Commit: "c0ffee", DuckDB: "v9"}
	if digest && !a.drops {
		r.Digest = "same"
		if d := f.digests[a.name]; d != "" {
			r.Digest = d
		}
	}
	return r, nil
}

var (
	before, after = released, thisBuild
	grid          = line{statement: statement{mode: tabular, name: "dense", rows: 10}, arms: []arm{before, after}, rounds: 5}
)

func slow() *fake {
	return &fake{rows: 10, seconds: map[string][]float64{
		"0.3.2":      {99, 10, 10, 10, 10, 10},
		"this build": {1, 9, 5, 6, 8, 7},
	}}
}

// One read by each arm that is not counted, then the counted rounds, the arms
// moving on by one each round. The digest is asked of the first alone.
func TestTheArmsMoveOnByOneEachRound(t *testing.T) {
	f := slow()
	if o := measure(grid, f.read); o.err != nil {
		t.Fatal(o.err)
	}
	want := []string{
		"0.3.2 0 digest", "this build 0 digest",
		"0.3.2 1", "this build 1",
		"this build 2", "0.3.2 2",
		"0.3.2 3", "this build 3",
		"this build 4", "0.3.2 4",
		"0.3.2 5", "this build 5",
	}
	if !slices.Equal(f.asked, want) {
		t.Errorf("read %q, want %q", f.asked, want)
	}
}

func TestTheFigureIsTheMiddleOfTheRoundsRatios(t *testing.T) {
	o := measure(grid, slow().read)
	if o.err != nil {
		t.Fatal(o.err)
	}
	// The uncounted 1 over 99 is not among them.
	if got := o.ratios("this build"); !slices.Equal(got, []float64{0.5, 0.6, 0.7, 0.8, 0.9}) {
		t.Errorf("the ratios are %v", got)
	}
	// Each round's own ratio: the middle of the times over the middle of the
	// times would be 7 over 20.
	f := slow()
	f.seconds["0.3.2"] = []float64{99, 90, 10, 20, 10, 70}
	if got := middle(measure(grid, f.read).ratios("this build")); got != 0.3 {
		t.Errorf("the middle ratio is %v, want 0.3", got)
	}
}

// Whatever the times: what landed must be the same, and be all of it.
func TestAStatementWhoseRowsAreNotRightFails(t *testing.T) {
	for what, c := range map[string]struct {
		change func(*fake)
		says   string
	}{
		"another digest":   {func(f *fake) { f.digests = map[string]string{"this build": "other"} }, "not the same rows"},
		"too few rows":     {func(f *fake) { f.rows = 9 }, "9 rows, not 10"},
		"a first read":     {func(f *fake) { f.fails = "0.3.2 0 digest" }, "the server went away"},
		"a counted read":   {func(f *fake) { f.fails = "this build 3" }, "the server went away"},
		"no digest at all": {func(f *fake) { f.digests = map[string]string{"0.3.2": "none", "this build": "none"} }, "no digest"},
	} {
		f := slow()
		c.change(f)
		o := measure(grid, func(l line, a arm, digest bool) (reading, error) {
			r, err := f.read(l, a, digest)
			if r.Digest == "none" {
				r.Digest = ""
			}
			return r, err
		})
		if o.err == nil || !strings.Contains(o.err.Error(), c.says) {
			t.Errorf("%s: %v, want it to say %q", what, o.err, c.says)
		}
	}
}

// The job holds nothing yet: a statement slower than the mark is reported.
func TestASlowStatementIsReportedAndHeldToNothing(t *testing.T) {
	f := slow()
	f.seconds["this build"] = []float64{1, 20, 20, 20, 20, 20}
	var said strings.Builder
	text, err := floor([]line{grid}, f.read, "A Processor 9000", &said)
	if err != nil {
		t.Errorf("a ratio of 2 failed the job: %v", err)
	}
	for _, want := range []string{"A Processor 9000", "dense", "2.00 (2.00 to 2.00)", "20.00 s", "10.00 s", "holds nothing", "- this build is commit `c0ffee` with DuckDB v9."} {
		if !strings.Contains(text, want) {
			t.Errorf("the summary does not contain %q:\n%s", want, text)
		}
	}
}

// One statement's failure is the job's, and the others are still measured.
func TestAFailedStatementFailsTheJobAndLeavesTheOthersMeasured(t *testing.T) {
	good, bad := slow(), slow()
	bad.digests = map[string]string{"this build": "other"}
	empty := grid
	empty.name = "mostly empty"
	text, err := floor([]line{grid, empty}, func(l line, a arm, digest bool) (reading, error) {
		if l.name == "dense" {
			return bad.read(l, a, digest)
		}
		return good.read(l, a, digest)
	}, "A Processor 9000", &strings.Builder{})
	if err == nil || !strings.Contains(err.Error(), "dense") || strings.Contains(err.Error(), "mostly empty") {
		t.Errorf("the job's error is %v", err)
	}
	for _, want := range []string{"not the same rows", "0.70 (0.50 to 0.90)"} {
		if !strings.Contains(text, want) {
			t.Errorf("the summary does not contain %q:\n%s", want, text)
		}
	}
}

// A job that measured nothing is not a pass.
func TestAJobOfNoStatementFails(t *testing.T) {
	if _, err := floor(nil, slow().read, "A Processor 9000", &strings.Builder{}); err == nil {
		t.Error("a job of no statement passed")
	}
}

// The four statements of the spec, section 11.
func TestTheFloorsLines(t *testing.T) {
	var got []string
	for _, l := range lines {
		if l.reported || l.headroom || l.encodings {
			continue
		}
		text, err := l.text()
		if err != nil || !strings.HasPrefix(text, "SELECT") {
			t.Errorf("%s, %s: the statement is %q, %v", l.mode, l.name, text, err)
		}
		if l.arms[0] != released || l.arms[1] != thisBuild || len(l.arms) != 2 || l.rounds != 5 {
			t.Errorf("%s, %s: %d rounds of %v", l.mode, l.name, l.rounds, l.arms)
		}
		got = append(got, fmt.Sprintf("%s, %s: %d rows of %s", l.mode, l.name, l.rows, l.database))
	}
	want := []string{
		"tabular, dense: 1000000 rows of bench",
		"tabular, mostly empty: 1000000 rows of bench",
		"multidimensional, dense: 2000000 rows of benchmd",
		"multidimensional, mostly empty: 2000000 rows of benchmd",
	}
	if !slices.Equal(got, want) {
		t.Errorf("the lines are %q, want %q", got, want)
	}
	if got := chosen(multidimensional, "", "dense"); len(got) != 1 || got[0].file != "multidimensional-dense.mdx" {
		t.Errorf("one mode's one statement: %v", got)
	}
	if got := chosen(tabular, "", ""); len(got) != 13 || got[0].reported || got[1].reported {
		t.Errorf("a mode's lines: %v", got)
	}
	// The two parts of a mode, a job each, are all its lines and share none.
	for _, mode := range []string{tabular, multidimensional} {
		floors, reported := chosen(mode, partFloor, ""), chosen(mode, partReported, "")
		if len(floors) != 8 || len(floors)+len(reported) != len(chosen(mode, "", "")) {
			t.Errorf("%s: %d lines of the floor and %d reported, of %d", mode, len(floors), len(reported), len(chosen(mode, "", "")))
		}
		for _, l := range floors {
			if l.reported {
				t.Errorf("%s: %s is reported, and among the floor's", mode, l.title())
			}
		}
	}
	if got := chosen(tabular, "reproted", ""); len(got) != 0 {
		t.Errorf("a part there is not: %v", got)
	}
}
