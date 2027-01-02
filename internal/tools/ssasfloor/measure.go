package main

import (
	"errors"
	"fmt"
	"io"
	"runtime"
	"slices"
	"strings"
)

// reading is what one read took and what it landed: what the program read
// prints (read/main.go).
type reading struct {
	Commit  string  `json:"commit"`
	DuckDB  string  `json:"duckdb"`
	Rows    int64   `json:"rows"`
	Columns int     `json:"columns"`
	Seconds float64 `json:"seconds"`
	Digest  string  `json:"digest"`
}

// reader reads a statement once, in a process of its own. With digest the
// extract table is summed up too, after the clock has stopped.
type reader func(a arm, s statement, digest bool) (reading, error)

// outcome is what a line came to: the counted rounds of each arm, in the
// order of the rounds, or why there are none.
type outcome struct {
	line
	columns int
	counted map[string][]reading // by arm
	err     error
}

// measure reads a line's statement: once by each arm, which is not counted
// and whose extract tables must be the same, and then the counted rounds, the
// arms moving on by one each round. A statement whose arms do not land the
// same rows is not timed.
func measure(l line, read reader) outcome {
	o := outcome{line: l, counted: map[string][]reading{}}
	once := func(a arm, digest bool) (reading, error) {
		r, err := read(a, l.statement, digest)
		if err != nil {
			return r, fmt.Errorf("%s: %w", a.name, err)
		}
		if r.Rows != l.rows {
			return r, fmt.Errorf("%s landed %d rows, not %d", a.name, r.Rows, l.rows)
		}
		if digest && r.Digest == "" {
			return r, fmt.Errorf("%s gave no digest of what it landed", a.name)
		}
		return r, nil
	}
	var first reading
	for i, a := range l.arms {
		r, err := once(a, true)
		if err != nil {
			o.err = err
			return o
		}
		if i == 0 {
			first = r
		} else if r.Digest != first.Digest {
			o.err = fmt.Errorf("%s and %s landed not the same rows: their extract tables' digests are %s and %s", l.arms[0].name, a.name, first.Digest, r.Digest)
			return o
		}
	}
	o.columns = first.Columns
	for round := range l.rounds {
		for turn := range l.arms {
			a := l.arms[(turn+round)%len(l.arms)]
			r, err := once(a, false)
			if err != nil {
				o.err = fmt.Errorf("round %d: %w", round+1, err)
				return o
			}
			o.counted[a.name] = append(o.counted[a.name], r)
		}
	}
	return o
}

// ratios are an arm's time over the first arm's, round by round, from the
// least to the most.
func (o outcome) ratios(arm string) []float64 {
	var of []float64
	for round, r := range o.counted[arm] {
		of = append(of, r.Seconds/o.counted[o.arms[0].name][round].Seconds)
	}
	slices.Sort(of)
	return of
}

// seconds are an arm's times, from the least to the most.
func (o outcome) seconds(arm string) []float64 {
	var of []float64
	for _, r := range o.counted[arm] {
		of = append(of, r.Seconds)
	}
	slices.Sort(of)
	return of
}

// middle is the middle of sorted values.
func middle(sorted []float64) float64 { return sorted[len(sorted)/2] }

// floor measures the lines and gives the job's summary. It fails when a
// statement could not be read or its arms landed different rows, and for no
// time: the job holds nothing until the reader it is for is scoot's default
// (the SSAS reader spec, section 11).
func floor(of []line, read reader, processor string, log io.Writer) (summary string, err error) {
	if len(of) == 0 {
		return "", errors.New("no statement was measured")
	}
	var b strings.Builder
	fmt.Fprintf(&b, "## SSAS read floor, %s\n\n", of[0].mode)
	fmt.Fprintf(&b, "Measured on %d cores of %s. Each statement is read once by each build, not counted, and then %d times by each, in turns. "+
		"The time is the extract stage's, from opening the connection to the last row in the extract table. "+
		"The figure is the middle one of the rounds' ratios, this build's time over 0.3.2's. This job holds nothing: it reports.\n\n", runtime.GOMAXPROCS(0), processor, of[0].rounds)
	b.WriteString("| statement | rows | columns | 0.3.2, middle | this build, middle | ratio, middle (least to most) |\n|---|---|---|---|---|---|\n")
	builds := map[string]string{}
	var failed []error
	for _, l := range of {
		o := measure(l, func(a arm, s statement, digest bool) (reading, error) {
			r, err := read(a, s, digest)
			if err != nil {
				fmt.Fprintf(log, "%s, %s: %v\n", s.name, a.name, err)
				return r, err
			}
			fmt.Fprintf(log, "%s, %s: %d rows in %.2f s %s\n", s.name, a.name, r.Rows, r.Seconds, r.Digest)
			builds[a.name] = fmt.Sprintf("%s is commit `%s` with DuckDB %s", a.name, r.Commit, r.DuckDB)
			return r, nil
		})
		if o.err != nil {
			failed = append(failed, fmt.Errorf("%s: %w", l.name, o.err))
			fmt.Fprintf(&b, "| %s | | | | | **failed**: %v |\n", l.name, o.err)
			continue
		}
		ratios := o.ratios(thisBuild.name)
		fmt.Fprintf(&b, "| %s | %d | %d | %.2f s | %.2f s | %.2f (%.2f to %.2f) |\n", l.name, l.rows, o.columns,
			middle(o.seconds(released.name)), middle(o.seconds(thisBuild.name)), middle(ratios), ratios[0], ratios[len(ratios)-1])
	}
	b.WriteString("\n")
	for _, a := range of[0].arms {
		if said := builds[a.name]; said != "" {
			b.WriteString("- " + said + ".\n")
		}
	}
	return b.String(), errors.Join(failed...)
}
