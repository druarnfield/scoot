package local_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/testdb"
)

// A sweep counts as late every row it loads from below the recorded
// watermark, with an overlap and with none, and says how far below the
// furthest was. A row a range read again that the target already held is not
// late. It gives no late-row warning, however far that was (#321, section 7).
func TestASweepCountsTheLateRowsItLoadsWithAnOverlapAndWithNone(t *testing.T) {
	t.Parallel()
	for _, overlap := range []string{"1 day", ""} {
		t.Run("overlap "+overlap, func(t *testing.T) {
			t.Parallel()
			f := testdb.New(t)
			tenDays(t, f)
			dir := projectOf(t, f, map[string]string{"dst": overlapPipeline(f, "src", "dst", "changed_at", overlap)})
			step := func(when, want, says string) {
				t.Helper()
				result, sink, err := sweep(t, f, dir)
				succeeded(t, result, err)
				if got := lateIn(t, f, dir, result, "dst"); got != want {
					t.Errorf("%s: late rows %s, want %s", when, got, want)
				}
				message := closing(t, sink)
				if says == "" && strings.Contains(message, "below the watermark") || !strings.Contains(message, says) {
					t.Errorf("%s: the closing line is %q, want it to say %q", when, message, says)
				}
				if got := lateWarnings(sink); len(got) != 0 {
					t.Errorf("%s: warned: %q", when, got)
				}
			}
			// Counted, and none were late: not the same as not counted.
			step("nothing to find", "0 by null", "")
			// Four days below the watermark, at the very value row 6 has: the
			// range reads row 6 again, which the target holds.
			f.Exec("INSERT INTO " + f.Table("src") + " VALUES (11, N'a', '2026-01-06T10:00:00')")
			step("a row four days below", "1 by 345600", "; 1 row arrived below the watermark, the furthest by 96h0m")
			step("the same rows again", "0 by null", "")
			// A row the target had lost counts too, as the owner accepted.
			f.Exec("DELETE FROM " + f.Table("dst") + " WHERE id IN (2, 3)")
			step("two rows the target had lost", "2 by 691200", "; 2 rows arrived below the watermark, the furthest by 192h0m")
			if got := idsIn(f, "dst"); got != "1a 2a 3a 4a 5a 6a 7a 8a 9a 10a 11a" {
				t.Errorf("the target holds %s", got)
			}
		})
	}
}

// A rowversion counts its late rows under a sweep and has no furthest: the
// difference of two of them says nothing.
func TestASweepOnARowversionCountsItsLateRowsAndHasNoFurthest(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, note nvarchar(5) NOT NULL, ver rowversion)")
	for id := 1; id <= 4; id++ {
		f.Exec(fmt.Sprintf("INSERT INTO %s (id, note) VALUES (%d, N'a')", f.Table("src"), id))
	}
	dir := projectOf(t, f, map[string]string{"dst": watermarkPipeline(f, "src", "dst", "ver")})
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)
	f.Exec("DELETE FROM " + f.Table("dst") + " WHERE id IN (1, 2)")
	for _, want := range []struct{ late, says string }{{"2 by null", "; 2 rows arrived below the watermark"}, {"0 by null", ""}} {
		result, sink, err := sweep(t, f, dir)
		succeeded(t, result, err)
		if got := lateIn(t, f, dir, result, "dst"); got != want.late {
			t.Errorf("late rows %s, want %s", got, want.late)
		}
		message := closing(t, sink)
		if want.says == "" && strings.Contains(message, "below the watermark") || !strings.Contains(message, want.says) || strings.Contains(message, "furthest") {
			t.Errorf("the closing line is %q, want it to say %q and no furthest", message, want.says)
		}
	}
}

// A rowversion is given when a row is written and not when it is committed, so
// a row committed after a later one was read is below the watermark, and no
// overlap can be declared for it: ordinary runs lose it. A sweep finds it
// (#321, section 6). The source's database gives readers the last committed
// version of a row, so that the run does not wait for the open transaction.
func TestASweepFindsARowThatARowversionsCommitOrderLost(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	src := testdb.NewDatabase(t)
	setSnapshot(t, src, "ON")
	execute(t, src, "CREATE TABLE dbo.orders (id int NOT NULL, note nvarchar(5) NOT NULL, ver rowversion)")
	execute(t, src, "INSERT INTO dbo.orders (id, note) VALUES (1, N'a')")
	dir := writeProject(t, map[string]string{
		"scoot_project.yaml": f.ProjectFile(),
		"sources/src.yaml":   strings.Replace(f.SourceFile(), "database: "+testdb.Database(), "database: "+src.Database(), 1),
		"pipelines/dst.yaml": "source: src\ntable: dbo.orders\ntarget: " + f.Table("dst") + "\nstrategy: merge\nkey: [id]\nwatermark: ver\n",
	})
	// Row 2 is written first and committed last.
	open, err := src.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer open.Rollback()
	if _, err := open.Exec(t.Context(), "INSERT INTO dbo.orders (id, note) VALUES (2, N'a')"); err != nil {
		t.Fatal(err)
	}
	execute(t, src, "INSERT INTO dbo.orders (id, note) VALUES (3, N'a')")
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)
	recorded := watermarkOf(t, f, "dst")
	if err := open.Commit(); err != nil {
		t.Fatal(err)
	}
	ordinary, _, err := runIn(t, f, dir)
	succeeded(t, ordinary, err)
	if got := idsIn(f, "dst"); got != "1a 3a" {
		t.Fatalf("after an ordinary run the target holds %s, want 1a 3a: the row is not lost, and the test proves nothing", got)
	}

	result, _, err := sweep(t, f, dir)
	p := succeeded(t, result, err)
	if got := found(p); got != "3 compared, 1 missing, 0 different, 1 ranges" {
		t.Errorf("the sweep found: %s", got)
	}
	if got := idsIn(f, "dst"); got != "1a 2a 3a" {
		t.Errorf("after the sweep the target holds %s, want 1a 2a 3a", got)
	}
	if got := lateIn(t, f, dir, result, "dst"); got != "1 by null" {
		t.Errorf("late rows %s, want 1 by null", got)
	}
	if got := watermarkOf(t, f, "dst"); got != recorded {
		t.Errorf("the watermark after the sweep is %s, and was %s", got, recorded)
	}
}

// How far below the furthest was is told by the source's value where an
// override rounds the watermark column, under a sweep as on any run.
func TestASweepTellsHowLateARowWasByTheSourcesValueUnderAnOverride(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, note nvarchar(5) NOT NULL, mark decimal(9,3) NOT NULL); INSERT INTO " + f.Table("src") + " VALUES (1, N'a', 100.250), (2, N'a', 50.500)")
	dir := projectOf(t, f, map[string]string{"dst": watermarkPipeline(f, "src", "dst", "mark") + "columns:\n  mark:\n    type: decimal(9,0)\n"})
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (3, N'a', 40.125)")
	for _, want := range []string{"1 by 60.125", "0 by null"} {
		result, _, err := sweep(t, f, dir)
		succeeded(t, result, err)
		if got := lateIn(t, f, dir, result, "dst"); got != want {
			t.Errorf("late rows %s, want %s", got, want)
		}
	}
}
