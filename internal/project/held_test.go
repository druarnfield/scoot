package project_test

// A project read with files held in memory (file sources spec #394, section
// 22; issue #420): scoot suggest reads its draft back as a pipeline file
// without writing it anywhere.

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/project"
)

const heldProject = "name: shop\nengine: 0.0.0\ndefault_environment: test\nenvironments:\n  test:\n    host: db.example\n    port: 1433\n    database: shop\n    user: loader\n    password: {env: SHOP_PASSWORD}\n"

func TestAFileHeldInMemoryStandsForTheOneOnDiskAndBesideThoseThere(t *testing.T) {
	dir := write(t, files{
		"scoot_project.yaml":    heldProject,
		"sources/share.yaml":    "type: local\nroot: /srv/share\n",
		"pipelines/orders.yaml": "source: share\nfiles: orders-*.xlsx\nformat: excel\n",
	})
	onDisk, err := project.Load(dir)
	if err != nil || len(onDisk.Problems) == 0 {
		t.Fatalf("the project on disk: %v, %v; want its pipeline refused, with no target", err, onDisk)
	}
	sheet := "excel:\n  every_row_has: [order_no]\ncolumns:\n  order_no: nvarchar(10)\n"
	held, err := project.LoadWith(dir, map[string]string{
		"pipelines/orders.yaml":   "source: share\nfiles: orders-*.xlsx\nformat: excel\ntarget: dbo.orders\nstrategy: full\n" + sheet,
		"pipelines/returns.yaml":  "source: post\nfiles: returns-*.xlsx\nformat: excel\ntarget: dbo.returns\nstrategy: full\n" + sheet,
		"sources/post.yaml":       "type: local\nroot: /srv/post\n",
		"pipelines/unfilled.yaml": "source:\nfiles: returns-*.xlsx\nformat: excel\ntarget:\nstrategy:\n" + sheet,
	})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, p := range held.Project.Pipelines {
		names = append(names, p.Name+" from "+p.File.Source)
	}
	if got := strings.Join(names, ", "); got != "orders from share, returns from post, unfilled from " {
		t.Errorf("the pipelines are %s", got)
	}
	// Only the draft with its three keys blank is refused, once for each.
	var problems []string
	for _, problem := range held.Problems {
		problems = append(problems, problem.Path+": "+problem.Message)
	}
	if len(problems) != 3 || !strings.HasPrefix(problems[0], "pipelines/unfilled.yaml: ") || !strings.HasPrefix(problems[2], "pipelines/unfilled.yaml: ") {
		t.Errorf("the problems are\n  %s\nwant three, of the pipeline whose source, target and strategy are blank", strings.Join(problems, "\n  "))
	}
	t.Log(strings.Join(problems, "\n"))
}

func TestAProjectCanBeHeldInMemoryWhole(t *testing.T) {
	held, err := project.LoadWith("", map[string]string{
		"scoot_project.yaml":   heldProject,
		"sources/folder.yaml":  "type: local\nroot: /srv/share\n",
		"pipelines/draft.yaml": "source: folder\nfiles: orders.xlsx\nformat: excel\ntarget: dbo.orders\nstrategy: full\nexcel:\n  every_row_has: [order_no]\ncolumns:\n  order_no: nvarchar(10)\n",
	})
	if err != nil || len(held.Problems) != 0 {
		t.Fatalf("a project held whole: %v, %+v", err, held)
	}
	if len(held.Project.Pipelines) != 1 || held.Project.Source("folder") == nil {
		t.Errorf("the project holds %d pipelines and the source %v", len(held.Project.Pipelines), held.Project.Source("folder"))
	}
}
