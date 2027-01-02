package main

import (
	"errors"
	"fmt"
	"io"
	"runtime"
	"strings"
	"time"
)

// floor measures the lines and gives the job's summary. It fails when a
// statement could not be read or its arms landed different rows, for no line
// that WSL 2 could not give (notMeasured), and for no time: the job holds
// nothing until the reader it is for is scoot's default (the SSAS reader spec,
// section 11). It stops where the server's CPU cannot be read, and at the
// limit. The log says what is read before it is, for a job that ends there.
func floor(of []line, read reader, processor string, log io.Writer) (summary string, err error) {
	if len(of) == 0 {
		return "", errors.New("no statement was measured")
	}
	versions := map[arm]string{}
	round := map[string]int{} // the counted reads of each arm begun, in the line that is read
	logged := func(l line, a arm, digest bool) (reading, error) {
		which := "the read that is not counted"
		if !digest {
			round[a.name]++
			which = fmt.Sprintf("round %d", round[a.name])
		}
		fmt.Fprintf(log, "%s, %s: %s starts\n", l.title(), a.name, which)
		r, err := read(l, a, digest)
		if err != nil {
			fmt.Fprintf(log, "%s, %s: %v\n", l.title(), a.name, err)
			return r, err
		}
		fmt.Fprintf(log, "%s, %s: %d rows in %.2f s, server %.2f s, peak %s %s\n", l.title(), a.name, r.Rows, r.Seconds, r.ServerCPU, mib(r.PeakMemory), r.Digest)
		versions[a] = fmt.Sprintf("commit `%s` with DuckDB %s", r.Commit, r.DuckDB)
		if r.Version != "" {
			versions[a] = r.Version
		}
		return r, nil
	}
	var done []outcome
	var failed []error
	for _, l := range of {
		began := time.Now()
		clear(round)
		fmt.Fprintf(log, "%s starts\n", l.title())
		o := measure(l, logged)
		fmt.Fprintf(log, "%s took %.0f s\n", l.title(), time.Since(began).Seconds())
		done = append(done, o)
		if why := notMeasured(""); o.err != nil && !errors.As(o.err, &why) {
			failed = append(failed, fmt.Errorf("%s: %w", l.title(), o.err))
		}
		if errors.Is(o.err, errNoCPU) || errors.Is(o.err, errLimit) {
			break
		}
	}
	return summarise(done, versions, processor), errors.Join(failed...)
}

// summarise writes what the lines came to: the floor's own statements, then
// what is reported beside them, then each arm's memory and the server's CPU.
func summarise(done []outcome, versions map[arm]string, processor string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## SSAS read floor, %s\n\n", done[0].mode)
	fmt.Fprintf(&b, "Measured on %d cores of %s. Each statement is read once by each arm, not counted, and then in counted rounds, the arms in turns. "+
		"The time is from opening the connection to the last row: for scoot, the last row in the extract table, so its time is the extract stage's. "+
		"A ratio is the middle one of the rounds' ratios. This job holds nothing: it reports.\n\n", runtime.GOMAXPROCS(0), processor)

	var held, reported, playedBack, underEach []outcome
	for _, o := range done {
		switch {
		case o.encodings:
			underEach = append(underEach, o)
		case o.headroom:
			playedBack = append(playedBack, o)
		case o.reported:
			reported = append(reported, o)
		default:
			held = append(held, o)
		}
	}
	if len(held) > 0 {
		fmt.Fprintf(&b, "### The floor's statements\n\nThis build's time over 0.3.2's, in %d counted rounds.\n\n", held[0].rounds)
		b.WriteString("| statement | rows | columns | 0.3.2, middle | this build, middle | ratio, middle (least to most) |\n|---|---|---|---|---|---|\n")
		for _, o := range held {
			if o.err != nil {
				fmt.Fprintf(&b, "| %s | | | | | **failed**: %v |\n", o.title(), o.err)
				continue
			}
			fmt.Fprintf(&b, "| %s | %d | %d | %s |\n", o.title(), o.rows, o.columns, times(o))
		}
		b.WriteString("\n")
	}
	b.WriteString(encodings(underEach))
	if len(reported) > 0 {
		fmt.Fprintf(&b, "### Reported beside them, and held to nothing\n\nThis build's time over the other's, in %d counted rounds.\n\n", reported[0].rounds)
		b.WriteString("| line | rows | columns | the other | the other, middle | this build, middle | ratio, middle (least to most) |\n|---|---|---|---|---|---|---|\n")
		for _, o := range reported {
			if o.err != nil {
				said := fmt.Sprintf("**failed**: %v", o.err)
				if why := notMeasured(""); errors.As(o.err, &why) {
					said = why.Error()
				}
				fmt.Fprintf(&b, "| %s | | | %s | | | %s |\n", o.title(), o.arms[0].name, said)
				continue
			}
			// The default path's arm, and then any arm under a value of
			// the key, each over the first.
			for _, a := range o.arms[1:] {
				fmt.Fprintf(&b, "| %s | %d | %d | %s | %s |\n", titleUnder(o.title(), a), o.rows, o.columns, o.arms[0].name, timesOf(o, a))
			}
		}
		b.WriteString("\n" + notes(reported))
	}
	b.WriteString(headrooms(playedBack))
	b.WriteString(serversCPU(done))
	b.WriteString("### Peak memory, and the server's CPU\n\n" +
		"The memory is the reading process's own peak, which for scoot takes in DuckDB's table. The CPU is what the server's process used over the read, its login and the statement's own work included. Both are the middle of the counted rounds.\n\n" +
		"| line | read by | peak memory | server's CPU (least to most) |\n|---|---|---|---|\n")
	for _, o := range done {
		if o.err != nil || o.headroom {
			continue
		}
		for _, a := range o.arms {
			memory := middle(o.figures(a.name, func(r reading) float64 { return float64(r.PeakMemory) }))
			cpu := o.figures(a.name, func(r reading) float64 { return r.ServerCPU })
			fmt.Fprintf(&b, "| %s | %s | %s | %.2f s (%.2f to %.2f) |\n", o.title(), a.name, mib(int64(memory)), middle(cpu), cpu[0], cpu[len(cpu)-1])
		}
	}
	b.WriteString("\n")
	for _, a := range []arm{released, thisBuild, underText, underBinary, measured, driver, releasedLinux, thisBuildLinux} {
		if said := versions[a]; said != "" {
			fmt.Fprintf(&b, "- %s is %s.\n", a.name, said)
		}
	}
	return b.String()
}

// times are the cells of a line's two times and its ratio: its last arm's
// over its first's.
func times(o outcome) string { return timesOf(o, o.last()) }

// timesOf are the cells of the first arm's time, this arm's and its ratio.
func timesOf(o outcome, this arm) string {
	took := func(a arm) float64 { return middle(o.figures(a.name, func(r reading) float64 { return r.Seconds })) }
	ratios := o.ratios(this.name)
	return fmt.Sprintf("%.2f s | %.2f s | %.2f (%.2f to %.2f)", took(o.arms[0]), took(this), middle(ratios), ratios[0], ratios[len(ratios)-1])
}

// titleUnder is a line's title for one of its arms: the title, and the value
// of the key the arm is under, when it is under one.
func titleUnder(title string, a arm) string {
	if a.asks == "" {
		return title
	}
	return title + ", " + a.asks
}

// notes say what a line of the reported table is not by itself clear about.
func notes(reported []outcome) string {
	var b strings.Builder
	dropped := false
	for _, o := range reported {
		if o.err != nil {
			continue
		}
		if o.mbit > 0 {
			carried := func(a arm) float64 {
				return middle(o.figures(a.name, func(r reading) float64 { return float64(r.Carried) })) / 1e6
			}
			fmt.Fprintf(&b, "- %s: both builds read through a relay on this machine that holds what it forwards to %v Mbit/s. It holds bandwidth only, with no latency and no loss. It carried %.0f MB for %s and %.0f MB for %s.\n",
				o.title(), o.mbit, carried(o.arms[0]), o.arms[0].name, carried(o.last()), o.last().name)
		}
		if o.arms[0].kind == wsl {
			fmt.Fprintf(&b, "- %s: both builds are Linux binaries under WSL 2 on this machine, and reach the server over the virtual network between the two.\n", o.title())
		}
		if o.arms[0].drops && !dropped {
			dropped = true
			fmt.Fprintf(&b, "- %s reads every cell to its value and drops its rows while scoot lands them, so the two do not do the same work.\n", o.arms[0].name)
		}
	}
	if b.Len() > 0 {
		b.WriteString("\n")
	}
	return b.String()
}

func mib(bytes int64) string { return fmt.Sprintf("%d MiB", bytes>>20) }
