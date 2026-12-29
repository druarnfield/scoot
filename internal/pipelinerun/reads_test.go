package pipelinerun

import (
	"context"
	"testing"

	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/project"
)

// planSource is what a decision is told of what a pipeline reads. With an
// earlier success nothing but the pipeline is looked at.
func planSource(p *project.Pipeline) plan.Source {
	facts, _ := Inspect(context.Background(), Subject{
		Pipeline: p, Source: &project.Source{Name: "erp", Type: project.SourceSQLServer}, Succeeded: &plan.EarlierSuccess{},
	})
	return facts.Input.Source
}

// A pipeline reads a query where it gives one, inline or in a file, and not
// where it only gives no table: a pipeline that gives neither fails, and is
// never held to the rules of a query.
func TestAPipelineReadsAQueryOnlyWhereItGivesOne(t *testing.T) {
	for name, c := range map[string]struct {
		pipeline project.Pipeline
		object   string
		query    bool
	}{
		"a table":         {project.Pipeline{File: project.PipelineFile{Table: "dbo.orders"}}, "dbo.orders", false},
		"an inline one":   {project.Pipeline{File: project.PipelineFile{Query: "SELECT 1 AS a"}, SQL: "SELECT 1 AS a"}, "the query", true},
		"one in a file":   {project.Pipeline{File: project.PipelineFile{QueryFile: "orders.sql"}, SQL: "SELECT 1 AS a"}, "the query file queries/orders.sql", true},
		"neither of them": {project.Pipeline{Name: "drops"}, "", false},
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if r := recover(); (r != nil) != (c.object == "") {
					t.Errorf("panic: %v", r)
				}
			}()
			got := planSource(&c.pipeline)
			if got.Object != c.object || got.Query != c.query || (got.QuerySHA256 != "") != c.query {
				t.Errorf("reads %q, query %v, SHA-256 %q; want %q, query %v", got.Object, got.Query, got.QuerySHA256, c.object, c.query)
			}
			if c.object == "" {
				t.Error("a pipeline that gives no table and no query was taken for one that reads something")
			}
		})
	}
}
