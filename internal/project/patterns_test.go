package project_test

// The file pattern of a pipeline that reads data files, and the keys beside
// it (file sources spec #394, sections 5 and 18; issue #400).

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/druarnfield/scoot/internal/project"
)

const patternShare = "type: local\nroot: /mnt/sales\n"

func TestTheRulesOfAFilePattern(t *testing.T) {
	with := func(pattern, more string) string {
		return replaced(t, shareOrders, "files: 2026/orders.csv", "files: '"+pattern+"'") + more
	}
	for name, tc := range map[string]struct {
		pipeline string
		want     []string
	}{
		"wildcards":                  {with("**/orders-*-?.csv", ""), nil},
		"a sign made literal":        {with("orders~*.csv", ""), nil},
		"name parts":                 {with("{region}/orders-{month}.csv", ""), nil},
		"exceptions":                 {with("orders-*.csv", "except: [orders-old*.csv, 'test/**/*']\n"), nil},
		"no files is a success":      {with("orders-*.csv", "no_files: ok\n"), nil},
		"it starts with /":           {with("/orders-*.csv", ""), []string{`:2: files: "/orders-*.csv" starts with /`}},
		"it holds ..":                {with("../orders-*.csv", ""), []string{`:2: files: "../orders-*.csv" holds ..`}},
		"two name parts of one name": {with("{month}/{month}.csv", ""), []string{":2: files:…has two name parts called month"}},
		"two name parts together":    {with("{year}{month}.csv", ""), []string{":2: files:…has nothing between the name parts year and month"}},
		"a name part in an exception": {
			with("orders-*.csv", "except: [old.csv, 'orders-{month}.csv']\n"),
			[]string{`:10: except: "orders-{month}.csv" holds the name part {month}…write * for any text`},
		},
		"a fault in an exception": {
			with("orders-*.csv", "except: [/old.csv]\n"),
			[]string{`:10: except: "/old.csv" starts with /`},
		},
		"an exception that is not a list": {
			with("orders-*.csv", "except: old.csv\n"),
			[]string{`:10: except: expected a list, found "old.csv"`},
		},
		"no files is something else": {
			with("orders-*.csv", "no_files: skip\n"),
			[]string{`:10: no_files: "skip" is not a value of it; it is ok, or the key is left out`},
		},
		// Its type is a later ticket's, and is refused by name.
		"a type for a name part": {
			with("orders-{Units}.csv", ""),
			[]string{":6: units: it is a name part of files…not yet built…nvarchar(450)…take the entry out"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			want := make([]string, len(tc.want))
			for i, w := range tc.want {
				want[i] = shareOrdersPath + w
			}
			wantProblems(t, load(t, share(patternShare, tc.pipeline)), want...)
		})
	}
}

func TestOnlyAPipelineThatGivesFilesTakesTheKeysBesideThem(t *testing.T) {
	pipeline := "source: oracle_prod\ntable: FIN.ORDERS\nexcept: [a.csv]\nno_files: ok\ntarget: stg.orders\nstrategy: full\n"
	wantProblems(t, load(t, share(patternShare, pipeline)),
		shareOrdersPath+":3: except: only a pipeline that gives files takes except",
		shareOrdersPath+":4: no_files: only a pipeline that gives files takes no_files",
	)
}

func TestAPipelinesNamePartsAreInPatternOrder(t *testing.T) {
	loaded := load(t, share(patternShare, replaced(t, shareOrders, "files: 2026/orders.csv", "files: '{region}/orders-{month}.csv'")))
	wantProblems(t, loaded)
	for _, p := range loaded.Project.Pipelines {
		var want []string
		if p.Name == "orders" {
			want = []string{"region", "month"}
		}
		if got := p.NameParts(); !slices.Equal(got, want) {
			t.Errorf("the name parts of %s are %q, want %q", p.Name, got, want)
		}
	}
}

func TestThePublishedSchemaHasTheKeysBesideFiles(t *testing.T) {
	text, err := project.Schema("pipeline")
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Properties map[string]struct {
			Type  string
			Enum  []string
			Items struct{ Type string }
		}
		DependentRequired map[string][]string
	}
	if err := json.Unmarshal(text, &schema); err != nil {
		t.Fatal(err)
	}
	if got := schema.Properties["no_files"]; got.Type != "string" || !slices.Equal(got.Enum, []string{"ok"}) {
		t.Errorf("no_files is %+v, want a string that is ok", got)
	}
	if got := schema.Properties["except"]; got.Type != "array" || got.Items.Type != "string" {
		t.Errorf("except is %+v, want a list of strings", got)
	}
	for _, key := range []string{"except", "no_files"} {
		if !slices.Equal(schema.DependentRequired[key], []string{"files"}) {
			t.Errorf("%s needs %q, want files", key, schema.DependentRequired[key])
		}
	}
}
