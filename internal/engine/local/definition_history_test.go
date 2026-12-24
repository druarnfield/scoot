package local_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// entriesOf is the definition history of a pipeline's target, newest first.
func entriesOf(t *testing.T, f *testdb.Fixture, dir, pipeline string) []engine.DefinitionEntry {
	t.Helper()
	entries := historyOf(t, f, dir, pipeline, 1).DefinitionHistory
	for i, e := range entries {
		if want := int64(len(entries) - i); e.Entry != want {
			t.Errorf("entry %d is numbered %d, want %d", i, e.Entry, want)
		}
	}
	return entries
}

// entryChanges is what an entry shows as changed, in one line.
func entryChanges(e engine.DefinitionEntry) string {
	if e.ComparedWith == nil {
		return fmt.Sprintf("not compared, %d changes", len(e.Changes))
	}
	side := func(s *engine.DefinitionEntrySide) string {
		switch {
		case s == nil:
			return "-"
		case s.Type == nil:
			return "[" + strings.Join(s.ClusteredIndex, " ") + "]"
		}
		return fmt.Sprintf("%s from %s", *s.Type, text(s.SourceType))
	}
	var out []string
	for _, c := range e.Changes {
		out = append(out, fmt.Sprintf("%s %s: %s > %s", c.Change, text(c.Column), side(c.From), side(c.To)))
	}
	return strings.Join(out, "; ")
}

// holdsTheLiveDefinition checks an entry against the table as SQL Server
// describes it.
func holdsTheLiveDefinition(t *testing.T, f *testdb.Fixture, e engine.DefinitionEntry, table string) {
	t.Helper()
	var got, want []string
	line := func(name, typ, collation string, nullable bool) string {
		if collation != "" && (strings.HasPrefix(typ, "char(") || strings.HasPrefix(typ, "varchar(")) {
			typ += " COLLATE " + collation
		}
		return fmt.Sprintf("%s %s null=%v", name, typ, nullable)
	}
	for _, c := range e.Columns {
		got = append(got, line(c.Column, c.Type, "", c.Nullable))
		if c.SourceType == nil {
			t.Errorf("column %s has no source type", c.Column)
		}
	}
	for _, row := range f.Query("SELECT name, system_type_name, collation_name, is_nullable FROM sys.dm_exec_describe_first_result_set(N'SELECT * FROM " + f.Table(table) + "', NULL, 0) ORDER BY column_ordinal") {
		want = append(want, line(mssql.String(row[0]), mssql.String(row[1]), mssql.String(row[2]), mssql.Bool(row[3])))
	}
	if !slices.Equal(got, want) {
		t.Errorf("the entry holds\n%s\nand the table\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	index := "heap"
	if e.ClusteredIndex != nil {
		index = "scoot_clustered: " + strings.Join(e.ClusteredIndex, ", ") + asScootWrites
	}
	if live := clusteredOn(t, f, table); index != live {
		t.Errorf("the entry's clustered index is %s, and the table's %s", index, live)
	}
}

func writePipeline(t *testing.T, dir, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "pipelines", name+".yaml"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// Every successful pipeline run that leaves the target with another
// definition, or reads a column of another source type, writes one entry that
// holds what the target then has. Any other writes none (spec #265, section
// 7, and ticket #276).
func TestEachChangeOfATargetsDefinitionIsOneEntryOfItsHistory(t *testing.T) {
	t.Parallel()
	const begins = "not compared, 0 changes"
	type step struct {
		name string
		// source is run before the pipeline run; %[1]s is the source table.
		source string
		// index and overrides are written into the pipeline file when they are
		// not empty, and stay for the steps after.
		index, overrides string
		// drop drops the target by hand first.
		drop, fullRefresh bool
		// entry is what the new entry shows; empty for no new entry.
		entry string
	}
	const (
		table = "CREATE TABLE %[1]s (period int NULL, code varchar(8) COLLATE Greek_CI_AS NULL, region nvarchar(8) NULL, amount int NOT NULL); INSERT INTO %[1]s VALUES (1, 'a', N'north', 10)"
		// The columns in another order, and names in another case.
		reordered = "DROP TABLE %[1]s; CREATE TABLE %[1]s (AMOUNT int NOT NULL, region nvarchar(8) NULL, Code varchar(8) COLLATE Greek_CI_AS NULL, Period int NULL); INSERT INTO %[1]s VALUES (10, N'north', 'a', 1)"
		overrides = "columns:\n  region: {type: varchar(20)}\n"
	)
	same := []step{
		{name: "a first run", source: table, index: "clustered_index: [period]\n", overrides: overrides, entry: begins},
		{name: "nothing changed"},
		{name: "another column order and case", source: reordered},
		{name: "a changed source type", source: "ALTER TABLE %[1]s ALTER COLUMN region nvarchar(12) NULL",
			entry: "source_type_changed region: varchar(20) COLLATE {default} from nvarchar(8) > varchar(20) COLLATE {default} from nvarchar(12)"},
		{name: "an added column", source: "ALTER TABLE %[1]s ADD channel smallint NULL",
			entry: "column_added channel: - > smallint from smallint"},
		{name: "a changed clustered index", index: "clustered_index: [code, period]\n",
			entry: "clustered_index_changed null: [period] > [code period]"},
		{name: "a full refresh with nothing changed", fullRefresh: true},
		{name: "a changed type, by a full refresh", source: "ALTER TABLE %[1]s ALTER COLUMN amount bigint NOT NULL", fullRefresh: true,
			entry: "type_changed AMOUNT: int from int > bigint from bigint"},
		{name: "the target dropped by hand", drop: true},
		{name: "a removed clustered index", index: "#\n", entry: "clustered_index_changed null: [code period] > -"},
	}
	// Under append and group replace an empty extract leaves the changes
	// waiting, and the entry too.
	inPlace := append(slices.Clone(same),
		step{name: "an empty extract with changes waiting", source: "DELETE FROM %[1]s; ALTER TABLE %[1]s ADD note nvarchar(30) NULL", index: "clustered_index: [period]\n"},
		step{name: "rows again", source: "INSERT INTO %[1]s (Period, AMOUNT) VALUES (2, 20)",
			entry: "column_added note: - > nvarchar(30) from nvarchar(30); clustered_index_changed null: - > [Period]"},
	)
	full := append(slices.Clone(same),
		step{name: "an empty extract that is allowed, with a change", source: "DELETE FROM %[1]s; ALTER TABLE %[1]s DROP COLUMN channel",
			entry: "column_removed channel: smallint from smallint > -"},
	)
	for _, c := range []struct {
		name     string
		pipeline func(f *testdb.Fixture) string
		steps    []step
	}{
		{"full", func(f *testdb.Fixture) string { return fullPipeline(f, "src", "dst") + "allow_empty: true\n" }, full},
		{"append", func(f *testdb.Fixture) string { return appendPipeline(f, "src", "dst") }, inPlace},
		{"group replace", func(f *testdb.Fixture) string { return groupReplacePipeline(f, "src", "dst", "period") }, inPlace},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := testdb.New(t)
			dir := projectOf(t, f, map[string]string{"dst": c.pipeline(f)})
			collation := mssql.String(one(t, f, "SELECT CAST(DATABASEPROPERTYEX(DB_NAME(), 'Collation') AS nvarchar(128))"))
			var index, overrides string
			var seen int
			for _, s := range c.steps {
				if s.source != "" {
					f.Exec(fmt.Sprintf(s.source, f.Table("src")))
				}
				if s.drop {
					f.Exec("DROP TABLE " + f.Table("dst"))
				}
				if s.index != "" {
					index = s.index
				}
				if s.overrides != "" {
					overrides = s.overrides
				}
				writePipeline(t, dir, "dst", c.pipeline(f)+index+overrides)
				result, _, err := runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir, FullRefresh: s.fullRefresh}, nil)
				succeeded(t, result, err)

				entries := entriesOf(t, f, dir, "dst")
				holdsTheLiveDefinition(t, f, entries[0], "dst")
				if s.entry == "" {
					if len(entries) != seen {
						t.Fatalf("%s: a new entry shows %s; want none", s.name, entryChanges(entries[0]))
					}
					continue
				}
				seen++
				if len(entries) != seen {
					t.Fatalf("%s: %d entries, want %d", s.name, len(entries), seen)
				}
				last := entries[0]
				// Which case a name is in depends on the strategy: the check
				// against the table holds it.
				if want := strings.ReplaceAll(s.entry, "{default}", collation); !strings.EqualFold(entryChanges(last), want) {
					t.Errorf("%s: the entry shows\n%s\nwant\n%s", s.name, entryChanges(last), want)
				}
				if last.RunID != result.RunID || parsed(t, &last.RecordedAt).IsZero() || last.Unreadable != nil {
					t.Errorf("%s: the entry is of run %s at %s, unreadable %s; want run %s", s.name, last.RunID, last.RecordedAt, text(last.Unreadable), result.RunID)
				}
			}
		})
	}
}

// The entry is of what the target has, even where it is the first and the
// extract is empty: the changes that wait for rows are not in it.
func TestAFirstEntryMadeByAnEmptyExtractHoldsWhatTheTargetHas(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	sales(f, "(1, N'north', 10)")
	dir := projectOf(t, f, map[string]string{"dst": indexedBy(appendPipeline(f, "src", "dst"), "period")})
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)
	// As an engine too old to keep a definition history leaves its target.
	f.Exec("DELETE FROM _scoot.definition_history WHERE project = N'" + f.Project + "'")
	if h := historyOf(t, f, dir, "dst", 0); h.DefinitionHistory == nil || len(h.DefinitionHistory) != 0 {
		t.Fatalf("the definition history is %#v, want an empty list", h.DefinitionHistory)
	}

	restate(f, "")
	f.Exec("ALTER TABLE " + f.Table("src") + " ADD channel int NULL")
	writePipeline(t, dir, "dst", indexedBy(appendPipeline(f, "src", "dst"), "region"))
	second, _, err := runIn(t, f, dir)
	succeeded(t, second, err)
	entries := entriesOf(t, f, dir, "dst")
	if len(entries) != 1 || entries[0].ComparedWith != nil || len(entries[0].Changes) != 0 {
		t.Fatalf("the entries are %s, want one that shows no change", asJSON(t, entries))
	}
	holdsTheLiveDefinition(t, f, entries[0], "dst")
	if got := entries[0].ClusteredIndex; !slices.Equal(got, []string{"period"}) || len(entries[0].Columns) != 3 {
		t.Errorf("the entry has the index %v and %d columns, want the target's: period, and 3", got, len(entries[0].Columns))
	}
}

// The history is the target's: a pipeline renamed finds it, before it has run
// and after, and so does its old name.
func TestTheDefinitionHistoryOutlivesTheNameOfItsPipeline(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	sales(f, "(1, N'north', 10)")
	dir := projectOf(t, f, map[string]string{"before": appendPipeline(f, "src", "dst")})
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)

	if err := os.Remove(filepath.Join(dir, "pipelines", "before.yaml")); err != nil {
		t.Fatal(err)
	}
	writePipeline(t, dir, "after", appendPipeline(f, "src", "dst"))
	h := historyOf(t, f, dir, "after", 0)
	if len(h.PipelineRuns) != 0 || len(h.DefinitionHistory) != 1 || h.DefinitionHistory[0].RunID != first.RunID {
		t.Fatalf("the renamed pipeline's history is %s, want no pipeline run and the entry of its target", asJSON(t, h))
	}

	second, _, err := runIn(t, f, dir)
	succeeded(t, second, err)
	for _, name := range []string{"before", "after"} {
		if entries := entriesOf(t, f, dir, name); len(entries) != 1 || entries[0].RunID != first.RunID {
			t.Errorf("the entries of %s are %s, want the first run's alone", name, asJSON(t, entries))
		}
	}
}

// A last entry that cannot be read is a warning. The pipeline run goes on
// and writes a new one, which is no change.
func TestALastEntryThatCannotBeReadIsAWarning(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ damage, says string }{
		"a damaged document":  {`document = N'{"columns":'`, "JSON"},
		"a format of a later": {"format = 99", "format 99"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := testdb.New(t)
			sales(f, "(1, N'north', 10)")
			dir := projectOf(t, f, map[string]string{"dst": appendPipeline(f, "src", "dst")})
			first, _, err := runIn(t, f, dir)
			succeeded(t, first, err)
			f.Exec("UPDATE _scoot.definition_history SET " + c.damage + " WHERE project = N'" + f.Project + "'")

			warnings := func(sink *events) []string {
				var out []string
				for _, ev := range sink.list {
					if ev.Level == engine.LevelWarn {
						out = append(out, ev.Message)
					}
				}
				return out
			}
			second, sink, err := runIn(t, f, dir)
			succeeded(t, second, err)
			if got := warnings(sink); len(got) != 1 || !strings.Contains(got[0], "definition history of "+testdb.Database()+"."+f.Table("dst")) || !strings.Contains(got[0], c.says) {
				t.Errorf("the warnings are %q, want one that names the target and says %q", got, c.says)
			}
			third, sink, err := runIn(t, f, dir)
			succeeded(t, third, err)
			if got := warnings(sink); len(got) != 0 {
				t.Errorf("the run after it warns %q", got)
			}

			entries := entriesOf(t, f, dir, "dst")
			if len(entries) != 2 || entries[0].RunID != second.RunID || entries[0].ComparedWith != nil || len(entries[0].Changes) != 0 || entries[0].Unreadable != nil {
				t.Fatalf("the entries are %s, want a second one that shows no change", asJSON(t, entries))
			}
			if damaged := entries[1]; damaged.Unreadable == nil || !strings.Contains(*damaged.Unreadable, c.says) || damaged.RunID != first.RunID || len(damaged.Columns) != 0 {
				t.Errorf("the damaged entry is %s, want it to say why it cannot be read", asJSON(t, damaged))
			}
		})
	}
}

// A pipeline run that fails leaves no entry of the definition it would have
// given its target.
func TestAFailedPipelineRunLeavesNoEntry(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	sales(f, "(1, N'north', 10)")
	dir := projectOf(t, f, map[string]string{"dst": appendPipeline(f, "src", "dst")})
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)

	f.Exec("ALTER TABLE " + f.Table("dst") + " ADD CHECK (amount < 100)")
	restate(f, "(2, N'north', 100)")
	f.Exec("ALTER TABLE " + f.Table("src") + " ADD channel int NULL")
	failed, _, err := runIn(t, f, dir)
	failedPipeline(t, failed, err, engine.FailApplyFailed)
	if entries := entriesOf(t, f, dir, "dst"); len(entries) != 1 {
		t.Errorf("the entries are %s, want the first run's alone", asJSON(t, entries))
	}
}

// showsWhereTheRecordBegins checks a pipeline whose target an engine without
// a definition history made: its history is one entry, no change, of the
// given run.
func (u *upgrade) showsWhereTheRecordBegins(pipeline, runID string) {
	u.t.Helper()
	status, err := u.eng.Status(context.WithoutCancel(u.ctx), engine.StatusRequest{ProjectDir: u.r.ProjectDir, History: pipeline})
	if err != nil {
		u.t.Fatal(err)
	}
	entries := status.History.DefinitionHistory
	if len(entries) != 1 || entries[0].RunID != runID || entries[0].ComparedWith != nil || len(entries[0].Changes) != 0 || len(entries[0].Columns) == 0 {
		u.t.Errorf("the definition history of %s is %s, want one entry of run %s that shows no change", pipeline, asJSON(u.t, entries), runID)
	}
}
