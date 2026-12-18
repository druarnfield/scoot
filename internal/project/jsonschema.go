package project

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

// SchemaKinds are the file kinds that have a published JSON Schema, each
// committed as schemas/<kind>.schema.json.
var SchemaKinds = []string{"project", "source", "pipeline"}

// Schema returns the JSON Schema (draft 2020-12) of a file kind, generated
// from the types that decode the file. The output is deterministic, so the
// committed copy can be compared byte for byte.
func Schema(kind string) ([]byte, error) {
	g := &schemaGen{defs: map[string]any{}}
	var doc map[string]any
	switch kind {
	case "project":
		doc = g.object(reflect.TypeFor[ProjectFile](), "The project file, scoot_project.yaml")
	case "source":
		doc = map[string]any{
			"title": "A source file, sources/<name>.yaml",
			"oneOf": []any{
				g.object(reflect.TypeFor[OracleSource](), "An Oracle source"),
				g.object(reflect.TypeFor[SQLServerSource](), "A SQL Server source"),
			},
		}
	case "pipeline":
		doc = g.object(reflect.TypeFor[PipelineFile](), "A pipeline file, pipelines/**/<name>.yaml")
		// Exactly one way to say what is read.
		doc["oneOf"] = []any{
			map[string]any{"required": []any{"table"}},
			map[string]any{"required": []any{"query"}},
			map[string]any{"required": []any{"query_file"}},
		}
	default:
		return nil, fmt.Errorf("project: no schema for file kind %q", kind)
	}
	doc["$schema"] = "https://json-schema.org/draft/2020-12/schema"
	if len(g.defs) > 0 {
		doc["$defs"] = g.defs
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(doc); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// enums are the closed value sets of string fields, by "Type.Field".
var enums = map[string][]string{
	"OracleSource.Type":     {SourceOracle},
	"SQLServerSource.Type":  {SourceSQLServer},
	"PipelineFile.Strategy": {StrategyFull, StrategyAppend, StrategyGroupReplace},
}

type schemaGen struct {
	defs map[string]any
}

// object describes a struct by its yaml tags: the keys it declares and no
// others.
func (g *schemaGen) object(typ reflect.Type, title string) map[string]any {
	props := map[string]any{}
	var required []any
	for i := 0; i < typ.NumField(); i++ {
		f := typ.Field(i)
		key := f.Tag.Get("yaml")
		if key == "" || key == "-" {
			continue
		}
		opts := strings.Split(f.Tag.Get("scoot"), ",")
		prop := g.field(f, slices.Contains(opts, "ref"))
		if values, ok := enums[typ.Name()+"."+f.Name]; ok {
			prop["enum"] = toAny(values)
		}
		props[key] = prop
		if slices.Contains(opts, "required") {
			required = append(required, key)
		}
	}
	out := map[string]any{
		"title":                title,
		"type":                 "object",
		"properties":           props,
		"additionalProperties": false,
	}
	if len(required) > 0 {
		out["required"] = required
	}
	return out
}

func toAny(values []string) []any {
	out := make([]any, len(values))
	for i, v := range values {
		out[i] = v
	}
	return out
}

// field describes one struct field by its declared type.
func (g *schemaGen) field(f reflect.StructField, refOnly bool) map[string]any {
	out := g.typ(f.Type, f, refOnly)
	if d := f.Tag.Get("default"); d != "" {
		var v any
		if err := json.Unmarshal([]byte(d), &v); err != nil {
			panic(fmt.Sprintf("project: bad default %q on %s", d, f.Name))
		}
		out["default"] = v
	}
	return out
}

func (g *schemaGen) typ(t reflect.Type, f reflect.StructField, refOnly bool) map[string]any {
	if strings.HasPrefix(t.Name(), "Value[") {
		if refOnly {
			return map[string]any{"$ref": "#/$defs/" + g.envRef()}
		}
		lit, _ := t.FieldByName("Literal")
		return map[string]any{"$ref": "#/$defs/" + g.value(lit.Type)}
	}
	switch t.Kind() {
	case reflect.String:
		return g.str(f)
	case reflect.Bool:
		return map[string]any{"type": "boolean"}
	case reflect.Int:
		return map[string]any{"type": "integer"}
	case reflect.Slice:
		out := map[string]any{"type": "array", "items": g.str(f)}
		if f.Name == "DependsOn" {
			out["maxItems"] = 0 // reserved: absent or empty
		}
		return out
	case reflect.Map:
		elem := t.Elem().Elem()
		item := g.object(elem, "")
		delete(item, "title")
		if elem == reflect.TypeFor[ColumnOverride]() {
			item["minProperties"] = 1
		}
		out := map[string]any{"type": "object", "additionalProperties": item}
		if elem == reflect.TypeFor[Environment]() {
			out["minProperties"] = 1
		}
		return out
	}
	panic(fmt.Sprintf("project: no schema for %s (field %s)", t, f.Name))
}

func (g *schemaGen) str(f reflect.StructField) map[string]any {
	out := map[string]any{"type": "string"}
	if p := f.Tag.Get("pattern"); p != "" {
		out["pattern"] = p
	}
	if m := f.Tag.Get("maxLength"); m != "" {
		n, err := strconv.Atoi(m)
		if err != nil {
			panic(fmt.Sprintf("project: bad maxLength on %s", f.Name))
		}
		out["maxLength"] = n
	}
	return out
}

// envRef defines {env: NAME}, a reference to an environment variable.
func (g *schemaGen) envRef() string {
	g.defs["envRef"] = map[string]any{
		"title":                "A reference to an environment variable",
		"type":                 "object",
		"properties":           map[string]any{"env": map[string]any{"type": "string", "pattern": "^[A-Za-z_][A-Za-z0-9_]*$"}},
		"required":             []any{"env"},
		"additionalProperties": false,
	}
	return "envRef"
}

// value defines a connection value of a literal type: the literal, or an
// {env: NAME} reference.
func (g *schemaGen) value(lit reflect.Type) string {
	name := "value_" + lit.Kind().String()
	jsonType := map[reflect.Kind]string{reflect.String: "string", reflect.Int: "integer", reflect.Bool: "boolean"}[lit.Kind()]
	g.defs[name] = map[string]any{
		"title": article(jsonType) + " " + jsonType + " or a reference to an environment variable",
		"oneOf": []any{
			map[string]any{"type": jsonType},
			map[string]any{"$ref": "#/$defs/" + g.envRef()},
		},
	}
	return name
}

func article(word string) string {
	if strings.ContainsRune("aeiou", rune(word[0])) {
		return "An"
	}
	return "A"
}
