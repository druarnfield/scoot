package main

import (
	"errors"
	"strings"
	"testing"
)

// The log says which line and which read a job is in before it is over, so
// that one that stops there shows where it was.
func TestTheLogSaysWhatIsBeingReadBeforeItIs(t *testing.T) {
	f := slow()
	var said strings.Builder
	var at []string
	if _, err := floor([]line{grid}, func(l line, a arm, digest bool) (reading, error) {
		at = append(at, said.String())
		return f.read(l, a, digest)
	}, "A Processor 9000", &said); err != nil {
		t.Fatal(err)
	}
	for read, want := range map[int]string{
		0:  "dense starts\ndense, 0.3.2: the read that is not counted starts\n",
		1:  "dense, this build: the read that is not counted starts\n",
		2:  "dense, 0.3.2: round 1 starts\n",
		4:  "dense, this build: round 2 starts\n",
		11: "dense, this build: round 5 starts\n",
	} {
		if !strings.HasSuffix(at[read], want) {
			t.Errorf("when read %d began the log ended\n%s\nwant it to end\n%s", read, at[read], want)
		}
	}
}

// At the limit the job ends by itself, red, with what it had measured and the
// line it was in. The lines after it are not begun.
func TestAtTheLimitTheJobEndsWithWhatItHasMeasured(t *testing.T) {
	f, stuck, never := slow(), grid, grid
	stuck.name, never.name = "stuck", "never"
	text, err := floor([]line{grid, stuck, never}, func(l line, a arm, digest bool) (reading, error) {
		switch l.name {
		case "stuck":
			return reading{}, errLimit
		case "never":
			t.Error("a line was begun after the limit")
		}
		return f.read(l, a, digest)
	}, "A Processor 9000", &strings.Builder{})
	if !errors.Is(err, errLimit) || !strings.Contains(err.Error(), "stuck: 0.3.2") {
		t.Errorf("the job's error is %v", err)
	}
	for _, want := range []string{"0.70 (0.50 to 0.90)", "| stuck | | | | | **failed**: 0.3.2: " + errLimit.Error()} {
		if !strings.Contains(text, want) {
			t.Errorf("the summary does not contain %q:\n%s", want, text)
		}
	}
}
