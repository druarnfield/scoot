package plan_test

// The plan of a pipeline that reads Parquet files (file sources spec #394,
// sections 9 and 17; issue #412), decided from what the footers of its file
// set said.

import (
	"fmt"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/source"
)

// parquetEvents is what a first run of a full pipeline that reads two
// Parquet files is decided from, once their footers were compared.
func parquetEvents() plan.Input {
	return plan.Input{
		Pipeline: "events", Strategy: project.StrategyFull,
		Source: plan.Source{
			Name: "share", Type: project.SourceLocal, Object: "the data files in/events-{month}.parquet",
			Columns: []source.Column{
				{Name: "id", Type: "INT64", Nullable: true},
				{Name: "at", Type: "TIMESTAMP(MILLIS,UTC)", Nullable: true},
				{Name: "note", Type: "STRING", Nullable: true},
				{Name: "net", Type: "DOUBLE", Nullable: true},
				{Name: "month", Type: definition.NamePartType, Nullable: true},
			},
			Files: &plan.Files{
				Pattern: "in/events-{month}.parquet", Parts: []string{"month"}, Under: "in/", Listed: 2, Matched: 2, Format: project.FormatParquet,
				Matching: []plan.File{{Name: "in/events-01.parquet", NameParts: []string{"01"}, Size: 400}, {Name: "in/events-02.parquet", NameParts: []string{"02"}, Size: 500}},
				Parquet:  &plan.ParquetFiles{Compared: 2, Bytes: 900},
			},
		},
		Target: plan.Target{Name: "dw.stg.events", DatabaseExists: true, SchemaExists: true},
	}
}

func definitionOf(entry engine.PipelinePlan) string {
	var out []string
	for _, c := range entry.Definition {
		null := ""
		if !c.Nullable {
			null = " not null"
		}
		out = append(out, c.Column+" "+c.Type+null)
	}
	return strings.Join(out, ", ")
}

func TestTheDefinitionOfAParquetPipelineIsItsFilesWithItsOverrides(t *testing.T) {
	in := parquetEvents()
	no := false
	in.Overrides = []definition.Override{{Column: "NET", Type: "decimal(18,2)"}, {Column: "id", Nullable: &no}}
	d := plan.Decide(in)
	if d.Block != nil {
		t.Fatalf("blocked: %s", d.Block.Message)
	}
	entry := plan.Entry(in, d)
	if got, want := definitionOf(entry), "id bigint not null, at datetimeoffset(3), note nvarchar(4000), net decimal(18,2), month nvarchar(450)"; got != want {
		t.Errorf("the definition is\n  %s\nwant\n  %s", got, want)
	}
	// Text has no length in a Parquet file; a declared type silences it.
	if len(entry.Warnings) != 1 || entry.Warnings[0].Code != engine.WarnUnknownStringLength || *entry.Warnings[0].Column != "note" {
		t.Errorf("the warnings are %+v, want unknown_string_length on note alone", entry.Warnings)
	}
	in.Overrides = append(in.Overrides, definition.Override{Column: "note", Type: "nvarchar(200)"})
	if declared := plan.Entry(in, plan.Decide(in)); len(declared.Warnings) != 0 {
		t.Errorf("with note declared the warnings are %+v, want none", declared.Warnings)
	}
	// The footers read are what the plan fetched.
	if f := entry.Files.Fetched; f.Files != 2 || f.Bytes != 900 {
		t.Errorf("the plan fetched %+v, want 2 files of 900 bytes", f)
	}
}

// A pipeline whose columns are all listed with a type reads no footer: its
// columns have no file type, and each takes its override's.
func TestAParquetPipelineWhoseColumnsAllHaveATypeNeedsNoFooter(t *testing.T) {
	in := parquetEvents()
	in.Source.Files.Parquet = nil
	in.Source.Columns = []source.Column{{Name: "id", Nullable: true}, {Name: "net", Nullable: true}, {Name: "month", Type: definition.NamePartType, Nullable: true}}
	in.Overrides = []definition.Override{{Column: "id", Type: "bigint"}, {Column: "net", Type: "decimal(18,2)"}}
	d := plan.Decide(in)
	if d.Block != nil {
		t.Fatalf("blocked: %s", d.Block.Message)
	}
	entry := plan.Entry(in, d)
	if got, want := definitionOf(entry), "id bigint, net decimal(18,2), month nvarchar(450)"; got != want {
		t.Errorf("the definition is\n  %s\nwant\n  %s", got, want)
	}
	if f := entry.Files.Fetched; f.Files != 0 || f.Bytes != 0 {
		t.Errorf("the plan fetched %+v, want nothing", f)
	}
}

// The file columns stand last, under the pipeline's types and not a Parquet
// file's: the name parts and then those with from:.
func TestTheFileColumnsOfAParquetPipelineKeepTheirDeclaredTypes(t *testing.T) {
	in := parquetEvents()
	in.Source.Columns[4] = source.Column{Name: "month", Type: "date"}
	in.Source.Columns = append(in.Source.Columns, source.Column{Name: "source_row", Type: "int", Nullable: true}, source.Column{Name: "source_file", Type: "nvarchar(200)"})
	in.Source.Files.From = 2
	d := plan.Decide(in)
	if d.Block != nil {
		t.Fatalf("blocked: %s", d.Block.Message)
	}
	want := "id bigint, at datetimeoffset(3), note nvarchar(4000), net float, month date not null, source_row int, source_file nvarchar(200) not null"
	if got := definitionOf(plan.Entry(in, d)); got != want {
		t.Errorf("the definition is\n  %s\nwant\n  %s", got, want)
	}
}

func TestAParquetTypeWithNoSQLServerTypeBlocksThePlanNamingTheColumn(t *testing.T) {
	in := parquetEvents()
	in.Source.Columns[2].Type = "LIST"
	// A declared type does not lift it: the column is left out.
	in.Overrides = []definition.Override{{Column: "note", Type: "nvarchar(100)"}}
	d := plan.Decide(in)
	want := "the Parquet files of events have a type with no SQL Server type: column note is LIST; leave it out of the pipeline's columns, which then lists every column it loads"
	if d.Block == nil || d.Block.Code != engine.BlockRefusedType || d.Block.Message != want {
		t.Errorf("got %+v\nwant refused_type: %s", d.Block, want)
	}
}

func TestParquetFilesThatDifferBlockThePlanNamingTheColumnAndTwoFiles(t *testing.T) {
	for want, differ := range map[string]plan.FilesDiffer{
		"the 2 Parquet files of events differ: the column net is DOUBLE in in/events-01.parquet and DECIMAL(12,2) in in/events-02.parquet, and scoot widens nothing; " +
			"give net a type under the pipeline's columns, which every file's value is converted to, or leave it out of columns": {
			Column: "net", One: "in/events-01.parquet", OneType: "DOUBLE", Other: "in/events-02.parquet", OtherType: "DECIMAL(12,2)"},
		"the 2 Parquet files of events differ: in/events-02.parquet has the column note, as STRING, and in/events-01.parquet lacks it; " +
			"list note under the pipeline's columns as optional, which gives NULL where a file lacks it, or leave it out of columns": {
			Column: "note", One: "in/events-02.parquet", OneType: "STRING", Other: "in/events-01.parquet"},
	} {
		in := parquetEvents()
		in.Source.Columns = nil // the files did not agree on any
		in.Source.Files.Parquet.Differ = &differ
		d := plan.Decide(in)
		if d.Block == nil || d.Block.Code != engine.BlockFilesDiffer || d.Block.Message != want {
			t.Errorf("got %+v\nwant files_differ: %s", d.Block, want)
		}
	}
}

func TestAFooterThatCannotBeReadBlocksThePlan(t *testing.T) {
	in := parquetEvents()
	in.Source.Columns = nil
	in.Source.Files.Parquet = &plan.ParquetFiles{Unread: "the data file in/events-02.parquet cannot be read: it has a BSON column"}
	d := plan.Decide(in)
	want := "the Parquet files of events could not be compared before a row was read: the data file in/events-02.parquet cannot be read: it has a BSON column"
	if d.Block == nil || d.Block.Code != engine.FailExtractFailed || d.Block.Message != want {
		t.Errorf("got %+v\nwant extract_failed: %s", d.Block, want)
	}
}

// A column listed with no type that no file of the set has is in no
// definition: the pipeline says what it is, or leaves it out.
func TestAColumnNoParquetFileHasAndNoTypeIsGivenBlocksThePlan(t *testing.T) {
	in := parquetEvents()
	in.Source.Columns[3] = source.Column{Name: "region", Nullable: true}
	d := plan.Decide(in)
	want := "none of the 2 Parquet files a run would read has the column region, which the columns of events list with no type: " +
		"give region a type and list it as optional, which gives NULL where a file lacks it, or take it out of columns"
	if d.Block == nil || d.Block.Code != engine.FailExtractFailed || d.Block.Message != want {
		t.Errorf("got %+v\nwant extract_failed: %s", d.Block, want)
	}
}

// With an empty file set no footer says what the columns are, and nothing is
// read: the run changes nothing, as for any pipeline that reads data files.
func TestAParquetPipelineWithNoFileToReadReadsNothing(t *testing.T) {
	in := parquetEvents()
	in.Source.Columns = nil
	in.Source.Files.Matched, in.Source.Files.Matching, in.Source.Files.NoFilesOK = 0, nil, true
	in.Source.Files.Parquet = &plan.ParquetFiles{NoFile: true}
	d := plan.Decide(in)
	if d.Block != nil || !d.ReadsNothing {
		t.Errorf("got %s; want a decision that reads nothing", fmt.Sprintf("block %+v, reads nothing %v", d.Block, d.ReadsNothing))
	}
	in.Source.Files.NoFilesOK = false
	if d := plan.Decide(in); d.Block == nil || d.Block.Code != engine.BlockNoMatchingFile {
		t.Errorf("without no_files: ok: %+v; want no_matching_file", d.Block)
	}
}
