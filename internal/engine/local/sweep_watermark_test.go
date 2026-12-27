package local_test

import (
	"testing"

	"github.com/druarnfield/scoot/internal/testdb"
)

// A source that lost its newest row has none at or past the start of the
// ordinary read, and a sweep still loads a late row by a range. The watermark
// stays where it was, as an ordinary run leaves it: it is not taken from the
// range (#321, section 9).
func TestASweepThatReadsOnlyARangeLeavesTheWatermarkWhereItWas(t *testing.T) {
	t.Parallel()
	for name, more := range map[string]string{"one row for each key": "", "the newest row of each key": "duplicate_keys: newest\n"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			onEachSource(t, func(t *testing.T, s crossedSource) {
				s.add(1, "v1", s.at(3, "10:00:00"))
				s.add(2, "v1", s.at(10, "10:00:00"))
				dir := s.project("table: "+s.table, more)
				s.run(dir, false)
				s.exec("DELETE FROM " + s.table + " WHERE code = 2")
				s.add(3, "v1", s.at(5, "12:00:00"))
				const recorded = "2026-01-10 10:00:00.000000"
				s.run(dir, false)
				if got := watermarkOf(t, s.f, "dst"); got != recorded {
					t.Fatalf("the watermark after an ordinary run is %s, want %s", got, recorded)
				}

				p, _ := s.run(dir, true)
				if got := found(p); got != "2 compared, 1 missing, 0 different, 1 ranges" {
					t.Errorf("the sweep found: %s", got)
				}
				s.holds("after the sweep", "1=v1 2=v1 3=v1")
				if got := watermarkOf(t, s.f, "dst"); got != recorded {
					t.Errorf("the watermark after the sweep is %s, want %s", got, recorded)
				}
			})
		})
	}
}

// So does a sweep past a rowversion.
func TestASweepThatReadsOnlyARangeLeavesARowversionWhereItWas(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, note nvarchar(5) NOT NULL, ver rowversion)")
	for _, id := range []string{"1", "2"} {
		f.Exec("INSERT INTO " + f.Table("src") + " (id, note) VALUES (" + id + ", N'a')")
	}
	dir := projectOf(t, f, map[string]string{"dst": watermarkPipeline(f, "src", "dst", "ver")})
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)
	recorded := watermarkOf(t, f, "dst")
	f.Exec("DELETE FROM " + f.Table("src") + " WHERE id = 2; DELETE FROM " + f.Table("dst") + " WHERE id = 1")

	result, _, err := sweep(t, f, dir)
	p := succeeded(t, result, err)
	if got := found(p); got != "1 compared, 1 missing, 0 different, 1 ranges" {
		t.Errorf("the sweep found: %s", got)
	}
	if got := idsIn(f, "dst"); got != "1a 2a" {
		t.Errorf("after the sweep the target holds %s, want 1a 2a", got)
	}
	if got := watermarkOf(t, f, "dst"); got != recorded {
		t.Errorf("the watermark after the sweep is %s, and was %s", got, recorded)
	}
}
