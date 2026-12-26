package local_test

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
)

// notAtSource is the count of a pipeline run's sweep, which has to have
// compared.
func notAtSource(t *testing.T, p engine.PipelineResult) int64 {
	t.Helper()
	if p.Sweep == nil {
		t.Fatalf("%s: no comparison was made", p.Pipeline)
	}
	return p.Sweep.NotAtSource
}

// warnedOfNotAtSource are the warnings about rows the source no longer has.
func warnedOfNotAtSource(sink *events) []string {
	var warned []string
	for _, message := range warningsIn(sink) {
		if strings.Contains(message, "the source no longer has") {
			warned = append(warned, message)
		}
	}
	return warned
}

// Rows deleted at the source are counted in a warning and in the result,
// whatever their watermark value, and stay: the run succeeds, and the target
// holds the source's rows and those counted (#321, section 5).
func TestASweepCountsTheRowsTheSourceNoLongerHasAndKeepsThem(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	dir := tenDays(t, f)
	src := f.Table("src")
	// Two below the start of the ordinary read and one inside it, a row that
	// arrived late, and a row of the target with no watermark value.
	f.Exec("DELETE FROM " + src + " WHERE id IN (2, 4, 9); INSERT INTO " + src + " VALUES (11, N'a', '2026-01-05T12:00:00')")
	f.Exec("INSERT INTO " + f.Table("dst") + " (id, note, changed_at) VALUES (12, N'x', NULL)")

	for _, when := range []string{"the sweep", "a second sweep"} {
		result, sink, err := sweep(t, f, dir)
		p := succeeded(t, result, err)
		if got := notAtSource(t, p); got != 4 {
			t.Errorf("%s counted %d rows the source no longer has, want 4", when, got)
		}
		if got := idsIn(f, "dst"); got != "1a 2a 3a 4a 5a 6a 7a 8a 9a 10a 11a 12x" {
			t.Errorf("after %s the target holds %s, want every row it held and row 11", when, got)
		}
		if got, want := rowsIn(t, f, "dst"), rowsIn(t, f, "src")+4; got != want {
			t.Errorf("after %s the target holds %d rows, want the source's and the 4 counted, %d", when, got, want)
		}
		want := p.Target + " holds 4 rows whose key the source no longer has: they were deleted or purged there, or their key was changed; they stay"
		if got := warnedOfNotAtSource(sink); len(got) != 1 || got[0] != want {
			t.Errorf("%s warned %q, want %q", when, got, want)
		}
	}
	if kinds := loadStateOf(f, "dst"); len(kinds) != 1 {
		t.Errorf("the count is load state: %q", kinds)
	}
}

// A key changed at the source is two things at once: a missing row, which is
// loaded under its new key, and one the source no longer has, which stays
// beside it under the old one.
func TestASweepLoadsAChangedKeyAndCountsTheOldOneOnce(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	dir := tenDays(t, f)
	f.Exec("UPDATE " + f.Table("src") + " SET id = 30 WHERE id = 3")

	result, sink, err := sweep(t, f, dir)
	p := succeeded(t, result, err)
	if got := found(p); got != "10 compared, 1 missing, 0 different, 1 ranges" {
		t.Errorf("the sweep found: %s", got)
	}
	if got := notAtSource(t, p); got != 1 {
		t.Errorf("the sweep counted %d rows the source no longer has, want 1", got)
	}
	if got := idsIn(f, "dst"); got != "1a 2a 3a 4a 5a 6a 7a 8a 9a 10a 30a" {
		t.Errorf("after the sweep the target holds %s, want the row under both keys", got)
	}
	want := p.Target + " holds 1 row whose key the source no longer has: it was deleted or purged there, or its key was changed; it stays"
	if got := warnedOfNotAtSource(sink); len(got) != 1 || got[0] != want {
		t.Errorf("the sweep warned %q, want %q", got, want)
	}
}

// Keys are told apart as the target compares them: one that the source now
// writes in another case, or with spaces at its end, is not one the source no
// longer has. Every column of the key counts.
func TestASweepCountsNoKeyThatDiffersOnlyAsTheTargetsCollationIgnores(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	src := f.Table("src")
	f.Exec("CREATE TABLE " + src + " (code nvarchar(10) COLLATE Latin1_General_BIN2 NOT NULL, line int NOT NULL, note nvarchar(5) NOT NULL, changed_at datetime2(3) NOT NULL)")
	f.Exec("INSERT INTO " + src + " VALUES (N'a1', 1, N'a', '2026-01-01T10:00:00'), (N'b1', 1, N'a', '2026-01-02T10:00:00'), (N'c1', 1, N'a', '2026-01-03T10:00:00')," +
		" (N'c1', 2, N'a', '2026-01-04T10:00:00'), (N'd1', 1, N'a', '2026-01-10T10:00:00')")
	dir := projectOf(t, f, map[string]string{"dst": mergePipeline(f, "src", "dst", "code", "line") + "watermark: changed_at\n"})
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)
	f.Exec("UPDATE " + src + " SET code = N'A1' WHERE code = N'a1'; UPDATE " + src + " SET code = N'b1  ' WHERE code = N'b1'")

	result, sink, err := sweep(t, f, dir)
	p := succeeded(t, result, err)
	if got := notAtSource(t, p); got != 0 {
		t.Errorf("the sweep counted %d rows the source no longer has, want 0", got)
	}
	if got := warnedOfNotAtSource(sink); len(got) != 0 {
		t.Errorf("the sweep warned %q", got)
	}

	// The other line of the same code is still there, and this one is gone.
	f.Exec("DELETE FROM " + src + " WHERE code = N'c1' AND line = 2")
	result, _, err = sweep(t, f, dir)
	p = succeeded(t, result, err)
	if got := notAtSource(t, p); got != 1 {
		t.Errorf("with one line of a code deleted the sweep counted %d rows, want 1", got)
	}
	if got := rowsIn(t, f, "dst"); got != 5 {
		t.Errorf("the target holds %d rows, want the 5 it held", got)
	}
}

// With nothing gone the count is zero and there is no warning. A pipeline run
// that compared nothing has no count, whether no sweep was asked for or it
// had no effect, and says nothing of rows the source no longer has.
func TestTheCountOfRowsTheSourceNoLongerHasIsZeroOrAbsent(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	dir := tenDays(t, f)
	result, sink, err := sweep(t, f, dir)
	if got := notAtSource(t, succeeded(t, result, err)); got != 0 {
		t.Errorf("with nothing gone the sweep counted %d", got)
	}
	if got := warnedOfNotAtSource(sink); len(got) != 0 {
		t.Errorf("with nothing gone the sweep warned %q", got)
	}

	f.Exec("DELETE FROM " + f.Table("src") + " WHERE id = 2")
	plain := projectOf(t, f, map[string]string{"dst": mergePipeline(f, "src", "dst", "id")})
	for name, run := range map[string]func() (engine.RunResult, *events, error){
		"a run with no sweep":                      func() (engine.RunResult, *events, error) { return runIn(t, f, dir) },
		"a sweep of a merge that has no watermark": func() (engine.RunResult, *events, error) { return sweep(t, f, plain) },
	} {
		result, sink, err := run()
		if p := succeeded(t, result, err); p.Sweep != nil {
			t.Errorf("%s has a count: %+v", name, *p.Sweep)
		}
		if got := warnedOfNotAtSource(sink); len(got) != 0 {
			t.Errorf("%s warned %q", name, got)
		}
	}
}
