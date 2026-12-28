package tablefunc

import (
	"fmt"
	"sync/atomic"
	"time"
)

// SPIKE (#433): where the hand-off's time goes. Counted for every Run in the
// process, so a measurement takes the difference of two readings around the
// read it times.
var spent struct {
	write, starved, blocked, rows, batches atomic.Int64
}

// Times is what the hand-off has taken so far, over every Run.
type Times struct {
	// Write is the time spent writing batches into DuckDB's chunks.
	Write time.Duration
	// Starved is how long the function waited for a batch: DuckDB was ready
	// and the kind's reader was not.
	Starved time.Duration
	// Blocked is how long a filler waited to hand a batch over: the queue
	// was full, so DuckDB was the slower side.
	Blocked time.Duration
	Rows    int64
	Batches int64
}

// Took reads the times so far.
func Took() Times {
	return Times{
		Write:   time.Duration(spent.write.Load()),
		Starved: time.Duration(spent.starved.Load()),
		Blocked: time.Duration(spent.blocked.Load()),
		Rows:    spent.rows.Load(),
		Batches: spent.batches.Load(),
	}
}

// Since is the times between an earlier reading and this one.
func (t Times) Since(before Times) Times {
	return Times{t.Write - before.Write, t.Starved - before.Starved, t.Blocked - before.Blocked, t.Rows - before.Rows, t.Batches - before.Batches}
}

// Plus adds two readings.
func (t Times) Plus(u Times) Times {
	return Times{t.Write + u.Write, t.Starved + u.Starved, t.Blocked + u.Blocked, t.Rows + u.Rows, t.Batches + u.Batches}
}

// Row is the times as cells of a Markdown table, beside the wall time of the
// reads they were taken over: the write, its share of the wall time, the
// function's wait and the filler's wait.
func (t Times) Row(wall time.Duration) string {
	share := func(d time.Duration) string {
		if wall <= 0 {
			return "-"
		}
		return fmt.Sprintf("%.1f%%", 100*float64(d)/float64(wall))
	}
	return fmt.Sprintf("%v | %s | %v (%s) | %v (%s)", t.Write.Round(time.Millisecond), share(t.Write),
		t.Starved.Round(time.Millisecond), share(t.Starved), t.Blocked.Round(time.Millisecond), share(t.Blocked))
}

// RowHead is the heading of Row's cells.
const RowHead = "write | write's share of the wall time | function waited for a batch | reader waited on a full queue"

// Writes are the writes a measurement takes in one run: today's, candidate
// A and candidate B, by the name SetWrite knows each by.
var Writes = []string{"", "bulk", "direct"}

// Measured is the reads of one table by each of Writes.
type Measured struct {
	Took  [len3][]time.Duration
	Times [len3]Times
}

const len3 = 3

// Add records one read by Writes[write].
func (m *Measured) Add(write int, took time.Duration, times Times) {
	m.Took[write] = append(m.Took[write], took)
	m.Times[write] = m.Times[write].Plus(times)
}

func middle(times []time.Duration) time.Duration {
	sorted := append([]time.Duration(nil), times...)
	for i := range sorted {
		for j := i + 1; j < len(sorted); j++ {
			if sorted[j] < sorted[i] {
				sorted[i], sorted[j] = sorted[j], sorted[i]
			}
		}
	}
	return sorted[len(sorted)/2]
}

// Middle is the middle one of the times of Writes[write].
func (m *Measured) Middle(write int) time.Duration { return middle(m.Took[write]) }

// Rows are the table's rows in a report: one for each write, with the
// middle of its times, how much shorter that is than today's, and its write
// and waits summed over the rounds. lead is the cells that name the table.
func (m *Measured) Rows(lead string) string {
	names := [len3]string{"today", "A, bulk", "B, the batch is the chunk"}
	var rows string
	for write := range Writes {
		var all time.Duration
		for _, took := range m.Took[write] {
			all += took
		}
		shorter := "-"
		if write > 0 {
			shorter = fmt.Sprintf("%.1f%%", 100*(1-float64(m.Middle(write))/float64(m.Middle(0))))
		}
		rows += fmt.Sprintf("| %s | %s | %v | %s | %s |\n", lead, names[write], m.Middle(write).Round(time.Millisecond), shorter, m.Times[write].Row(all))
	}
	return rows
}

// MeasuredHead is the heading of Rows' cells after the lead, and
// MeasuredRule the rule under them.
const (
	MeasuredHead = "write | middle | shorter than today's by | " + RowHead
	MeasuredRule = "---|---|---|---|---|---|---"
)
