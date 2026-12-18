package project_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
)

func selectFiles() files {
	pipeline := func(tags string) string {
		return "source: erp\ntable: dbo.t\ntarget: stg.NAME\nstrategy: full\n" + tags
	}
	f := files{
		"scoot_project.yaml": resolveProject,
		"sources/erp.yaml":   "type: sqlserver\nhost: erp01\ndatabase: erp\nuser: reader\npassword: {env: ERP_PASSWORD}\n",
	}
	for name, tags := range map[string]string{
		"orders": "tags: [nightly, sales]\n", "payments": "tags: [nightly]\n", "customers": "tags: [weekly]\n", "audit": "",
	} {
		f["pipelines/"+name+".yaml"] = strings.Replace(pipeline(tags), "NAME", name, 1)
	}
	return f
}

func TestSelect(t *testing.T) {
	p := loadValid(t, selectFiles())
	cases := []struct {
		name            string
		selects, except []string
		want            string
		code            engine.ErrorCode
	}{
		{name: "no selector is every pipeline, in name order", want: "audit customers orders payments"},
		{name: "an exact name", selects: []string{"orders"}, want: "orders"},
		{name: "a tag", selects: []string{"tag:nightly"}, want: "orders payments"},
		{name: "several are a union", selects: []string{"tag:weekly", "orders", "tag:sales"}, want: "customers orders"},
		{name: "exclude is subtracted after", selects: []string{"tag:nightly"}, except: []string{"payments"}, want: "orders"},
		{name: "exclude alone", except: []string{"tag:nightly", "audit"}, want: "customers"},
		{name: "a name is exact, not a prefix", selects: []string{"order"}, code: engine.CodeSelectorMatchesNothing},
		{name: "a tag that no pipeline has", selects: []string{"orders", "tag:hourly"}, code: engine.CodeSelectorMatchesNothing},
		{name: "an exclude that matches nothing", except: []string{"nothing"}, code: engine.CodeSelectorMatchesNothing},
		{name: "an exclude that removes everything", selects: []string{"orders"}, except: []string{"tag:sales"}, code: engine.CodeEmptySelection},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := p.Select(c.selects, c.except)
			if c.code != "" {
				var engErr *engine.Error
				if !errors.As(err, &engErr) || engErr.Code != c.code {
					t.Fatalf("error = %v, want %s", err, c.code)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var names []string
			for _, pipeline := range got {
				names = append(names, pipeline.Name)
			}
			if strings.Join(names, " ") != c.want {
				t.Errorf("selected %v, want %s", names, c.want)
			}
		})
	}

	empty := loadValid(t, files{"scoot_project.yaml": resolveProject})
	_, err := empty.Select(nil, nil)
	var engErr *engine.Error
	if !errors.As(err, &engErr) || engErr.Code != engine.CodeEmptySelection {
		t.Errorf("a project with no pipelines gave %v, want empty_selection", err)
	}
}
