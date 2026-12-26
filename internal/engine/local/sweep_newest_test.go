package local_test

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
)

// Under duplicate_keys: newest a sweep compares the newest row of each key
// alone: an older version at the source is no difference. A late row is
// loaded, and the older version of another key that its range holds is not
// merged over that key's newer row (#321, sections 3 and 7).
func TestASweepUnderNewestComparesTheNewestRowOfEachKeyAndMergesNoOlderOne(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	versions(f, "(N'a1', N'v1', '2026-01-03T10:00:00'), (N'a1', N'v2', '2026-01-06T10:00:00'), (N'c1', N'v1', '2026-01-10T10:00:00')")
	dir := projectOf(t, f, map[string]string{"dst": newestPipeline(f, "changed_at")})
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)

	result, sink, err := sweep(t, f, dir)
	p := succeeded(t, result, err)
	if got := found(p); got != "2 compared, 0 missing, 0 different, 0 ranges" {
		t.Errorf("with two versions of a key at the source, the sweep found: %s", got)
	}
	for _, said := range saidOfSweep(sink, "dst") {
		if strings.Contains(said, "no effect") {
			t.Errorf("the log says: %s", said)
		}
	}
	if got := notes(f); got != "a1=v2 c1=v1" {
		t.Errorf("the target holds %s, want a1=v2 c1=v1", got)
	}

	// A late row, with the watermark value the older version of a1 has: the
	// range that reads it reads that version too.
	addVersions(f, "(N'b1', N'v1', '2026-01-03T10:00:00')")
	result, sink, err = sweep(t, f, dir)
	p = succeeded(t, result, err)
	if got := found(p); got != "3 compared, 1 missing, 0 different, 1 ranges" {
		t.Errorf("with a late row, the sweep found: %s", got)
	}
	says(t, closing(t, sink), "left out 1 row the target already holds or of a key that has a newer one", "the sweep compared 3 rows in ", ": 1 missing, 0 different, read again in 1 range")
	if got := notes(f); got != "a1=v2 b1=v1 c1=v1" {
		t.Errorf("after the sweep the target holds %s, want a1=v2 b1=v1 c1=v1", got)
	}
	// The two rows of the range and the row at the watermark are read; the
	// older version is left out.
	if got := summary(p); got != "3 2 1 null" {
		t.Errorf("the change summary is %s, want 3 2 1 null", got)
	}
	if got := watermarkOf(t, f, "dst"); got != "2026-01-10 10:00:00.000000" {
		t.Errorf("the watermark after the sweep is %s", got)
	}
	if exists(t, f, "scoot_load_dst") || exists(t, f, "scoot_load_dst$keys") {
		t.Error("a table is left beside the target")
	}

	again, _, err := sweep(t, f, dir)
	p = succeeded(t, again, err)
	if got := found(p); got != "3 compared, 0 missing, 0 different, 0 ranges" {
		t.Errorf("a second sweep found: %s", got)
	}
	if got := notes(f); got != "a1=v2 b1=v1 c1=v1" {
		t.Errorf("after a second sweep the target holds %s", got)
	}
}

// The same where a column override rounds the watermark column, so that two
// versions of a key look alike to the target: the newest is told by the
// source's own value, in the key table and among the rows a range brings in.
func TestASweepUnderNewestTellsTheNewestByTheSourcesValueWhereAnOverrideRounds(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	versions(f, "(N'a1', N'v1', '2026-01-03T10:00:00.300'), (N'a1', N'v2', '2026-01-03T10:00:00.400'), (N'c1', N'v1', '2026-01-10T10:00:00')")
	dir := projectOf(t, f, map[string]string{"dst": newestPipeline(f, "changed_at") + "columns:\n  changed_at:\n    type: datetime2(0)\n"})
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)
	if got := notes(f); got != "a1=v2 c1=v1" {
		t.Fatalf("the target holds %s, want a1=v2 c1=v1", got)
	}

	result, _, err := sweep(t, f, dir)
	p := succeeded(t, result, err)
	if got := found(p); got != "2 compared, 0 missing, 0 different, 0 ranges" {
		t.Errorf("with two versions that the target rounds to one value, the sweep found: %s", got)
	}

	// Two late versions of a key, which round to one value as well. The
	// range of the newer holds the older version of a1.
	addVersions(f, "(N'b1', N'v1', '2026-01-03T10:00:00.100'), (N'b1', N'v2', '2026-01-03T10:00:00.300')")
	result, _, err = sweep(t, f, dir)
	p = succeeded(t, result, err)
	if got := found(p); got != "3 compared, 1 missing, 0 different, 1 ranges" {
		t.Errorf("with a late row, the sweep found: %s", got)
	}
	if got := notes(f); got != "a1=v2 b1=v2 c1=v1" {
		t.Errorf("after the sweep the target holds %s, want a1=v2 b1=v2 c1=v1", got)
	}
	again, _, err := sweep(t, f, dir)
	p = succeeded(t, again, err)
	if got := found(p); got != "3 compared, 0 missing, 0 different, 0 ranges" {
		t.Errorf("a second sweep found: %s", got)
	}
	if got := notes(f); got != "a1=v2 b1=v2 c1=v1" {
		t.Errorf("after a second sweep the target holds %s", got)
	}
}

// A sweep sees every version the source holds. Two rows that tie for the
// newest of a key far back, and a key written in two ways far back, each fail
// it where the ordinary run before succeeded, with the target and the
// watermark as they were, and the error says that ordinary runs never saw
// both (#321, section 4).
func TestASweepUnderNewestFailsOnATieAndOnAKeyInTwoWaysFarBack(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		old  string
		says []string
	}{
		"a tie for the newest": {"(N'a1', N'x', '2026-01-03T10:00:00'), (N'a1', N'y', '2026-01-03T10:00:00')",
			[]string{"1 key with a tie for the newest row", "code 'a1' (2 rows)", "changed_at", "nothing was changed", "may never have seen these together"}},
		"a key written in two ways": {"(N'A1', N'x', '2026-01-03T10:00:00')",
			[]string{"1 key written in more than one way", "code 'A1'", "code 'a1'", "nothing was changed", "may never have seen these together"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := testdb.New(t)
			versions(f, "(N'a1', N'v1', '2026-01-01T10:00:00'), (N'c1', N'v1', '2026-01-10T10:00:00')")
			dir := projectOf(t, f, map[string]string{"dst": newestPipeline(f, "changed_at")})
			first, _, err := runIn(t, f, dir)
			succeeded(t, first, err)
			addVersions(f, c.old)
			ordinary, _, err := runIn(t, f, dir)
			succeeded(t, ordinary, err)
			before := loadStateOf(f, "dst")

			result, _, err := sweep(t, f, dir)
			p := failedPipeline(t, result, err, engine.FailCheckFailed)
			says(t, p.Error.Message, c.says...)
			if p.Sweep != nil || p.LoadMS != nil || p.ApplyMS != nil || p.RowsInserted != nil {
				t.Errorf("the pipeline run got further than the key table's tests: %+v, sweep %s", p, found(p))
			}
			if got := notes(f); got != "a1=v1 c1=v1" {
				t.Errorf("the target holds %s, want it as it was, a1=v1 c1=v1", got)
			}
			if got := loadStateOf(f, "dst"); strings.Join(got, "\n") != strings.Join(before, "\n") {
				t.Errorf("the load state is %q, want it as it was, %q", got, before)
			}
			if exists(t, f, "scoot_load_dst") || exists(t, f, "scoot_load_dst$keys") {
				t.Error("a table is left beside the target")
			}
			// Nothing is in the way of the next run.
			next, _, err := runIn(t, f, dir)
			succeeded(t, next, err)
		})
	}
}

// A NULL or a date far ahead in the watermark column fails a sweep under
// newest as it fails a run without one, which reads such a row every time:
// the error does not say that the runs before never saw it (#292, #304).
func TestANULLAndADateFarAheadFailASweepUnderNewestAsTheyFailAnyRun(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		row  string
		says []string
	}{
		"a NULL":           {"(N'b1', N'v1', NULL)", []string{"changed_at", "1 row holds NULL", "newest", "nothing was written"}},
		"a date far ahead": {"(N'b1', N'v1', '2062-01-01')", []string{"changed_at", "1 row", "2062-01-01", "newest", "nothing was written"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := testdb.New(t)
			versions(f, "(N'a1', N'v1', '2026-01-01T10:00:00'), (N'c1', N'v1', '2026-01-10T10:00:00')")
			dir := projectOf(t, f, map[string]string{"dst": newestPipeline(f, "changed_at")})
			first, _, err := runIn(t, f, dir)
			succeeded(t, first, err)
			before := loadStateOf(f, "dst")
			addVersions(f, c.row)

			ordinary, _, err := runIn(t, f, dir)
			says(t, failedPipeline(t, ordinary, err, engine.FailCheckFailed).Error.Message, c.says...)
			result, _, err := sweep(t, f, dir)
			p := failedPipeline(t, result, err, engine.FailCheckFailed)
			says(t, p.Error.Message, append(c.says, "a run without a sweep fails on it as well")...)
			if strings.Contains(p.Error.Message, "may never have seen") {
				t.Errorf("the error says the runs before never saw the row, which every run reads: %s", p.Error.Message)
			}
			if p.Sweep != nil || p.LoadMS != nil || p.RowsInserted != nil {
				t.Errorf("the pipeline run got further than its check: %+v, sweep %s", p, found(p))
			}
			if got := notes(f); got != "a1=v1 c1=v1" {
				t.Errorf("the target holds %s, want it as it was, a1=v1 c1=v1", got)
			}
			if got := loadStateOf(f, "dst"); strings.Join(got, "\n") != strings.Join(before, "\n") {
				t.Errorf("the load state is %q, want it as it was, %q", got, before)
			}
			if exists(t, f, "scoot_load_dst") || exists(t, f, "scoot_load_dst$keys") {
				t.Error("a table is left beside the target")
			}
		})
	}
}

// Where the key holds the watermark column the target keeps every version of
// a row, and a sweep finds one it lacks: under newest as under fail.
func TestASweepUnderNewestFindsAMissingVersionWhereTheKeyHoldsTheWatermarkColumn(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	versions(f, "(N'a1', N'v1', '2026-01-01T10:00:00'), (N'a1', N'v3', '2026-01-06T10:00:00'), (N'c1', N'v1', '2026-01-10T10:00:00')")
	f.Exec("ALTER TABLE " + f.Table("src") + " ALTER COLUMN changed_at datetime2(3) NOT NULL")
	dir := projectOf(t, f, map[string]string{"dst": mergePipeline(f, "src", "dst", "code", "changed_at") + "watermark: changed_at\nduplicate_keys: newest\n"})
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)
	if got := notes(f); got != "a1=v1 a1=v3 c1=v1" {
		t.Fatalf("the target holds %s, want every version", got)
	}
	// A version between the two, which no ordinary run reads.
	addVersions(f, "(N'a1', N'v2', '2026-01-03T10:00:00')")

	result, _, err := sweep(t, f, dir)
	p := succeeded(t, result, err)
	if got := found(p); got != "4 compared, 1 missing, 0 different, 1 ranges" {
		t.Errorf("the sweep found: %s", got)
	}
	if got := notes(f); got != "a1=v1 a1=v2 a1=v3 c1=v1" {
		t.Errorf("after the sweep the target holds %s, want a1=v1 a1=v2 a1=v3 c1=v1", got)
	}
	again, _, err := sweep(t, f, dir)
	p = succeeded(t, again, err)
	if got := found(p); got != "4 compared, 0 missing, 0 different, 0 ranges" {
		t.Errorf("a second sweep found: %s", got)
	}
}
