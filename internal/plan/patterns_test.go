package plan_test

// The plan of a pipeline whose file pattern picks data files (file sources
// spec #394, sections 5, 16, 17 and 24; issue #400).

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/source"
)

// salesFiles is what a first run of a pipeline that reads two months of two
// regions is decided from.
func salesFiles() plan.Input {
	in := fileOrders()
	in.Source.Object = "the data files 2026/sales-{month}-{region}.csv"
	in.Source.Columns = append(in.Source.Columns,
		source.Column{Name: "month", Type: "nvarchar(450)", Nullable: true}, source.Column{Name: "region", Type: "nvarchar(450)", Nullable: true})
	in.Source.Files = &plan.Files{
		Pattern: "2026/sales-{month}-{region}.csv", Under: "2026/sales-", Parts: []string{"month", "region"},
		Listed: 5, Matched: 2, Hidden: 1, LeftOut: 1,
		Matching: []plan.File{
			{Name: "2026/sales-10-north.csv", NameParts: []string{"10", "north"}},
			{Name: "2026/sales-11-north.csv", NameParts: []string{"11", "north"}},
		},
	}
	return in
}

// existing gives the input a managed target of its own definition, with rows.
func existing(in plan.Input) plan.Input {
	d := plan.Decide(in)
	rows := int64(12)
	in.Target.TableExists, in.Target.Managed, in.Target.Strategy = true, true, in.Strategy
	in.Target.Columns, in.Target.Rows = d.Definition.Columns, &rows
	return in
}

func TestThePlanDocumentHoldsEveryFileWithItsNameParts(t *testing.T) {
	in := salesFiles()
	entry := plan.Entry(in, plan.Decide(in))
	got, err := json.Marshal(entry.Files)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"listed":5,"matched":2,"hidden":1,"settling":0,"loaded":0,"fetched":{"files":0,"bytes":0,"compared":0,"hashed":0},` +
		`"file_set":[{"name":"2026/sales-10-north.csv","reason":"new","name_parts":{"month":"10","region":"north"}},` +
		`{"name":"2026/sales-11-north.csv","reason":"new","name_parts":{"month":"11","region":"north"}}]}`
	if string(got) != want {
		t.Errorf("files is\n%s\nwant\n%s", got, want)
	}
	last := entry.Definition[len(entry.Definition)-2:]
	if last[0] != (engine.DefinitionColumn{Column: "month", Type: "nvarchar(450)", Nullable: true}) || last[1].Column != "region" {
		t.Errorf("the definition ends in %+v, want month and region as nvarchar(450)", last)
	}
}

func TestANameThatFitsInMoreThanOneWayBlocksNamingTheFileAndTwoReadings(t *testing.T) {
	in := salesFiles()
	in.Source.Files.Matched, in.Source.Files.Ambiguous = 3, 1
	in.Source.Files.Unclear = &plan.UnclearFile{Name: "2026/sales-2026-10-north.csv", One: []string{"2026", "10-north"}, Other: []string{"2026-10", "north"}}
	d := plan.Decide(in)
	want := `the data file 2026/sales-2026-10-north.csv on the source share fits 2026/sales-{month}-{region}.csv in more than one way: ` +
		`month "2026" and region "10-north", or month "2026-10" and region "north"; ` +
		`scoot picks neither: write a pattern that reads the name one way, or put a value in a folder's name`
	if d.Block == nil || d.Block.Code != engine.BlockAmbiguousFileName || d.Block.Message != want {
		t.Fatalf("got %+v\nwant ambiguous_file_name: %s", d.Block, want)
	}
	if entry := plan.Entry(in, d); entry.Files == nil || entry.Files.Matched != 3 || len(entry.Files.FileSet) != 2 {
		t.Errorf("the entry's files are %+v, want 3 matched and the 2 that read one way in the file set", entry.Files)
	}
	// Others are counted, and it comes before "no matching file".
	in.Source.Files.Ambiguous, in.Source.Files.Matching = 3, nil
	if d := plan.Decide(in); d.Block == nil || !strings.Contains(d.Block.Message, "in more than one way, as do 2 other data files: month") {
		t.Errorf("three such names: got %+v", d.Block)
	}
}

func TestNoMatchingFileSaysWhatWasPassedOver(t *testing.T) {
	in := salesFiles()
	in.Source.Files.Matching, in.Source.Files.Matched, in.Source.Files.LeftOut = nil, 0, 2
	want := "no data file matches 2026/sales-{month}-{region}.csv on the source share: 5 names were listed under 2026/sales-, and none matches; " +
		"1 that fits is hidden: no wildcard or name part matches a name or folder that starts with . or ~$; 2 that fit are left out by except"
	if d := plan.Decide(in); d.Block == nil || d.Block.Code != engine.BlockNoMatchingFile || d.Block.Message != want {
		t.Errorf("got %+v\nwant no_matching_file: %s", d.Block, want)
	}
}

// With no_files: ok a run succeeds and changes nothing, so its plan has no
// action, creates nothing and shows no change.
func TestNoMatchingFileUnderNoFilesOKChangesNothing(t *testing.T) {
	first := salesFiles()
	first.Source.Files.NoFilesOK = true
	later := existing(first)
	// Its definition has changed, and only a run that reads applies that.
	later.Target.Columns = later.Target.Columns[1:]
	refresh := existing(first)
	refresh.FullRefresh = true
	for name, in := range map[string]plan.Input{"a first run": first, "a later run": later, "a full refresh": refresh} {
		files := *in.Source.Files
		files.Matching, files.Matched = nil, 0
		in.Source.Files = &files
		d := plan.Decide(in)
		if d.Block != nil || d.Skip != nil || !d.ReadsNothing || d.Action != "" {
			t.Errorf("%s: %+v, want one that reads nothing, with no action", name, d)
			continue
		}
		entry := plan.Entry(in, d)
		if entry.Outcome != engine.PlanWouldRun || entry.Action != nil || entry.FirstRun || entry.CreatesSchema || entry.GrantsLost || len(entry.DefinitionChanges) != 0 || entry.Definition != nil {
			t.Errorf("%s: the entry is %+v, want one that would run and changes nothing", name, entry)
		}
	}

	// What would stop every run of it stops this one too.
	first.Source.Files.Matching, first.Source.Files.Matched = nil, 0
	first.Target.DatabaseExists = false
	if d := plan.Decide(first); d.Block == nil || d.Block.Code != engine.BlockMissingDatabase {
		t.Errorf("with no database: %+v, want missing_database", d.Block)
	}
	// A matching file is read whatever no_files says.
	if d := plan.Decide(existing(salesFiles())); d.ReadsNothing || d.Action != engine.ActionTruncateAndSwitch {
		t.Errorf("with files that match: %+v, want truncate_and_switch", d)
	}
}

func TestANamePartMayBeInTheClusteredIndex(t *testing.T) {
	in := salesFiles()
	in.ClusteredIndex = []string{"Month"}
	if d := plan.Decide(in); d.Block != nil || len(d.ClusteredIndex) != 1 || d.ClusteredIndex[0] != "month" {
		t.Errorf("the clustered index is %v and the block %+v, want month", d.ClusteredIndex, d.Block)
	}
}
