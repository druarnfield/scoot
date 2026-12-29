package local

import (
	"testing"

	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/state"
)

// The record of a pipeline run says "a query" only of a pipeline that gives
// one: what reads neither a table nor a query is never recorded as one.
func TestAPipelineIsRecordedAsAQueryOnlyWhereItGivesOne(t *testing.T) {
	p := &project.Project{Sources: []*project.Source{{Name: "erp", Type: project.SourceSQLServer}}}
	record := func(pipeline project.Pipeline) (object string, failed any) {
		defer func() { failed = recover() }()
		pipeline.File.Source = "erp"
		return declarationOf(p, &pipeline).SourceObject, nil
	}
	if got, failed := record(project.Pipeline{File: project.PipelineFile{Table: "dbo.orders"}}); got != "dbo.orders" || failed != nil {
		t.Errorf("a table is recorded as %q (%v)", got, failed)
	}
	if got, failed := record(project.Pipeline{File: project.PipelineFile{Query: "SELECT 1 AS a"}, SQL: "SELECT 1 AS a"}); got != state.SourceObjectQuery || failed != nil {
		t.Errorf("a query is recorded as %q (%v)", got, failed)
	}
	if got, failed := record(project.Pipeline{Name: "drops"}); failed == nil {
		t.Errorf("a pipeline that gives neither is recorded as %q, want a failure", got)
	}
}
