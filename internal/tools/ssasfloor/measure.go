package main

import (
	"fmt"
	"slices"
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
	// What the reading process held at most, in bytes.
	PeakMemory int64 `json:"peak_memory"`
	// Version is a program's that is not scoot, in place of Commit and DuckDB.
	Version string `json:"version"`

	// Split and Below are the build's that measures (read/main.go).
	Split *split `json:"split"`
	Below *below `json:"below"`

	ServerCPU float64 `json:"-"` // seconds the server's process used over the read (withCPU)
	// ServerKernel is the part of ServerCPU that was in the kernel
	// (withKernel): the sockets and the scheduler, and not the server's own
	// work on the statement.
	ServerKernel float64 `json:"-"`
	Carried      int64   `json:"-"` // bytes the relay carried to the reader, through one
}

// reader reads a line's statement once by one of its arms, in a process of
// its own. With digest the extract table is summed up too, after the clock has
// stopped.
type reader func(l line, a arm, digest bool) (reading, error)

// outcome is what a line came to: the counted rounds of each arm, in the
// order of the rounds, or why there are none.
type outcome struct {
	line
	columns int
	counted map[string][]reading // by arm
	// recorded is the reply of a line of the headroom, as its first arm
	// heard it below the seal.
	recorded *below
	err      error
}

// measure reads a line's statement: once by each arm, which is not counted
// and whose extract tables must be the same, and then the counted rounds, the
// arms moving on by one each round. A statement whose arms do not land the
// same rows is not timed. An arm that lands nothing is held to the number of
// its rows and columns.
func measure(l line, read reader) outcome {
	o := outcome{line: l, counted: map[string][]reading{}}
	once := func(a arm, digest bool) (reading, error) {
		r, err := read(l, a, digest)
		if err != nil {
			return r, fmt.Errorf("%s: %w", a.name, err)
		}
		if r.Rows != l.rows {
			return r, fmt.Errorf("%s read %d rows, not %d", a.name, r.Rows, l.rows)
		}
		if r.PeakMemory <= 0 {
			return r, fmt.Errorf("%s gave no peak memory", a.name)
		}
		if digest && !a.drops && r.Digest == "" {
			return r, fmt.Errorf("%s gave no digest of what it landed", a.name)
		}
		if a.splits {
			if err := r.measuredWell(digest); err != nil {
				return r, fmt.Errorf("%s %w", a.name, err)
			}
			if err := a.cameAs(r.Below); err != nil {
				return r, fmt.Errorf("%s %w", a.name, err)
			}
		}
		return r, nil
	}
	var lander string // the first arm that lands its rows
	var digest string
	for i, a := range l.arms {
		r, err := once(a, true)
		if err != nil {
			o.err = err
			return o
		}
		if a.splits {
			// The first such arm recorded the reply, and the others were
			// sent the recording.
			if o.recorded == nil {
				o.recorded = r.Below
			} else if *r.Below != *o.recorded {
				o.err = fmt.Errorf("the playback was not heard as the bytes that were recorded: %s heard %+v, and %+v was recorded", a.name, *r.Below, *o.recorded)
				return o
			}
		}
		if i == 0 {
			o.columns = r.Columns
		} else if r.Columns != o.columns {
			o.err = fmt.Errorf("%s read %d columns and %s %d columns", l.arms[0].name, o.columns, a.name, r.Columns)
			return o
		}
		if a.drops {
			continue
		}
		if lander == "" {
			lander, digest = a.name, r.Digest
		} else if r.Digest != digest {
			o.err = fmt.Errorf("%s and %s landed not the same rows: their extract tables' digests are %s and %s", lander, a.name, digest, r.Digest)
			return o
		}
	}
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

// figures are one figure of an arm's counted reads, from the least to the most.
func (o outcome) figures(arm string, figure func(reading) float64) []float64 {
	var of []float64
	for _, r := range o.counted[arm] {
		of = append(of, figure(r))
	}
	slices.Sort(of)
	return of
}

// middle is the middle of sorted values.
func middle(sorted []float64) float64 { return sorted[len(sorted)/2] }
