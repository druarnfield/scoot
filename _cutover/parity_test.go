package cutover

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
)

// The two images, by any reference docker can run.
const (
	envBefore = "CUTOVER_BEFORE"
	envAfter  = "CUTOVER_AFTER"
)

// pipeline is one pipeline of the fixed set.
type pipeline struct {
	name string
	// source is the source file it reads: a key of its group's sources.
	source string
	// table or query is what it reads. A query is one line.
	table, query string
	// yaml is any further lines of the pipeline file. With no strategy
	// among them it is full.
	yaml string
	// fails is the failure code of a pipeline that is refused today; empty
	// for one that loads.
	fails engine.PipelineErrorCode
	// again says the pipeline runs a second time, after its group's change
	// to the sources.
	again bool
	// exception is the allowed difference this pipeline shows.
	exception *exception
}

// group is pipelines that run as one project.
type group struct {
	name string
	// on is the server their targets are on, and environment its name in
	// the project file.
	on          server
	environment string
	// sources is the source files' text by name, and vars the variables
	// they refer to beyond the fixture's own.
	sources   map[string]string
	vars      map[string]string
	pipelines []pipeline
	// change is what happens to the sources before the second run.
	change func()
}

// fixture is a fixture with its schema on the server the targets are on.
func (g group) fixture(t *testing.T) *testdb.Fixture {
	t.Helper()
	f := testdb.New(t)
	if _, old := g.on.(*testdb.SQLServer2017); old {
		f.SQLServer2017()
	}
	return f
}

// side is one image and the project and schema its targets have.
type side struct {
	name, image string
	f           *testdb.Fixture
	dir         string
	vars        map[string]string
	environment string
}

func (s *side) target(p pipeline) string { return s.f.Table(p.name) }

func TestParity(t *testing.T) {
	before, after := os.Getenv(envBefore), os.Getenv(envAfter)
	if before == "" || after == "" {
		t.Skipf("set %s and %s to two images, or run `make test-cutover BEFORE=<image> AFTER=<image>`", envBefore, envAfter)
	}
	t.Logf("%s: before %s, after %s", change, before, after)
	// Each group has its own fixtures, projects and schemas.
	for _, g := range []struct {
		name string
		make func(*testing.T) group
	}{
		{"sqlserver2019", sqlServer2019},
		{"sqlserver2017", sqlServer2017},
		{"oracle", oracleSource},
		{"ssas", ssasSource},
		{"target2017", target2017},
	} {
		t.Run(g.name, func(t *testing.T) {
			t.Parallel()
			runGroup(t, g.make(t), before, after)
		})
	}
}

func runGroup(t *testing.T, g group, before, after string) {
	sides := []*side{newSide(t, g, "before", before), newSide(t, g, "after", after)}
	planned, first := make([][]engine.PipelinePlan, 2), make([]map[string]ended, 2)
	for i, s := range sides {
		planned[i] = s.plan(t)
		s.run(t)
		first[i] = s.status(t)
	}
	scratch := g.fixture(t)
	judge := func(t *testing.T, p pipeline, ends []map[string]ended) {
		v := verdict{on: g.on, before: sides[0].target(p), after: sides[1].target(p), scratch: scratch.Table("x_" + p.name)}
		expects := ended{Outcome: string(engine.OutcomeSucceeded)}
		if p.fails != "" {
			expects = ended{Outcome: string(engine.OutcomeFailed), Code: string(p.fails)}
		}
		for _, d := range v.differences(ends[0][p.name], ends[1][p.name], expects, p.exception) {
			t.Error(d)
		}
	}
	plans := map[string][2]engine.PipelinePlan{}
	for i := range sides {
		for _, p := range planned[i] {
			pair := plans[p.Pipeline]
			pair[i] = p
			plans[p.Pipeline] = pair
		}
	}
	for _, p := range g.pipelines {
		t.Run(p.name, func(t *testing.T) {
			if pair := plans[p.name]; !reflect.DeepEqual(pair[0], pair[1]) {
				t.Errorf("plan: before %s\nafter %s", document(pair[0]), document(pair[1]))
			}
			judge(t, p, first)
		})
	}
	if g.change == nil {
		return
	}
	g.change()
	second := make([]map[string]ended, 2)
	for i, s := range sides {
		s.run(t, "--select", "tag:again")
		second[i] = s.status(t)
	}
	for _, p := range g.pipelines {
		if p.again {
			t.Run(p.name+"_again", func(t *testing.T) { judge(t, p, second) })
		}
	}
}

func document(v any) string {
	text, _ := json.Marshal(v)
	return string(text)
}

func newSide(t *testing.T, g group, name, image string) *side {
	t.Helper()
	f := g.fixture(t)
	s := &side{name: name, image: image, f: f, vars: f.Env(), environment: g.environment}
	// The extension directory of an image that has one is its own: the
	// harness's is not passed on. (The name is spelt out here: scoot no
	// longer has the variable, and the image before the cutover does.)
	delete(s.vars, "SCOOT_EXTENSION_DIR")
	for k, v := range g.vars {
		s.vars[k] = v
	}
	files := map[string]string{"scoot_project.yaml": projectFile(t, f, image)}
	for source, text := range g.sources {
		files["sources/"+source+".yaml"] = text
	}
	for _, p := range g.pipelines {
		files["pipelines/"+p.name+".yaml"] = pipelineFile(p, s.target(p))
	}
	s.dir = t.TempDir()
	// The image runs as a user of its own, which has to read them.
	if err := os.Chmod(s.dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for path, text := range files {
		full := filepath.Join(s.dir, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

// projectFile is the fixture's project file with a second environment, on
// SQL Server 2017, and the engine version the image has.
func projectFile(t *testing.T, f *testdb.Fixture, image string) string {
	t.Helper()
	out, err := exec.Command("docker", "run", "--rm", "--network", "none", image, "--version").Output()
	if err != nil {
		t.Fatalf("%s --version: %v", image, err)
	}
	version := strings.TrimPrefix(strings.SplitN(string(out), "\n", 2)[0], "scoot ")
	if version == "dev" {
		// A dev build compares no version.
		version = "0.0.0"
	}
	text := strings.Replace(f.ProjectFile(), "engine: 0.0.0", "engine: "+version, 1)
	if _, have := testdb.MSSQL2017(""); have {
		text += fmt.Sprintf(`  old:
    host: {env: %s}
    port: {env: %s}
    database: %s
    user: {env: %s}
    password: {env: %s}
    trust_server_certificate: true
`, testdb.EnvMSSQL2017Host, testdb.EnvMSSQL2017Port, testdb.Database(), testdb.EnvMSSQL2017User, testdb.EnvMSSQL2017Password)
	}
	return text
}

func pipelineFile(p pipeline, target string) string {
	text := "source: " + p.source + "\ntarget: " + target + "\n"
	if p.table != "" {
		text += "table: " + p.table + "\n"
	} else {
		text += "query: |-\n  " + p.query + "\n"
	}
	if !strings.Contains(p.yaml, "strategy:") {
		text += "strategy: full\n"
	}
	if p.again {
		text += "tags: [again]\n"
	}
	return text + p.yaml
}

// scoot runs one of the image's commands on the host's network, where the
// test databases listen on loopback. The variables are passed by name, so no
// value is on a command line. It gives what stdout held; an exit code past 1
// is an engine error and stops the test.
func (s *side) scoot(t *testing.T, args ...string) string {
	t.Helper()
	run := []string{"run", "--rm", "--network", "host", "--volume", s.dir + ":/project:ro"}
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "SCOOT_") {
			env = append(env, kv)
		}
	}
	for name, value := range s.vars {
		run, env = append(run, "--env", name), append(env, name+"="+value)
	}
	run = append(append(run, s.image), args...)
	cmd := exec.Command("docker", append(run, "--environment", s.environment)...)
	var stdout, stderr bytes.Buffer
	cmd.Env, cmd.Stdout, cmd.Stderr = env, &stdout, &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !(errors.As(err, &exit) && exit.ExitCode() == 1) {
		t.Fatalf("%s: scoot %s: %v\n%s", s.name, args[0], err, stderr.String())
	}
	if testing.Verbose() {
		t.Logf("%s: scoot %s\n%s", s.name, strings.Join(args, " "), stderr.String())
	}
	return stdout.String()
}

// plan is what the image's plan says of each pipeline, less what may differ
// between the two sides: the target's name, and the words of a message.
func (s *side) plan(t *testing.T) []engine.PipelinePlan {
	t.Helper()
	var doc engine.PlanResult
	if err := json.Unmarshal([]byte(s.scoot(t, "plan", "--format", "json")), &doc); err != nil {
		t.Fatalf("%s: plan: %v", s.name, err)
	}
	for i := range doc.Pipelines {
		p := &doc.Pipelines[i]
		p.Target = ""
		if p.Block != nil {
			p.Block.Message = ""
		}
		for j := range p.Warnings {
			p.Warnings[j].Message = ""
		}
	}
	return doc.Pipelines
}

func (s *side) run(t *testing.T, args ...string) {
	t.Helper()
	s.scoot(t, append([]string{"run"}, args...)...)
}

// status is how each pipeline's latest pipeline run ended.
func (s *side) status(t *testing.T) map[string]ended {
	t.Helper()
	var doc engine.StatusResult
	if err := json.Unmarshal([]byte(s.scoot(t, "status", "--format", "json")), &doc); err != nil {
		t.Fatalf("%s: status: %v", s.name, err)
	}
	ends := map[string]ended{}
	for _, p := range doc.Pipelines {
		e := ended{Outcome: "never run"}
		if p.Outcome != nil {
			e.Outcome = string(*p.Outcome)
		}
		if p.Error != nil {
			e.Code, e.Number = string(p.Error.Code), p.Error.SQLErrorNumber
		} else {
			e.Summary = document([]*int64{p.RowsExtracted, p.RowsInserted, p.RowsDeleted, p.GroupsReplaced})
		}
		ends[p.Pipeline] = e
	}
	return ends
}
