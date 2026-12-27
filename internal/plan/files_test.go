package plan_test

// The plan of a pipeline that reads data files (file sources spec #394,
// sections 16, 17 and 24), decided from what its source listed.

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/source"
)

// fileOrders is what a first run of a full pipeline that reads orders.csv
// from the local source share is decided from.
func fileOrders() plan.Input {
	return plan.Input{
		Pipeline: "orders", Strategy: project.StrategyFull,
		Source: plan.Source{
			Name: "share", Type: project.SourceLocal, Object: "the data files 2026/orders.csv",
			Columns: []source.Column{
				{Name: "order_no", Type: "nvarchar(20)", Nullable: true},
				{Name: "units", Type: "int", Nullable: true},
				{Name: "net", Type: "decimal(18,2)"},
			},
			Files: &plan.Files{Pattern: "2026/orders.csv", Under: "2026/", Listed: 3, Matched: 1, Matching: []plan.File{{Name: "2026/orders.csv"}}},
		},
		Target: plan.Target{Name: "dw.stg.orders", DatabaseExists: true, SchemaExists: true},
	}
}

func TestTheDefinitionOfAFilePipelineIsItsDeclaration(t *testing.T) {
	in := fileOrders()
	d := plan.Decide(in)
	if d.Block != nil {
		t.Fatalf("blocked: %s", d.Block.Message)
	}
	if d.Action != engine.ActionCreateTable || !d.FirstRun {
		t.Errorf("the action is %s, first run %v; want create_table on a first run", d.Action, d.FirstRun)
	}
	entry := plan.Entry(in, d)
	want := []engine.DefinitionColumn{
		{Column: "order_no", Type: "nvarchar(20)", Nullable: true},
		{Column: "units", Type: "int", Nullable: true},
		{Column: "net", Type: "decimal(18,2)", Nullable: false},
	}
	if len(entry.Definition) != len(want) {
		t.Fatalf("the definition is %+v, want %+v", entry.Definition, want)
	}
	for i, c := range want {
		if entry.Definition[i] != c {
			t.Errorf("column %d is %+v, want %+v", i+1, entry.Definition[i], c)
		}
	}
	if entry.SourceType != "local" || len(entry.Warnings) != 0 {
		t.Errorf("the source type is %s and the warnings %+v; want local and none", entry.SourceType, entry.Warnings)
	}
}

// A pipeline with no table is not thereby a query: nothing of a file
// pipeline is checked as a query's code-page strings are.
func TestAFilePipelinesCharColumnsAreNotAQuerysCodePageStrings(t *testing.T) {
	in := fileOrders()
	in.Source.Columns = append(in.Source.Columns, source.Column{Name: "region", Type: "varchar(3)", Nullable: true})
	in.Target.CodePage = 1252
	if d := plan.Decide(in); d.Block != nil {
		t.Errorf("blocked as %s: %s", d.Block.Code, d.Block.Message)
	}
}

func TestAPlanDocumentOfAFilePipelineHoldsItsFiles(t *testing.T) {
	in := fileOrders()
	entry := plan.Entry(in, plan.Decide(in))
	got, err := json.Marshal(entry.Files)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"listed":3,"matched":1,"hidden":0,"settling":0,"loaded":0,"fetched":{"files":0,"bytes":0,"compared":0,"hashed":0},` +
		`"file_set":[{"name":"2026/orders.csv","reason":"new","name_parts":{}}]}`
	if string(got) != want {
		t.Errorf("files is\n%s\nwant\n%s", got, want)
	}

	// Any other source has none, and the key is there all the same.
	in.Source = plan.Source{Name: "erp", Object: "dbo.orders", Columns: []source.Column{{Name: "id", Type: "int"}}}
	doc, err := json.Marshal(plan.Entry(in, plan.Decide(in)))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(doc), `"files":null`) {
		t.Errorf("the entry of a database pipeline lacks a null files: %s", doc)
	}
}

func TestNoMatchingFileBlocksSayingHowManyNamesWereListedUnderWhat(t *testing.T) {
	for _, c := range []struct {
		under  string
		listed int
		want   string
	}{
		{"2026/", 3, "no data file matches 2026/orders.csv on the source share: 3 names were listed under 2026/, and none matches"},
		{"2026/", 1, "no data file matches 2026/orders.csv on the source share: 1 name was listed under 2026/, and it does not match"},
		{"2026/", 0, "no data file matches 2026/orders.csv on the source share: no name was listed under 2026/"},
		{"", 2, "no data file matches 2026/orders.csv on the source share: 2 names were listed under its root, and none matches"},
	} {
		in := fileOrders()
		in.Source.Files.Under, in.Source.Files.Listed, in.Source.Files.Matched, in.Source.Files.Matching = c.under, c.listed, 0, nil
		d := plan.Decide(in)
		if d.Block == nil || d.Block.Code != engine.BlockNoMatchingFile || d.Block.Message != c.want {
			t.Errorf("%d listed under %q: got %+v\nwant no_matching_file: %s", c.listed, c.under, d.Block, c.want)
			continue
		}
		// The plan still says what the listing found.
		entry := plan.Entry(in, d)
		if entry.Outcome != engine.PlanBlocked || entry.Files == nil || entry.Files.Listed != int64(c.listed) || entry.Files.Matched != 0 || len(entry.Files.FileSet) != 0 {
			t.Errorf("%d listed: the entry is %s with the files %+v", c.listed, entry.Outcome, entry.Files)
		}
	}
}

func TestAFileSourceThatCannotBeListedBlocksWithoutASourceObject(t *testing.T) {
	in := fileOrders()
	in.Source.Columns, in.Source.Files = nil, nil
	in.Source.MetadataError = "the folder /mnt/share/2026 cannot be listed: permission denied"
	d := plan.Decide(in)
	want := "the data files 2026/orders.csv could not be listed on the source share: the folder /mnt/share/2026 cannot be listed: permission denied"
	if d.Block == nil || d.Block.Code != engine.BlockSourceMetadataFailed || d.Block.Message != want {
		t.Errorf("got %+v\nwant source_metadata_failed: %s", d.Block, want)
	}
	if entry := plan.Entry(in, d); entry.Files != nil {
		t.Errorf("the entry has the files %+v of a listing that was not made", entry.Files)
	}
}

// A folder is neither up nor down and has no connection values, so the block
// of a root that is gone gives none of a database's advice.
func TestAFileSourceWhoseRootIsGoneBlocksWithoutADatabasesAdvice(t *testing.T) {
	in := fileOrders()
	in.Source.Columns, in.Source.Files = nil, nil
	in.Source.Unreachable = "the root /mnt/share does not exist"
	d := plan.Decide(in)
	want := "the source share could not be connected to: the root /mnt/share does not exist"
	if d.Block == nil || d.Block.Code != engine.BlockSourceUnreachable || d.Block.Message != want {
		t.Errorf("got %+v\nwant source_unreachable: %s", d.Block, want)
	}
}

// Merge is not yet built for a file pipeline, and validate refuses it. Should
// one come this far, its watermark is refused and never read as SQL Server's.
func TestAFilePipelineTakesNoWatermarkYet(t *testing.T) {
	in := fileOrders()
	in.Strategy, in.Key, in.Watermark = project.StrategyMerge, []string{"order_no"}, "units"
	d := plan.Decide(in)
	if d.Block == nil || d.Block.Code != engine.BlockInvalidWatermark || !strings.Contains(d.Block.Message, "a pipeline that reads data files") {
		t.Errorf("got %+v, want invalid_watermark that says a pipeline that reads data files takes none", d.Block)
	}
}
