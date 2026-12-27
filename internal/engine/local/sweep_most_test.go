package local_test

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
)

// saidOfMost are the places in the run's output of the lines that say the
// sweep reads most of its source again.
func saidOfMost(sink *events) []int {
	var at []int
	for i, ev := range sink.list {
		if strings.Contains(ev.Message, "reads most of the source again") {
			at = append(at, i)
		}
	}
	return at
}

// A sweep whose ranges take in most of the source says so once, with how
// much, and names the full refresh. It says it before the ranges are read, as
// a line of the run's ordinary output, and then reads them and merges what it
// found all the same (#369).
func TestASweepOfRowsMissingAllOverTheSourceSaysItReadsMostOfItBeforeItDoes(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	dir := minutes(t, f, 1000)
	// 333 places with two rows between each and the next. 200 ranges leave 199
	// of those 332 gaps out and take in the other 133.
	f.Exec("DELETE FROM " + f.Table("dst") + " WHERE id % 3 = 0")

	result, sink, err := sweep(t, f, dir)
	p := succeeded(t, result, err)
	if got := found(p); got != "1000 compared, 333 missing, 0 different, 200 ranges" {
		t.Errorf("the sweep found: %s", got)
	}
	// The 599 rows of the ranges, and the newest row.
	if got := summary(p); got != "600 334 1 null" {
		t.Errorf("the change summary is %s, want 600 334 1 null", got)
	}
	at := saidOfMost(sink)
	if len(at) != 1 {
		t.Fatalf("the run says %d times that it reads most of the source, want once: %q", len(at), saidOfSweep(sink, "dst"))
	}
	line := sink.list[at[0]]
	says(t, line.Message, ": 599 of the 1,000 rows of ", "a full refresh (--full-refresh) would probably be quicker")
	if line.Level != engine.LevelInfo {
		t.Errorf("the line is of level %s, want %s", line.Level, engine.LevelInfo)
	}
	for i, ev := range sink.list {
		if ev.Event == engine.EventStageFinished && i < at[0] {
			t.Errorf("the line comes after a stage finished: %s", ev.Message)
		}
	}
	nothingLeftToFind(t, f, dir, 1000)
}

// Rows missing together, as after an outage, are one range with little more
// than what was found in it, and the run says nothing of a full refresh. Nor
// does it where the rows missing lie far apart in ranges of their own, or
// where nothing is missing (#369).
func TestASweepOfRowsMissingTogetherSaysNothingOfReadingMostOfTheSource(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	dir := minutes(t, f, 1000)
	for _, c := range []struct{ missing, found string }{
		{"id BETWEEN 301 AND 500", "1000 compared, 200 missing, 0 different, 1 ranges"},
		{"id % 100 = 50", "1000 compared, 10 missing, 0 different, 10 ranges"},
		{"1 = 0", "1000 compared, 0 missing, 0 different, 0 ranges"},
	} {
		f.Exec("DELETE FROM " + f.Table("dst") + " WHERE " + c.missing)
		result, sink, err := sweep(t, f, dir)
		if got := found(succeeded(t, result, err)); got != c.found {
			t.Errorf("%s: the sweep found: %s, want %s", c.missing, got, c.found)
		}
		if at := saidOfMost(sink); len(at) != 0 {
			t.Errorf("%s: the run says: %s", c.missing, sink.list[at[0]].Message)
		}
	}
}

// How much a range takes in counts the rows that share a watermark value with
// a found row, which are read with it, and not only those between two found
// rows (#369).
func TestTheRowsOfASharedWatermarkValueCountTowardsWhatASweepReadsAgain(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	dir := minutes(t, f, 1000)
	// Rows 101 to 700 were all written in one statement.
	for _, table := range []string{"src", "dst"} {
		f.Exec("UPDATE " + f.Table(table) + " SET changed_at = '2026-01-01T01:41:00' WHERE id BETWEEN 101 AND 700")
	}
	f.Exec("DELETE FROM " + f.Table("dst") + " WHERE id = 250")

	result, sink, err := sweep(t, f, dir)
	p := succeeded(t, result, err)
	// The 600 rows of that value, and the newest row.
	if got := summary(p); got != "601 2 1 null" {
		t.Errorf("the change summary is %s, want 601 2 1 null", got)
	}
	at := saidOfMost(sink)
	if len(at) != 1 {
		t.Fatalf("the run says %d times that it reads most of the source, want once: %q", len(at), saidOfSweep(sink, "dst"))
	}
	says(t, sink.list[at[0]].Message, ": 600 of the 1,000 rows of ")
}

// A full refresh skips a protected pipeline, so the line does not send its
// author to one without saying so (#369).
func TestASweepOfAProtectedPipelineSaysThatAFullRefreshSkipsIt(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	changedRows(f, "(1, N'a', '2026-01-01'), (2, N'a', '2026-01-02'), (3, N'a', '2026-01-03'), (4, N'a', '2026-01-04')")
	dir := projectOf(t, f, map[string]string{"dst": watermarkPipeline(f, "src", "dst", "changed_at") + "protected: true\n"})
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)
	f.Exec("DELETE FROM " + f.Table("dst") + " WHERE id IN (1, 3)")

	result, sink, err := sweep(t, f, dir)
	succeeded(t, result, err)
	at := saidOfMost(sink)
	if len(at) != 0 {
		t.Errorf("two rows of four, in a range each, are not most of them: %s", sink.list[at[0]].Message)
	}

	// Rows 1 to 3 are one range now.
	f.Exec("DELETE FROM " + f.Table("dst") + " WHERE id IN (1, 2, 3)")
	result, sink, err = sweep(t, f, dir)
	succeeded(t, result, err)
	if at = saidOfMost(sink); len(at) != 1 {
		t.Fatalf("the run says %d times that it reads most of the source, want once: %q", len(at), saidOfSweep(sink, "dst"))
	}
	says(t, sink.list[at[0]].Message, ": 3 of the 4 rows of ", "but skips this pipeline, which is protected")
}
