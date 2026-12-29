package pipelinerun

import (
	"fmt"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/extract"
	"github.com/druarnfield/scoot/internal/project"
)

// A pipeline may list a text of drop_rows twice. The first entry drops every
// row that reads like it and the second none, and the one count the log line
// has for the text is of them both.
func TestTheCountOfATextOfDropRowsListedTwiceIsOfBothEntries(t *testing.T) {
	var logged engine.Event
	r := &run{Request: Request{
		Pipeline: &project.Pipeline{Name: "branch_sales"},
		Emit:     func(e engine.Event) { logged = e },
	}}
	r.fileFinished(extract.FileRead{Name: "branch-sales-11.xlsx", Rows: 40, Dropped: []extract.DroppedRows{
		{Rule: "blank", Rows: 1}, {Rule: "drop_rows: Total", Rows: 3}, {Rule: "drop_rows: Total"},
	}})
	if got, want := fmt.Sprint(logged.Dropped), "map[blank:1 drop_rows: Total:3]"; got != want {
		t.Errorf("the line's counts are %s, want %s", got, want)
	}
	if logged.RowsDropped == nil || *logged.RowsDropped != 4 {
		t.Errorf("the line says %v rows were dropped in all, want 4", logged.RowsDropped)
	}
}
