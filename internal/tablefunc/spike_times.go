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

// Compared is one read's row in a report that sets the bulk write beside
// today's: the middle of each write's times, how much shorter the bulk
// write's is, and each write's times summed over the rounds.
func Compared(today, bulk []time.Duration, todayTimes, bulkTimes Times) string {
	middle := func(times []time.Duration) time.Duration {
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
	sum := func(times []time.Duration) (all time.Duration) {
		for _, took := range times {
			all += took
		}
		return all
	}
	t, b := middle(today), middle(bulk)
	return fmt.Sprintf("%v | %v | %.1f%% | %s | %s", t.Round(time.Millisecond), b.Round(time.Millisecond), 100*(1-float64(b)/float64(t)),
		todayTimes.Row(sum(today)), bulkTimes.Row(sum(bulk)))
}

// ComparedHead is the heading of Compared's cells.
const ComparedHead = "today, middle | bulk, middle | shorter by | today: " + RowHead + " | bulk: " + RowHead

// ComparedRule is the rule under ComparedHead's cells.
const ComparedRule = "---|---|---|---|---|---|---|---|---|---|---"
