package internal_test

// Every switch over source kind names the kinds it serves and fails on any
// other (file sources spec #394, section 25).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/extract"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/source"
)

// kindSwitches are the switches over source kind. Each check goes through one
// of them with a sample of a kind, by scoot's own interfaces, and says what
// was wrong. A new switch is one line here.
var kindSwitches = []struct {
	name  string
	check func(t *testing.T, s kindSample) error
}{
	{"validate", checkValidate},
	{"the generated schema", checkSchema},
	{"the variables a source needs", checkEnvVars},
	{"the problems of resolving them", checkResolveProblems},
	{"the connection", checkConnection},
	{"the plan's source type", checkPlanSourceType},
	{"the derivation of the target definition", checkDerivation},
	{"the check of a query's code-page strings", checkCodePageStrings},
	{"the watermark's type family", checkFamily},
	{"the overlap", checkOverlap},
	{"the cut of a reread's start", checkCut},
	{"the redactor's list", checkSecrets},
}

// kindSample is a source of one kind, a pipeline that reads it and what scoot
// makes of them.
type kindSample struct {
	kind string
	// keys are a source file's, but for its type. Every value that can be a
	// variable's is one.
	keys string
	// misread is a variable of keys that cannot hold a word.
	misread string
	// secrets are the variables of keys the redactor takes for secrets; none
	// for a kind that is reached with no secret.
	secrets []string
	// reads are the keys of a pipeline file that say what it reads.
	reads string
	// query says that is a query, and column is a column of it.
	query  bool
	column source.Column
	// landsAs is the column's type in the target.
	landsAs string
	// codePage says a query of the kind can return a string in a code page,
	// which is refused.
	codePage bool
	// watermark is what a watermark on the column does; nil for a kind that
	// takes none.
	watermark *watermarkSample
	// agedBy is the family of a watermark on the column that is only the
	// age of a row, which is all one is for a kind that reads data files
	// (ADR 0022); empty for any other kind.
	agedBy source.Family
}

type watermarkSample struct {
	family source.Family
	// A read past recorded starts there, one with an overlap of 2 hours at
	// overlapped, and a reread's start is held to cut.
	recorded, overlapped, cut string
}

var kindSamples = []kindSample{
	{
		kind:    project.SourceOracle,
		keys:    "host: {env: SRC_HOST}\nport: {env: SRC_PORT}\nservice_name: {env: SRC_SERVICE}\nuser: {env: SRC_USER}\npassword: {env: SRC_PASSWORD}\n",
		misread: "SRC_PORT",
		secrets: []string{"SRC_PASSWORD"},
		reads:   "table: SALES.ORDERS\n",
		column:  source.Column{Name: "CHANGED_AT", Type: "DATE", Nullable: true}, landsAs: "datetime2(0)",
		// An Oracle DATE holds a time to the second, which SQL Server's does not.
		watermark: &watermarkSample{family: source.FamilyDatetime,
			recorded: "2026-12-20 10:00:07.500000", overlapped: "2026-12-20 08:00:07.500000", cut: "2026-12-20 10:00:07"},
	},
	{
		kind:    project.SourceSQLServer,
		keys:    "host: {env: SRC_HOST}\nport: {env: SRC_PORT}\ndatabase: {env: SRC_DATABASE}\nuser: {env: SRC_USER}\npassword: {env: SRC_PASSWORD}\n",
		misread: "SRC_PORT",
		secrets: []string{"SRC_PASSWORD"},
		reads:   "table: dbo.orders\n",
		column:  source.Column{Name: "changed_on", Type: "date", Nullable: true}, landsAs: "date",
		codePage: true,
		watermark: &watermarkSample{family: source.FamilyDatetime,
			recorded: "2026-12-20 00:00:00.000000", overlapped: "2026-12-19 00:00:00.000000", cut: "2026-12-20 00:00"},
	},
	{
		kind:    project.SourceSSAS,
		keys:    "host: {env: SRC_HOST}\nport: {env: SRC_PORT}\ndatabase: {env: SRC_DATABASE}\nuser: {env: SRC_USER}\npassword: {env: SRC_PASSWORD}\n",
		misread: "SRC_PORT",
		secrets: []string{"SRC_PASSWORD"},
		reads:   "query: EVALUATE Sales\nlanguage: dax\n",
		query:   true,
		column:  source.Column{Name: "Sales[Units]", Type: "xsd:long", Nullable: true}, landsAs: "bigint",
	},
	{
		// A file source has no secret, and its root is its one value.
		kind:    project.SourceLocal,
		keys:    "root: {env: SRC_ROOT}\n",
		misread: "SRC_ROOT",
		reads:   "files: orders.csv\nformat: csv\ncolumns:\n  changed_on: date\n",
		// The column is the pipeline's own declaration of it.
		column: source.Column{Name: "changed_on", Type: "date", Nullable: true}, landsAs: "date",
		agedBy: source.FamilyDatetime,
	},
	{
		// The private key is its secret; the host key is a literal, and not
		// one, so the sample checks none.
		kind:    project.SourceSFTP,
		keys:    "host: {env: SRC_HOST}\nport: {env: SRC_PORT}\nuser: {env: SRC_USER}\nroot: {env: SRC_ROOT}\nprivate_key: {env: SRC_KEY}\ntrust_host_key: true\n",
		misread: "SRC_PORT",
		secrets: []string{"SRC_KEY"},
		reads:   "files: orders.csv\nformat: csv\ncolumns:\n  changed_on: date\n",
		column:  source.Column{Name: "changed_on", Type: "date", Nullable: true}, landsAs: "date",
		agedBy: source.FamilyDatetime,
	},
	{
		kind:    project.SourceFTP,
		keys:    "host: {env: SRC_HOST}\nport: {env: SRC_PORT}\nuser: {env: SRC_USER}\nroot: {env: SRC_ROOT}\npassword: {env: SRC_PASSWORD}\n",
		misread: "SRC_PORT",
		secrets: []string{"SRC_PASSWORD"},
		reads:   "files: orders.csv\nformat: csv\ncolumns:\n  changed_on: date\n",
		column:  source.Column{Name: "changed_on", Type: "date", Nullable: true}, landsAs: "date",
		agedBy: source.FamilyDatetime,
	},
	{
		// The secret key and the token are its secrets; the key's id is
		// treated as a user is. The sample checks only the first.
		kind:    project.SourceS3,
		keys:    "bucket: {env: SRC_BUCKET}\nroot: {env: SRC_ROOT}\nregion: {env: SRC_REGION}\naccess_key_id: {env: SRC_USER}\nsecret_access_key: {env: SRC_PASSWORD}\ntrust_server_certificate: {env: SRC_TRUST}\n",
		misread: "SRC_TRUST",
		secrets: []string{"SRC_PASSWORD"},
		reads:   "files: orders.csv\nformat: csv\ncolumns:\n  changed_on: date\n",
		column:  source.Column{Name: "changed_on", Type: "date", Nullable: true}, landsAs: "date",
		agedBy: source.FamilyDatetime,
	},
}

func TestEverySwitchOverSourceKindServesEveryKind(t *testing.T) {
	for _, kind := range project.SourceKinds {
		at := slices.IndexFunc(kindSamples, func(s kindSample) bool { return s.kind == kind })
		if at < 0 {
			t.Errorf("the source kind %s has no sample here: add one, and each switch it is missing from fails", kind)
			continue
		}
		for _, sw := range kindSwitches {
			t.Run(kind+"/"+sw.name, func(t *testing.T) {
				if err := failure(func() error { return sw.check(t, kindSamples[at]) }); err != nil {
					t.Error(err)
				}
			})
		}
	}
}

// The sample is SQL Server's in all but its kind, so a switch that takes a
// kind it does not know for SQL Server finds nothing wrong. A failure for
// another reason does not count: it names the kind.
func TestEverySwitchOverSourceKindFailsOnAKindItDoesNotName(t *testing.T) {
	s := kindSamples[slices.IndexFunc(kindSamples, func(s kindSample) bool { return s.kind == project.SourceSQLServer })]
	s.kind = "carrier_pigeon"
	for _, sw := range kindSwitches {
		t.Run(sw.name, func(t *testing.T) {
			if err := failure(func() error { return sw.check(t, s) }); err == nil || !strings.Contains(err.Error(), s.kind) {
				t.Errorf("got %v, want a failure that names %s", err, s.kind)
			}
		})
	}
}

// project.SourceKinds is what the tests above walk, so a kind a source file
// can declare is in it.
func TestEveryDeclarationOfASourceIsOfAListedKind(t *testing.T) {
	var declarations []string
	for field := range reflect.TypeFor[project.Source]().Fields() {
		if field.Type.Kind() == reflect.Pointer {
			declarations = append(declarations, field.Name)
		}
	}
	if len(declarations) != len(project.SourceKinds) {
		t.Errorf("project.Source has the declarations %v and project.SourceKinds lists %v", declarations, project.SourceKinds)
	}
}

// failure is what went wrong in a check, a panic included.
func failure(check func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	return check()
}

func same(what string, got, want any) error {
	if !reflect.DeepEqual(got, want) {
		return fmt.Errorf("%s: got %v, want %v", what, got, want)
	}
	return nil
}

// load reads a project whose one source and one pipeline are the sample's.
func (s kindSample) load(t *testing.T) *project.Loaded {
	t.Helper()
	dir := t.TempDir()
	for name, content := range map[string]string{
		project.ProjectFileName: "name: p\nengine: 0.0.0\ndefault_environment: dev\nenvironments:\n  dev:\n" +
			"    host: h\n    database: dw\n    user: u\n    password: {env: TARGET_PASSWORD}\n",
		"sources/src.yaml":      "type: " + s.kind + "\n" + s.keys,
		"pipelines/orders.yaml": "source: src\ntarget: stg.orders\nstrategy: full\n" + s.reads,
	} {
		file := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	loaded, err := project.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	return loaded
}

// source is the sample's source as a source file declares it, or no more than
// its type for a kind no file can declare.
func (s kindSample) source(t *testing.T) *project.Source {
	t.Helper()
	if !slices.Contains(project.SourceKinds, s.kind) {
		return &project.Source{Name: "src", Path: "sources/src.yaml", Type: s.kind}
	}
	return s.load(t).Project.Source("src")
}

var envReference = regexp.MustCompile(`\{env: (\w+)\}`)

// vars are the variables the sample's source file refers to, sorted.
func (s kindSample) vars() []string {
	var names []string
	for _, ref := range envReference.FindAllStringSubmatch(s.keys, -1) {
		names = append(names, ref[1])
	}
	slices.Sort(names)
	return names
}

// misreadLookup has every variable hold a word.
func misreadLookup(string) (string, bool) { return "word", true }

func checkValidate(t *testing.T, s kindSample) error {
	if problems := s.load(t).Problems; len(problems) > 0 {
		return fmt.Errorf("a valid project has problems: %+v", problems)
	}
	return nil
}

func checkSchema(_ *testing.T, s kindSample) error {
	data, err := project.Schema("source")
	if err != nil {
		return err
	}
	var doc struct {
		OneOf []struct {
			Properties struct {
				Type struct{ Enum []string }
			}
		}
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return err
	}
	for _, one := range doc.OneOf {
		if slices.Equal(one.Properties.Type.Enum, []string{s.kind}) {
			return nil
		}
	}
	return fmt.Errorf("the schema of a source file describes no source of type %s", s.kind)
}

func checkEnvVars(t *testing.T, s kindSample) error {
	return same("the variables", s.source(t).EnvVars(), s.vars())
}

func checkResolveProblems(t *testing.T, s kindSample) error {
	problems := s.source(t).ResolveProblems(misreadLookup)
	if len(problems) != 1 || !strings.Contains(problems[0].Message, s.misread) {
		return fmt.Errorf("the problems are %+v, want one of the variable %s", problems, s.misread)
	}
	return nil
}

func checkSecrets(t *testing.T, s kindSample) error {
	p := &project.Project{Sources: []*project.Source{s.source(t)}}
	if got := p.SecretEnvVars(); !slices.Equal(got, s.secrets) {
		return fmt.Errorf("the secrets: got %v, want %v", got, s.secrets)
	}
	return nil
}

// checkConnection stops at the connection values, which are the first thing a
// kind reads: nothing is connected to.
func checkConnection(t *testing.T, s kindSample) error {
	_, err := extract.Connect(context.Background(), nil, s.source(t), misreadLookup, extract.ConnectOptions{})
	if err == nil || !strings.Contains(err.Error(), s.misread) {
		return fmt.Errorf("the error is %v, want one of the variable %s", err, s.misread)
	}
	return nil
}

// input is what a plan of a first run of the sample's pipeline is made from.
func (s kindSample) input() plan.Input {
	return plan.Input{
		Pipeline: "orders", Strategy: project.StrategyFull,
		Source: plan.Source{Name: "src", Type: s.kind, Object: "what it reads", Query: s.query, Columns: []source.Column{s.column}},
		Target: plan.Target{Name: "dw.stg.orders", DatabaseExists: true, SchemaExists: true},
	}
}

func checkPlanSourceType(_ *testing.T, s kindSample) error {
	// Even of a source that was not reached, of which no other switch is asked.
	in := s.input()
	in.Source.Columns, in.Source.Unreachable = nil, "it timed out"
	return same("the source type", plan.Entry(in, plan.Decide(in)).SourceType, s.kind)
}

func checkDerivation(_ *testing.T, s kindSample) error {
	d := plan.Decide(s.input())
	if d.Block != nil {
		return errors.New(d.Block.Message)
	}
	return same("the column's type in the target", d.Definition.Columns[0].Type, s.landsAs)
}

func checkCodePageStrings(_ *testing.T, s kindSample) error {
	in := s.input()
	in.Source.Query = true
	in.Source.Columns = []source.Column{{Name: "note", Type: "VARCHAR", Length: 20, Collation: "Greek_CI_AS"}}
	d := plan.Decide(in)
	return same("refused as a code-page string", d.Block != nil && d.Block.Code == engine.BlockCodePageStringInQuery, s.codePage)
}

// pastWatermark decides a run that reads on from the sample's watermark, or
// with no target a first run.
func (s kindSample) pastWatermark(first bool, change func(*plan.Input)) plan.Decision {
	in := s.input()
	derived := plan.Decide(in).Definition
	name := derived.Columns[0].Name
	in.Strategy, in.Key, in.Watermark = project.StrategyMerge, []string{name}, name
	if !first {
		in.Target.TableExists, in.Target.Managed = true, true
		in.Target.Strategy, in.Target.Key, in.Target.Columns = in.Strategy, in.Key, derived.Columns
		in.Target.Watermark = &source.Watermark{
			Column: s.column.Name, Family: s.watermark.family, SourceType: derived.Columns[0].SourceType,
			Value: &s.watermark.recorded, Source: in.Source.Name, Reads: in.Source.Object,
		}
	}
	if change != nil {
		change(&in)
	}
	return plan.Decide(in)
}

// checkFamily is of a first run: the family is asked for on every run.
func checkFamily(_ *testing.T, s kindSample) error {
	d := s.pastWatermark(true, nil)
	if s.agedBy != "" {
		// It starts no read, so the decision has no watermark.
		if d.Block != nil {
			return errors.New(d.Block.Message)
		}
		if d.Watermark != nil || d.AgedBy == nil {
			return fmt.Errorf("the watermark is %+v and the rows are aged by %+v, want only the second", d.Watermark, d.AgedBy)
		}
		return same("the family of a row's age", d.AgedBy.Family, s.agedBy)
	}
	if s.watermark == nil {
		return same("refused as a watermark", d.Block != nil && d.Block.Code == engine.BlockInvalidWatermark, true)
	}
	if d.Block != nil {
		return errors.New(d.Block.Message)
	}
	return same("the family", d.Watermark.Family, s.watermark.family)
}

func checkOverlap(_ *testing.T, s kindSample) error {
	if s.watermark == nil {
		return nil // checkFamily holds that the kind takes none
	}
	d := s.pastWatermark(false, func(in *plan.Input) { in.Overlap, _ = source.ParseOverlap("2 hours") })
	if d.Block != nil {
		return errors.New(d.Block.Message)
	}
	return same("where the read starts", *d.Watermark.From, s.watermark.overlapped)
}

func checkCut(_ *testing.T, s kindSample) error {
	if s.watermark == nil {
		return nil // likewise
	}
	d := s.pastWatermark(false, func(in *plan.Input) { in.RereadFrom = "2026-12-01" })
	if d.Block != nil {
		return errors.New(d.Block.Message)
	}
	if !strings.Contains(d.Reread, "would have started at "+s.watermark.cut+";") {
		return fmt.Errorf("the reread says %q, want that a run starts at %s", d.Reread, s.watermark.cut)
	}
	return nil
}
