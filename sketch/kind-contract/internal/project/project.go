// SKETCH for #527.
//
// Package project, in the parts that name a kind today. Seven switches with
// a case for each kind (inventory of #521, section 4) become seven reads of
// the description or the declaration, and none has a default arm that
// panics.
package project

import (
	"reflect"
	"strings"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/sketch/kind-contract/internal/kinds"
	"github.com/druarnfield/scoot/sketch/kind-contract/internal/sourcekind"
)

// Source is one file under sources/. Kind and Declared take the place of
// Type and the seven pointer fields (project/load.go:45); both are nil when
// the file's type could not be read.
type Source struct {
	Name, Path string
	Kind       sourcekind.Description
	Declared   sourcekind.Declaration
}

// Type is the kind's name, for the callers that pass it on as a string.
func (s *Source) Type() string {
	if s.Kind == nil {
		return ""
	}
	return s.Kind.Name()
}

// decodeSource: project/load.go:502. Seven cases are one lookup.
func decodeSource(typ string, decodeStruct func(reflect.Value), source *Source) (problem string) {
	kind, ok := kinds.Named(typ)
	if !ok {
		names := kinds.Names()
		last := len(names) - 1
		return "type: expected " + strings.Join(names[:last], ", ") + " or " + names[last]
	}
	source.Kind, source.Declared = kind, kind.New()
	decodeStruct(reflect.ValueOf(source.Declared).Elem())
	return ""
}

// validateSource: project/validate.go:105.
func validateSource(source *Source, r sourcekind.Report) {
	if source.Declared != nil {
		source.Declared.Check(r)
	}
}

// secrets: project/secrets.go:17, whose panic goes.
func (s *Source) secrets() []sourcekind.Value[string] {
	if s.Declared == nil {
		return nil
	}
	return s.Declared.Secrets()
}

// ResolveProblems: project/resolve.go:268.
func (s *Source) ResolveProblems(lookup sourcekind.Lookup) []engine.Problem {
	if s.Declared == nil {
		return nil
	}
	return s.Declared.ResolveProblems(s.Path, lookup)
}

// EnvVars: project/resolve.go:214. Every Value field of the declaration
// that is a reference, found by reflection in place of a list by hand.
func (s *Source) EnvVars() []string { panic("sketch") }

// The schema of a source file: project/jsonschema.go:64. The struct is
// New()'s, the title is Wording().ASource with its first letter raised, and
// the extra rules and the enums are Schema()'s.

// The rules of a pipeline file: project/validate.go:246-304. The switch in
// three groups is a type switch on the three answers of Reads.
func validatePipeline(source *Source) {
	switch source.Kind.Reads().(type) {
	case sourcekind.Statements:
		// statementKeys; query files end .dax or .mdx; language, chunks,
		// the placeholder, the read-only guard, rename, the time limit.
		// These rules stay in project: see FINDING 1 in kinds/ssas/ssas.go.
	case sourcekind.TablesAndQueries:
		// readKeys; ssasOnly refuses the keys of a statement pipeline;
		// strategy, noFiles, overrides.
	case sourcekind.DataFiles:
		// fileKeys, csvBlock, excelBlock; fileStrategy, fileColumns.
	}
	// `watermark`, `duplicate_keys: newest` and `overlap`
	// (project/validate.go:427-476) ask the watermark and no kind:
	if none, ok := source.Kind.Watermark().(sourcekind.NoWatermark); ok {
		a := source.Kind.Wording().A
		_ = "watermark: " + a + " source takes no watermark: " + none.Reason
		_ = "duplicate_keys: newest needs a watermark, and " + a + " source takes none"
		_ = "overlap: needs a watermark, and " + a + " source takes none"
	}
}
