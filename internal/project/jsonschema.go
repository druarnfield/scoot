package project

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/druarnfield/scoot/internal/conversion"
	"github.com/druarnfield/scoot/internal/source"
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
		var kinds []any
		for _, kind := range SourceKinds {
			one, err := g.source(kind)
			if err != nil {
				return nil, err
			}
			kinds = append(kinds, one)
		}
		doc = map[string]any{"title": "A source file, sources/<name>.yaml", "oneOf": kinds}
	case "pipeline":
		doc = g.object(reflect.TypeFor[PipelineFile](), "A pipeline file, pipelines/**/<name>.yaml")
		// Exactly one way to say what is read, and a format with data files
		// and with nothing else.
		doc["oneOf"] = oneKeyOf(readKeys...)
		doc["dependentRequired"] = map[string]any{"files": []any{"format"}, "format": []any{"files"}, "except": []any{"files"}, "no_files": []any{"files"}, "settled_for": []any{"files"}, "csv": []any{"files"}, "excel": []any{"files"}}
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

// source describes a source file of one kind.
func (g *schemaGen) source(kind string) (map[string]any, error) {
	switch kind {
	case SourceOracle:
		return g.object(reflect.TypeFor[OracleSource](), "An Oracle source"), nil
	case SourceSQLServer:
		out := g.object(reflect.TypeFor[SQLServerSource](), "A SQL Server source")
		out["oneOf"] = loginRule()
		return out, nil
	case SourceSSAS:
		out := g.object(reflect.TypeFor[SSASSource](), "An SSAS source")
		// An instance's port is looked up, so a source never gives both.
		out["not"] = map[string]any{"required": []any{"port", "instance"}}
		out["oneOf"] = loginRule()
		return out, nil
	case SourceLocal:
		return g.object(reflect.TypeFor[LocalSource](), "A local file source"), nil
	case SourceSFTP:
		out := g.object(reflect.TypeFor[SFTPSource](), "An SFTP file source")
		// One login, and one way to check the server's host key.
		out["allOf"] = []any{
			map[string]any{"oneOf": oneKeyOf("password", "private_key")},
			map[string]any{"oneOf": oneKeyOf("host_key", "known_hosts", "trust_host_key")},
		}
		out["dependentRequired"] = map[string]any{"private_key_passphrase": []any{"private_key"}}
		return out, nil
	case SourceFTP:
		return g.object(reflect.TypeFor[FTPSource](), "An FTP file source"), nil
	case SourceS3:
		return g.object(reflect.TypeFor[S3Source](), "An S3 file source"), nil
	}
	return nil, &UnnamedKindError{Switch: "the schema of a source file", Kind: kind}
}

// enums are the closed value sets of string fields, by "Type.Field".
var enums = map[string][]string{
	"OracleSource.Type":    {SourceOracle},
	"SQLServerSource.Type": {SourceSQLServer},
	"SSASSource.Type":      {SourceSSAS},
	"LocalSource.Type":     {SourceLocal},
	"SFTPSource.Type":      {SourceSFTP},
	"FTPSource.Type":       {SourceFTP},
	"S3Source.Type":        {SourceS3},

	"OracleSource.NativeEncryption": NativeLevels,
	"OracleSource.DataIntegrity":    NativeLevels,

	"Environment.Authentication":     AuthenticationValues,
	"SQLServerSource.Authentication": AuthenticationValues,
	"SSASSource.Authentication":      AuthenticationValues,

	"Environment.Encrypt":     EncryptValues,
	"Environment.TLSMin":      TLSVersions,
	"SQLServerSource.Encrypt": EncryptValues,
	"SQLServerSource.TLSMin":  TLSVersions,
	"FTPSource.Encrypt":       FTPEncryptValues,
	"FTPSource.TLSMin":        TLSVersions,
	"S3Source.TLSMin":         TLSVersions,

	"PipelineFile.Language": {LanguageDAX, LanguageMDX},
	"Chunks.Type":           {ChunkText, ChunkInteger, ChunkDate},
	"PipelineFile.Strategy": strategies,
	"PipelineFile.Format":   formats,
	"PipelineFile.NoFiles":  {NoFilesOK},

	"ColumnOverride.Duration": {"hours", "minutes", "seconds", "days"},
	"ColumnOverride.From":     froms,
	"CSV.Encoding":            encodings,

	"PipelineFile.DuplicateKeys": {DuplicatesFail, DuplicatesNewest},
}

// loginRule is the rule of a SQL Server connection's login keys: the literal
// `authentication: windows` refuses user and password, and anything else, a
// reference included, needs both.
func loginRule() []any {
	windows := map[string]any{"const": AuthenticationWindows}
	never := map[string]any{"not": map[string]any{}}
	return []any{
		map[string]any{
			"title":      "Windows authentication: no user and no password",
			"properties": map[string]any{"authentication": windows, "user": never, "password": never},
			"required":   []any{"authentication"},
		},
		map[string]any{
			"title": "A user and a password",
			"not": map[string]any{
				"properties": map[string]any{"authentication": windows},
				"required":   []any{"authentication"},
			},
			"required": []any{"user", "password"},
		},
	}
}

// oneKeyOf is the rule that exactly one of some keys is given.
func oneKeyOf(keys ...string) []any {
	out := make([]any, len(keys))
	for i, key := range keys {
		out[i] = map[string]any{"required": []any{key}}
	}
	return out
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
			if prop["$ref"] != nil {
				// A connection value: one of the set, or a reference.
				delete(prop, "$ref")
				oneOf := []any{map[string]any{"type": "string", "enum": toAny(values)}}
				if f.Name == "TLSMin" {
					// A version may be written plain, which YAML reads as a number.
					oneOf = append(oneOf, map[string]any{"type": "number", "enum": numbers(values)})
				}
				prop["oneOf"] = append(oneOf, map[string]any{"$ref": "#/$defs/" + g.envRef()})
			} else {
				prop["enum"] = toAny(values)
			}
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

func numbers(values []string) []any {
	out := make([]any, len(values))
	for i, v := range values {
		out[i] = json.Number(v)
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
		if p := f.Tag.Get("pattern"); p != "" {
			return map[string]any{"oneOf": []any{
				map[string]any{"type": "string", "pattern": p},
				map[string]any{"$ref": "#/$defs/" + g.envRef()},
			}}
		}
		lit, _ := t.FieldByName("Literal")
		return map[string]any{"$ref": "#/$defs/" + g.value(lit.Type)}
	}
	if t == reflect.TypeFor[ColumnPlace]() {
		return map[string]any{"oneOf": []any{
			map[string]any{"type": "integer", "minimum": 1},
			map[string]any{"type": "string", "pattern": "^[A-Za-z]{1,3}$"},
		}}
	}
	if t == reflect.TypeFor[Texts]() {
		one := map[string]any{"type": "string", "minLength": 1}
		return map[string]any{"oneOf": []any{one, map[string]any{"type": "array", "minItems": 1, "items": one}}}
	}
	switch t.Kind() {
	case reflect.String:
		if f.Name == "Overlap" {
			// Kept as written, so that of a number may be given plain.
			return map[string]any{"oneOf": []any{
				map[string]any{"type": "integer", "minimum": 1, "maximum": 999999},
				map[string]any{"type": "string", "pattern": source.OverlapSyntax},
			}}
		}
		out := g.str(f)
		if f.Name == "SettledFor" {
			out["pattern"] = SettledForSyntax
		}
		return out
	case reflect.Bool:
		return map[string]any{"type": "boolean"}
	case reflect.Int:
		out := map[string]any{"type": "integer"}
		if m := f.Tag.Get("minimum"); m != "" {
			out["minimum"] = number(f, "minimum", m)
		}
		if m := f.Tag.Get("maximum"); m != "" {
			out["maximum"] = number(f, "maximum", m)
		}
		return out
	case reflect.Pointer:
		out := g.object(t.Elem(), "")
		delete(out, "title")
		if t.Elem() == reflect.TypeFor[Chunks]() {
			out["oneOf"] = oneKeyOf("values", "query", "query_file")
			out["dependentRequired"] = map[string]any{"type": []any{"values"}, "values": []any{"type"}}
		}
		return out
	case reflect.Slice:
		if f.Name == "Values" {
			// A chunk value is kept as written, so a whole number may be
			// given plain.
			return map[string]any{"type": "array", "minItems": 1, "items": map[string]any{
				"oneOf": []any{map[string]any{"type": "string"}, map[string]any{"type": "integer"}},
			}}
		}
		out := map[string]any{"type": "array", "items": g.str(f)}
		if f.Name == "Negative" {
			out["items"] = map[string]any{"type": "string", "enum": []any{conversion.Brackets, conversion.TrailingMinus}}
		}
		if f.Name == "DependsOn" {
			out["maxItems"] = 0 // reserved: absent or empty
		}
		return out
	case reflect.Map:
		if t.Elem().Kind() == reflect.String {
			return map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string", "minLength": 1}}
		}
		elem := t.Elem().Elem()
		item := g.object(elem, "")
		delete(item, "title")
		if elem == reflect.TypeFor[ColumnOverride]() {
			// The words of a bit column are given together.
			item["dependentRequired"] = map[string]any{"yes": []any{"no"}, "no": []any{"yes"}}
			// A pipeline that reads data files may write an entry as its
			// type alone, and one that reads Parquet files as nothing.
			item = map[string]any{"oneOf": []any{map[string]any{"type": "string", "minLength": 1}, item, map[string]any{"type": "null"}}}
		}
		out := map[string]any{"type": "object", "additionalProperties": item}
		if elem == reflect.TypeFor[Environment]() {
			item["oneOf"] = loginRule()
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
		out["maxLength"] = number(f, "maxLength", m)
	}
	return out
}

// number reads a tag that holds a whole number.
func number(f reflect.StructField, tag, text string) int {
	n, err := strconv.Atoi(text)
	if err != nil {
		panic(fmt.Sprintf("project: bad %s on %s", tag, f.Name))
	}
	return n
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
