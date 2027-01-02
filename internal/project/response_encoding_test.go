package project_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/druarnfield/scoot/internal/project"
)

// The key response_encoding of an SSAS source (the SSAS reader spec #581,
// section 8): optional, binary or text, text when left out, a plain value.

const plainCube = "type: ssas\nhost: ssas01\ndatabase: Sales\nuser: CORP\\reader\npassword: {env: P}\n"

func TestTheResponseEncodingOfAnSSASSource(t *testing.T) {
	for name, tc := range map[string]struct {
		source string
		want   []string
	}{
		"left out": {plainCube, nil},
		"text":     {plainCube + "response_encoding: text\n", nil},
		"binary":   {plainCube + "response_encoding: binary\n", nil},
		"another value": {
			plainCube + "response_encoding: fast\n",
			[]string{`:6: response_encoding: "fast" is not a response encoding; it is binary or text`},
		},
		"another case": {
			plainCube + "response_encoding: Binary\n",
			[]string{`:6: response_encoding: "Binary" is not a response encoding; it is binary or text`},
		},
		"nothing": {
			plainCube + "response_encoding: \"\"\n",
			[]string{`:6: response_encoding: "" is not a response encoding; it is binary or text`},
		},
		"a reference to the environment": {
			plainCube + "response_encoding: {env: ENCODING}\n",
			[]string{":6: response_encoding: expected a string"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			var want []string
			for _, w := range tc.want {
				want = append(want, cubePath+w)
			}
			wantProblems(t, load(t, cube(tc.source)), want...)
		})
	}
}

func TestOnlyAnSSASSourceTakesAResponseEncoding(t *testing.T) {
	for kind, source := range map[string]string{
		"oracle":    "type: oracle\nhost: h\nservice_name: s\nuser: u\npassword: {env: P}\n",
		"sqlserver": "type: sqlserver\nhost: h\ndatabase: d\nuser: u\npassword: {env: P}\n",
		"local":     "type: local\nroot: /data\n",
	} {
		t.Run(kind, func(t *testing.T) {
			lines := 1
			for _, c := range source {
				if c == '\n' {
					lines++
				}
			}
			loaded := load(t, validProject().with(files{"sources/other.yaml": source + "response_encoding: text\n"}))
			wantProblems(t, loaded, "sources/other.yaml:"+string(rune('0'+lines))+`: unknown key "response_encoding"`)
		})
	}
}

func TestTheResponseEncodingResolves(t *testing.T) {
	for written, want := range map[string]string{
		"":                            project.ResponseText,
		"response_encoding: text\n":   project.ResponseText,
		"response_encoding: binary\n": project.ResponseBinary,
	} {
		p := loadValid(t, cube(plainCube+written))
		got, problems := p.Source("sales_cube").SSAS.ResolveAt(cubePath, func(string) (string, bool) { return "x", true })
		if len(problems) != 0 || got.ResponseEncoding != want {
			t.Errorf("with %q the source resolves to the response encoding %q, problems %v; want %q", written, got.ResponseEncoding, problems, want)
		}
	}
	if project.ResponseText != "text" || project.ResponseBinary != "binary" {
		t.Errorf("the values are %q and %q, want text and binary", project.ResponseText, project.ResponseBinary)
	}
}

// The key in the source file's JSON Schema: a contract once released (ADR
// 0007).
func TestTheSourceSchemaHasTheResponseEncoding(t *testing.T) {
	wantValid(t, "source", plainCube)
	wantValid(t, "source", plainCube+"response_encoding: text\n")
	wantValid(t, "source", plainCube+"response_encoding: binary\n")
	wantInvalid(t, "source", plainCube+"response_encoding: fast\n", "response_encoding")
	wantInvalid(t, "source", plainCube+"response_encoding: {env: ENCODING}\n", "response_encoding")
	wantInvalid(t, "source", "type: sqlserver\nhost: h\ndatabase: d\nuser: u\npassword: {env: P}\nresponse_encoding: text\n", "response_encoding")
	wantInvalid(t, "source", "type: oracle\nhost: h\nservice_name: s\nuser: u\npassword: {env: P}\nresponse_encoding: text\n", "response_encoding")

	var doc struct {
		OneOf []struct {
			Properties map[string]json.RawMessage `json:"properties"`
		} `json:"oneOf"`
	}
	if err := json.Unmarshal(committed(t, "source"), &doc); err != nil {
		t.Fatal(err)
	}
	holders := 0
	for _, kind := range doc.OneOf {
		raw, ok := kind.Properties["response_encoding"]
		if !ok {
			continue
		}
		holders++
		var got map[string]any
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Fatal(err)
		}
		want := map[string]any{"type": "string", "enum": []any{"binary", "text"}, "default": "text"}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("schemas/source.schema.json describes response_encoding as %v, want %v", got, want)
		}
		var typ struct{ Enum []string }
		if err := json.Unmarshal(kind.Properties["type"], &typ); err != nil || !reflect.DeepEqual(typ.Enum, []string{"ssas"}) {
			t.Errorf("the source kind that holds response_encoding is %v, want ssas alone", typ.Enum)
		}
	}
	if holders != 1 {
		t.Errorf("%d source kinds hold response_encoding in schemas/source.schema.json, want 1", holders)
	}
}
