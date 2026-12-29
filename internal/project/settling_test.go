package project_test

// The settling time of a pipeline that reads data files (file sources spec
// #394, sections 4, 5 and 18; issue #411).

import (
	"encoding/json"
	"regexp"
	"slices"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/project"
)

func settles(t *testing.T, value string) string {
	t.Helper()
	return replaced(t, shareOrders, "format: csv\n", "format: csv\nsettled_for: "+value+"\n")
}

func TestASettlingTimeIsADuration(t *testing.T) {
	for value, want := range map[string]time.Duration{
		"15m": 15 * time.Minute, "90s": 90 * time.Second, "2h": 2 * time.Hour, "1d": 24 * time.Hour,
		"1h30m": 90 * time.Minute, "1d12h": 36 * time.Hour, "'15m'": 15 * time.Minute,
	} {
		loaded := load(t, share(patternShare, settles(t, value)))
		wantProblems(t, loaded)
		for _, p := range loaded.Project.Pipelines {
			if got := p.SettledFor(); p.Name == "orders" && got != want {
				t.Errorf("settled_for: %s is %s, want %s", value, got, want)
			} else if p.Name != "orders" && got != 0 {
				t.Errorf("the pipeline %s declares no settling time and has %s", p.Name, got)
			}
		}
	}
	for _, value := range []string{"15", "0m", "-15m", "15 minutes", "m", "1.5h", "15M", "30m1h", "soon", "'15m '", "999999999d"} {
		t.Run(value, func(t *testing.T) {
			wantProblems(t, load(t, share(patternShare, settles(t, value))),
				shareOrdersPath+":4: settled_for: …is not a duration: write whole numbers with their units, d, h, m and s, such as 15m or 1h30m")
		})
	}
	wantProblems(t, load(t, share(patternShare, settles(t, "''"))), shareOrdersPath+":4: settled_for: must not be empty")
}

func TestOnlyAPipelineThatGivesFilesTakesASettlingTime(t *testing.T) {
	pipeline := "source: oracle_prod\ntable: FIN.ORDERS\nsettled_for: 15m\ntarget: stg.orders\nstrategy: full\n"
	wantProblems(t, load(t, share(patternShare, pipeline)),
		shareOrdersPath+":3: settled_for: only a pipeline that gives files takes settled_for")
}

// An editor refuses with the schema what validate refuses.
func TestThePublishedSchemaHasTheSettlingTime(t *testing.T) {
	text, err := project.Schema("pipeline")
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Properties        map[string]struct{ Type, Pattern string }
		DependentRequired map[string][]string
	}
	if err := json.Unmarshal(text, &schema); err != nil {
		t.Fatal(err)
	}
	got := schema.Properties["settled_for"]
	if got.Type != "string" || got.Pattern == "" || !slices.Equal(schema.DependentRequired["settled_for"], []string{"files"}) {
		t.Fatalf("settled_for is %+v and needs %q, want a string with a pattern that needs files", got, schema.DependentRequired["settled_for"])
	}
	pattern := regexp.MustCompile(got.Pattern)
	for value, want := range map[string]bool{"15m": true, "1h30m": true, "15": false, "0m": false, "": false, "30m1h": false} {
		if pattern.MatchString(value) != want {
			t.Errorf("the schema's pattern takes %q: %v, want %v", value, !want, want)
		}
	}
}
