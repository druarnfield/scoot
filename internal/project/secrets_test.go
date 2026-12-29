package project

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

// declareSecrets gives every key of a schema type that is only ever a
// reference, which is what makes it a secret, a variable named for it. It
// goes into the blocks of the file too, and returns the variables' names.
func declareSecrets(file reflect.Value, prefix string) (names []string) {
	for i := range file.NumField() {
		field, tags := file.Field(i), file.Type().Field(i).Tag
		name := prefix + strings.ToUpper(tags.Get("yaml"))
		switch {
		case slices.Contains(strings.Split(tags.Get("scoot"), ","), "ref"):
			field.Set(reflect.ValueOf(Value[string]{Env: name, Pos: Pos{Line: 1, Column: 1}}))
			names = append(names, name)
		case field.Kind() == reflect.Pointer && field.Type().Elem().Kind() == reflect.Struct:
			field.Set(reflect.New(field.Type().Elem()))
			names = append(names, declareSecrets(field.Elem(), name+"_")...)
		}
	}
	slices.Sort(names)
	return names
}

// The kinds of source are the pointers of Source, each named as its `type`
// is. A kind the redactor's list does not name, or a secret key its list
// leaves out, fails here.
func TestEverySecretKeyOfEveryKindOfSourceIsRedacted(t *testing.T) {
	kinds := 0
	for i := range reflect.TypeFor[Source]().NumField() {
		field := reflect.TypeFor[Source]().Field(i)
		if field.Type.Kind() != reflect.Pointer {
			continue
		}
		kinds++
		kind := strings.ToLower(field.Name)
		t.Run(kind, func(t *testing.T) {
			source := &Source{Name: "s", Type: kind}
			declared := reflect.New(field.Type.Elem())
			reflect.ValueOf(source).Elem().Field(i).Set(declared)
			want := declareSecrets(declared.Elem(), "")
			p := &Project{Sources: []*Source{source}}
			if got := p.SecretEnvVars(); !slices.Equal(got, want) {
				t.Errorf("SecretEnvVars = %v, want %v", got, want)
			}
		})
	}
	if kinds < 3 {
		t.Errorf("%d kinds of source walked, want 3 or more", kinds)
	}
}

func TestAKindOfSourceWithNoListOfSecretKeysFails(t *testing.T) {
	defer func() {
		if r, _ := recover().(string); !strings.Contains(r, `"carrier_pigeon"`) {
			t.Errorf("recovered %q, want a panic that names the kind", r)
		}
	}()
	p := &Project{Sources: []*Source{{Name: "s", Type: "carrier_pigeon"}}}
	t.Errorf("SecretEnvVars = %v, want a panic", p.SecretEnvVars())
}

func TestEverySecretKeyOfAnEnvironmentAndOfAPipelineFileIsListed(t *testing.T) {
	env := &Environment{}
	if want := declareSecrets(reflect.ValueOf(env).Elem(), ""); !slices.Equal(namesOf(env.secrets()), want) || len(want) == 0 {
		t.Errorf("an environment's secrets = %v, want %v", namesOf(env.secrets()), want)
	}
	file := &PipelineFile{}
	if want := declareSecrets(reflect.ValueOf(file).Elem(), ""); !slices.Equal(namesOf(file.secrets()), want) {
		t.Errorf("a pipeline file's secrets = %v, want %v", namesOf(file.secrets()), want)
	}
	if got := (&PipelineFile{}).secrets(); len(namesOf(got)) != 0 {
		t.Errorf("a pipeline file that declares no secret has %v", got)
	}
}

func namesOf(values []Value[string]) []string {
	var r refs
	r.all(values)
	return r.sorted()
}

func TestASecretOfAPipelineIsRedactedAndIsAVariableThePipelineNeeds(t *testing.T) {
	workbook := &Pipeline{Name: "payroll", Secrets: []Value[string]{{Env: "WORKBOOK_PASSWORD"}}}
	p := &Project{
		File:      ProjectFile{Environments: map[string]*Environment{"dev": {Password: Value[string]{Env: "DEV_PASSWORD"}}}},
		Pipelines: []*Pipeline{{Name: "orders"}, workbook},
	}
	if got, want := p.SecretEnvVars(), []string{"DEV_PASSWORD", "WORKBOOK_PASSWORD"}; !slices.Equal(got, want) {
		t.Errorf("SecretEnvVars = %v, want %v", got, want)
	}
	if got, want := workbook.EnvVars(), []string{"WORKBOOK_PASSWORD"}; !slices.Equal(got, want) {
		t.Errorf("EnvVars = %v, want %v", got, want)
	}
	if got := p.Pipelines[0].EnvVars(); len(got) != 0 {
		t.Errorf("EnvVars of a pipeline with no secret = %v", got)
	}
}

// What validate reports is what the decoder read a reference for, in a block
// of a file as at its top. No key of a pipeline file is a secret yet, so the
// file here is of a schema of the test's own.
func TestASecretInABlockOfAFileIsListedAmongItsVariables(t *testing.T) {
	type block struct {
		Fields   `yaml:"-"`
		Password Value[string] `yaml:"password" scoot:"ref"`
	}
	var file struct {
		Fields `yaml:"-"`
		Excel  *block `yaml:"excel"`
	}
	d := &decoder{path: "pipelines/payroll.yaml"}
	d.decodeFile([]byte("excel:\n  password: {env: WORKBOOK_PASSWORD}\n"), &file)
	if len(d.problems) != 0 || !slices.Equal(d.envVars, []string{"WORKBOOK_PASSWORD"}) {
		t.Errorf("variables = %v, problems = %v", d.envVars, d.problems)
	}
}
