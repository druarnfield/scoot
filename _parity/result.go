package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime/pprof"
	"slices"
	"time"
)

// The bar for time (#123, acceptance bar 1): scoot's median of three runs is
// at most 1.25 times the fork's.
const (
	timedRuns = 3
	mostRatio = 1.25
)

// comparer runs queries through both and compares what they read.
type comparer struct{ extension, dir string }

// result is what came of one query.
type result struct {
	rows, bytes   int64
	fork, scoot   time.Duration
	disagreements []string
	// notes are printed whatever the result.
	notes []string
	err   error
}

func (r result) failed() bool { return r.err != nil || len(r.disagreements) > 0 }

func (r result) print(out io.Writer, q query) {
	fmt.Fprintf(out, "%s %s", verdict(r.failed()), q.name)
	if r.err == nil {
		fmt.Fprintf(out, ": %d rows, %.1f MB, fork %.2fs, scoot %.2fs", r.rows, megabytes(r.bytes), r.fork.Seconds(), r.scoot.Seconds())
	}
	fmt.Fprintln(out)
	for _, line := range slices.Concat(r.notes, r.disagreements) {
		fmt.Fprintf(out, "  %s\n", line)
	}
	if r.err != nil {
		fmt.Fprintf(out, "  %v\n", r.err)
	}
}

func megabytes(n int64) float64 { return float64(n) / 1e6 }

// once reads the query through each and compares what they read.
func (c comparer) once(ctx context.Context, q query) (res result) {
	fork, err := c.readFork(ctx, q)
	if err != nil {
		return result{err: err}
	}
	defer fork.Close()
	scoot, err := c.readScoot(ctx, q)
	if err != nil {
		return result{err: err}
	}
	defer scoot.Close()
	return c.compared(ctx, fork, scoot)
}

func (c comparer) compared(ctx context.Context, fork *forkRead, scoot *scootRead) result {
	res := result{rows: scoot.rows, bytes: scoot.bytes, fork: fork.took, scoot: scoot.took}
	res.disagreements, res.err = compare(ctx, c.dir, fork, scoot)
	return res
}

// timed reads the query three times through each, holds the medians to the
// bar, and compares what the last turn read. The sides take turns at going
// first, so that neither always finds what the other has warmed. With a
// profile, scoot then reads it once more under it.
func (c comparer) timed(ctx context.Context, q query, profile string) result {
	var res result
	var forks, scoots []time.Duration
	for turn := range timedRuns {
		var fork *forkRead
		var scoot *scootRead
		readFork := func() (err error) { fork, err = c.readFork(ctx, q); return err }
		readScoot := func() (err error) { scoot, err = c.readScoot(ctx, q); return err }
		sides := []func() error{readFork, readScoot}
		if turn%2 == 1 {
			slices.Reverse(sides)
		}
		err := sides[0]()
		if err == nil {
			err = sides[1]()
		}
		if err == nil {
			forks, scoots = append(forks, fork.took), append(scoots, scoot.took)
			if turn == timedRuns-1 {
				res = c.compared(ctx, fork, scoot)
				err = res.err
			}
		}
		if fork != nil {
			_ = fork.Close()
		}
		if scoot != nil {
			_ = scoot.Close()
		}
		if err != nil {
			res.err = err
			return res
		}
	}

	res.notes = append(res.notes, fmt.Sprintf("turns: fork %v, scoot %v", rounded(forks), rounded(scoots)))
	res.fork, res.scoot = median(forks), median(scoots)
	ratio := res.scoot.Seconds() / res.fork.Seconds()
	line := fmt.Sprintf("time: scoot's median is %.2f times the fork's, and may be %.2f", ratio, mostRatio)
	if ratio > mostRatio {
		res.disagreements = append(res.disagreements, line)
	} else {
		res.notes = append(res.notes, line)
	}

	if profile != "" {
		note, err := c.profiled(ctx, q, profile)
		if err != nil {
			res.err = err
		} else {
			res.notes = append(res.notes, note)
		}
	}
	return res
}

// profiled reads the query once through scoot under a CPU profile: the wire,
// the unsealing, the parsing and the hand-off to DuckDB.
func (c comparer) profiled(ctx context.Context, q query, path string) (string, error) {
	file, err := os.Create(path)
	if err != nil {
		return "", err
	}
	if err := pprof.StartCPUProfile(file); err != nil {
		_ = file.Close()
		return "", err
	}
	scoot, err := c.readScoot(ctx, q)
	pprof.StopCPUProfile()
	if err := errors.Join(err, file.Close()); err != nil {
		return "", err
	}
	defer scoot.Close()
	seconds := scoot.took.Seconds()
	return fmt.Sprintf("whole path, profiled: %d rows and %.1f MB in %.2fs, %.0f rows/s, %.1f MB/s",
		scoot.rows, megabytes(scoot.bytes), seconds, float64(scoot.rows)/seconds, megabytes(scoot.bytes)/seconds), nil
}

func (c comparer) readFork(ctx context.Context, q query) (*forkRead, error) {
	read, err := readFork(ctx, c.extension, c.dir, q)
	if err != nil {
		return nil, fmt.Errorf("the fork: %w", err)
	}
	return read, nil
}

func (c comparer) readScoot(ctx context.Context, q query) (*scootRead, error) {
	read, err := readScoot(ctx, c.dir, q)
	if err != nil {
		return nil, fmt.Errorf("scoot: %w", err)
	}
	return read, nil
}

func median(d []time.Duration) time.Duration {
	s := slices.Sorted(slices.Values(d))
	return s[len(s)/2]
}

func rounded(d []time.Duration) []time.Duration {
	out := make([]time.Duration, len(d))
	for i := range d {
		out[i] = d[i].Round(time.Millisecond)
	}
	return out
}
