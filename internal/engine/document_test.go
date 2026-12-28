package engine_test

// ADR 0007: every list of a JSON document a command prints is a list, never
// null. A document is printed through engine.Document, which holds that
// whatever the engine left nil, so a document added later needs only to be
// named here (and a command that prints one by another way fails the test
// of internal/cli that looks for it).

import (
	"encoding/json"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
)

// documents are the JSON documents the commands print, and the engine's
// error, which a command prints the problems of.
var documents = []any{
	engine.PlanResult{}, engine.RunResult{}, engine.PreviewResult{}, engine.SuggestResult{},
	engine.FilesListResult{}, engine.FilesForgetResult{}, engine.FilesAcceptResult{},
	engine.StatusResult{}, engine.ValidateResult{}, engine.DoctorResult{}, engine.Error{},
}

func TestNoListOfADocumentACommandPrintsIsNull(t *testing.T) {
	nullable := map[string]bool{}
	for _, zero := range documents {
		kind := reflect.TypeOf(zero)
		for how, value := range map[string]reflect.Value{
			"its zero value":                          reflect.Zero(kind),
			"every pointer set and every list nil":    filled(kind, false, 0),
			"every list holding one row of nil lists": filled(kind, true, 0),
		} {
			doc, err := engine.Document(value.Interface())
			if err != nil {
				t.Errorf("%s, %s: %v", kind, how, err)
				continue
			}
			var read any
			if err := json.Unmarshal(doc, &read); err != nil {
				t.Fatalf("%s, %s: the document is not JSON: %v", kind, how, err)
			}
			for _, at := range nullLists(kind, read, kind.Name(), nullable) {
				t.Errorf("%s, from %s: the list %s is null or absent in %s", kind, how, at, doc)
			}
		}
	}
	// The lists that are null where there is none are these of the plan
	// document, which step 1 released so, and no other: a new one is a
	// decision against ADR 0007, and is added here by whoever makes it.
	var marked []string
	for at := range nullable {
		marked = append(marked, at)
	}
	sort.Strings(marked)
	want := []string{
		"PlanResult.pipelines[].clustered_index", "PlanResult.pipelines[].definition",
		"PlanResult.pipelines[].definition_changes[].from.clustered_index", "PlanResult.pipelines[].definition_changes[].to.clustered_index",
	}
	sort.Strings(want)
	if strings.Join(marked, "\n") != strings.Join(want, "\n") {
		t.Errorf("the lists marked list:\"null_when_none\" are\n  %s\nwant\n  %s", strings.Join(marked, "\n  "), strings.Join(want, "\n  "))
	}
	// What the engine gave is kept: a list with rows is not emptied, and
	// the value handed over is not changed.
	given := engine.ValidateResult{Problems: []engine.Problem{{Path: "scoot.yaml", Line: 2, Message: "unknown key"}}}
	doc, err := engine.Document(given)
	if err != nil || !strings.Contains(string(doc), `"problems":[{"path":"scoot.yaml","line":2,`) {
		t.Errorf("a list with a row is printed as %s (%v)", doc, err)
	}
	var result engine.PreviewResult
	if _, err := engine.Document(&result); err != nil || result.Columns != nil {
		t.Errorf("the value handed over was changed (%v): its columns are %v", err, result.Columns)
	}
}

// filled is a value of a type with every pointer set, and every list nil or,
// with rows, holding one row made the same way.
func filled(kind reflect.Type, rows bool, depth int) reflect.Value {
	out := reflect.New(kind).Elem()
	if depth > 12 || kind.Implements(reflect.TypeFor[json.Marshaler]()) {
		return out
	}
	switch kind.Kind() {
	case reflect.Pointer:
		at := reflect.New(kind.Elem())
		at.Elem().Set(filled(kind.Elem(), rows, depth+1))
		out.Set(at)
	case reflect.Struct:
		for i := range kind.NumField() {
			if kind.Field(i).IsExported() {
				out.Field(i).Set(filled(kind.Field(i).Type, rows, depth+1))
			}
		}
	case reflect.Slice:
		if rows {
			out.Set(reflect.Append(out, filled(kind.Elem(), rows, depth+1)))
		}
	}
	return out
}

// nullLists are the lists of a type that a document read back holds as null
// or does not hold.
func nullLists(kind reflect.Type, read any, path string, nullable map[string]bool) []string {
	if kind.Implements(reflect.TypeFor[json.Marshaler]()) {
		return nil
	}
	switch kind.Kind() {
	case reflect.Pointer:
		if read == nil {
			return nil // an object that is not there is null
		}
		return nullLists(kind.Elem(), read, path, nullable)
	case reflect.Slice:
		if kind.Elem().Kind() == reflect.Uint8 {
			return nil // bytes are a text
		}
		rows, ok := read.([]any)
		if !ok {
			return []string{path}
		}
		var out []string
		for _, row := range rows {
			out = append(out, nullLists(kind.Elem(), row, path+"[]", nullable)...)
		}
		return out
	case reflect.Struct:
		fields, ok := read.(map[string]any)
		if !ok {
			return nil
		}
		var out []string
		for i := range kind.NumField() {
			field := kind.Field(i)
			name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
			if !field.IsExported() || name == "-" {
				continue
			}
			if name == "" {
				name = field.Name
			}
			if field.Tag.Get("list") == engine.NullWhenNone {
				nullable[path+"."+name] = true
				if fields[name] == nil {
					if _, present := fields[name]; !present {
						out = append(out, path+"."+name)
					}
					continue
				}
			}
			out = append(out, nullLists(field.Type, fields[name], path+"."+name, nullable)...)
		}
		return out
	}
	return nil
}
