package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// An arm that lands nothing has no digest to give: its rows and its columns
// are counted, and the arms that land are still held to one digest.
func TestAnArmThatDropsItsRowsIsHeldToTheirNumber(t *testing.T) {
	beside := line{statement: grid.statement, how: "beside the .NET driver", arms: []arm{driver, thisBuild}, rounds: 3}
	quick := func() *fake {
		return &fake{rows: 10, seconds: map[string][]float64{driver.name: {9, 10, 10, 10}, "this build": {9, 5, 5, 5}}}
	}
	if o := measure(beside, quick().read); o.err != nil || middle(o.ratios("this build")) != 0.5 {
		t.Errorf("the driver beside this build: %v, %v", o.ratios("this build"), o.err)
	}
	for what, c := range map[string]struct {
		change func(*reading)
		says   string
	}{
		"fewer rows":    {func(r *reading) { r.Rows = 9 }, "9 rows, not 10"},
		"fewer columns": {func(r *reading) { r.Columns = 4 }, "4 columns"},
		"no memory":     {func(r *reading) { r.PeakMemory = 0 }, "no peak memory"},
	} {
		f := quick()
		o := measure(beside, func(l line, a arm, digest bool) (reading, error) {
			r, err := f.read(l, a, digest)
			if a == driver {
				c.change(&r)
			}
			return r, err
		})
		if o.err == nil || !strings.Contains(o.err.Error(), c.says) {
			t.Errorf("%s: %v, want it to say %q", what, o.err, c.says)
		}
	}
}

// What the server used over a read is the difference of two readings of its
// process.
func TestTheServersCPUIsReadAroundEachRead(t *testing.T) {
	used := 100.0
	read := withCPU(func(line, arm, bool) (reading, error) { used += 2.5; return reading{Seconds: 1}, nil },
		func() (float64, error) { return used, nil })
	r, err := read(grid, released, false)
	if err != nil || r.ServerCPU != 2.5 || r.Seconds != 1 {
		t.Errorf("the read gave %+v, %v", r, err)
	}
}

// A silent 0.00 was once taken for a reading: a figure that cannot be read,
// or does not move, stops the timing there and then, and fails the job.
func TestTheTimingStopsWhenTheServersCPUCannotBeRead(t *testing.T) {
	for what, c := range map[string]struct {
		cpu   func(call int) (float64, error)
		reads int // made before it stops
	}{
		"refused at the start": {func(int) (float64, error) { return 0, errors.New("access is denied") }, 0},
		"nothing at the start": {func(int) (float64, error) { return 0, nil }, 0},
		"refused after a read": {func(n int) (float64, error) {
			return float64(n), map[bool]error{true: errors.New("access is denied")}[n == 4]
		}, 2},
		"the same after a read":  {func(int) (float64, error) { return 7, nil }, 1},
		"a server started again": {func(n int) (float64, error) { return 10 - float64(n), nil }, 1},
	} {
		f, calls, reads := slow(), 0, 0
		text, err := floor([]line{grid, grid}, withCPU(func(l line, a arm, digest bool) (reading, error) {
			reads++
			return f.read(l, a, digest)
		}, func() (float64, error) { calls++; return c.cpu(calls) }), "A Processor 9000", &strings.Builder{})
		if !errors.Is(err, errNoCPU) {
			t.Errorf("%s: the job's error is %v", what, err)
		}
		if reads != c.reads {
			t.Errorf("%s: %d reads were made, want %d", what, reads, c.reads)
		}
		if !strings.Contains(text, "stopped") {
			t.Errorf("%s: the summary does not say that the timing stopped:\n%s", what, text)
		}
	}
}

// Every line of section 11 that is reported in a job of its own. Three counted
// rounds each, and held to nothing. The driver's lines read under binary too
// (#597), after this build's default path.
func TestTheReportedLines(t *testing.T) {
	var got []string
	for _, l := range lines {
		if !l.reported {
			continue
		}
		if text, err := l.text(); err != nil || strings.TrimSpace(text) == "" {
			t.Errorf("%s, %s: the statement is %q, %v", l.mode, l.title(), text, err)
		}
		arms := l.arms
		if l.how == withDriver && len(arms) == 3 && arms[2] == underBinary {
			arms = arms[:2]
		}
		if l.rounds != 3 || len(arms) != 2 || arms[1] != thisBuild && (arms[0] != releasedLinux || arms[1] != thisBuildLinux) {
			t.Errorf("%s, %s: %d rounds of %v", l.mode, l.title(), l.rounds, l.arms)
		}
		at := ""
		if l.mbit > 0 {
			at = fmt.Sprintf(" at %v", l.mbit)
		}
		got = append(got, fmt.Sprintf("%s, %s: %s of %s in %s%s", l.mode, l.title(), l.arms[0].name, l.database, l.language(), at))
	}
	want := []string{
		"tabular, dense at 100 Mbit/s: 0.3.2 of bench in mdx at 100",
		"tabular, dense beside the .NET driver: the .NET driver of bench in mdx",
		"tabular, mostly empty beside the .NET driver: the .NET driver of bench in mdx",
		"tabular, DAX fact table: 0.3.2 of bench in dax",
		"tabular, dense from Linux: 0.3.2 on Linux of bench in mdx",
		"multidimensional, dense at 100 Mbit/s: 0.3.2 of benchmd in mdx at 100",
		"multidimensional, dense beside the .NET driver: the .NET driver of benchmd in mdx",
		"multidimensional, mostly empty beside the .NET driver: the .NET driver of benchmd in mdx",
		"multidimensional, sample cube sales: 0.3.2 of awmd in mdx",
		"multidimensional, sample cube mostly empty: 0.3.2 of awmd in mdx",
		"multidimensional, DAX customers table: 0.3.2 of awmd in dax",
		"multidimensional, dense from Linux: 0.3.2 on Linux of benchmd in mdx",
	}
	if !slices.Equal(got, want) {
		t.Errorf("the reported lines are\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	seen := map[string]bool{}
	for _, l := range lines {
		if key := l.mode + l.title(); seen[key] {
			t.Errorf("two lines are called %s, %s", l.mode, l.title())
		} else {
			seen[key] = true
		}
	}
}

// The summary keeps the four statements apart from what is held to nothing,
// gives each arm's memory and the server's CPU, and says what the driver does
// not do.
func TestTheSummaryOfTheReportedLines(t *testing.T) {
	relayed := line{statement: grid.statement, how: throughRelay, arms: bothBuilds, rounds: 3, mbit: 100, reported: true}
	beside := line{statement: grid.statement, how: withDriver, arms: besideADriver, rounds: 3, reported: true}
	memory := map[string]int64{"0.3.2": 120 << 20, "this build": 118 << 20, underBinary.name: 110 << 20, driver.name: 60 << 20}
	var said strings.Builder
	text, err := floor([]line{grid, relayed, beside}, func(l line, a arm, digest bool) (reading, error) {
		r := reading{Rows: 10, Columns: 5, Seconds: 12, PeakMemory: memory[a.name], ServerCPU: 3.25, Commit: "c0ffee", DuckDB: "v9"}
		switch {
		case a == driver:
			r.Seconds, r.Commit, r.DuckDB, r.Version = 15, "", "", "ADOMD.NET 19 on .NET 8"
		case digest:
			r.Digest = "same"
		}
		if l.mbit > 0 {
			r.Carried = 1_250_000_000
			if a == thisBuild {
				r.Seconds, r.Carried = 6, 75_000_000
			}
		}
		return r, nil
	}, "A Processor 9000", &said)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"| dense | 10 | 5 | 12.00 s | 12.00 s | 1.00 (1.00 to 1.00) |",
		"| dense at 100 Mbit/s | 10 | 5 | 0.3.2 | 12.00 s | 6.00 s | 0.50 (0.50 to 0.50) |",
		"| dense beside the .NET driver | 10 | 5 | the .NET driver | 15.00 s | 12.00 s | 0.80 (0.80 to 0.80) |",
		"| dense | 0.3.2 | 120 MiB | 3.25 s (3.25 to 3.25) |",
		"| dense beside the .NET driver | the .NET driver | 60 MiB | 3.25 s (3.25 to 3.25) |",
		"held to nothing", "drops its rows while scoot lands them",
		"1250 MB for 0.3.2 and 75 MB for this build",
		"- the .NET driver is ADOMD.NET 19 on .NET 8.",
		"- this build is commit `c0ffee` with DuckDB v9.",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the summary does not contain %q:\n%s", want, text)
		}
	}
	if strings.Index(text, "dense at 100") < strings.Index(text, "### Reported") {
		t.Errorf("a reported line is among the floor's own:\n%s", text)
	}
	if !strings.Contains(said.String(), "dense at 100 Mbit/s took ") {
		t.Errorf("the log does not say how long a line took:\n%s", said.String())
	}
}
