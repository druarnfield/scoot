// SKETCH for #527.
//
// Package plan, in the parts that name a kind today (inventory of #521,
// section 3.4). plan gets the kind as a name, Source.Type, and looks its
// description up once.
package plan

import (
	"errors"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/sketch/kind-contract/internal/kinds"
	"github.com/druarnfield/scoot/sketch/kind-contract/internal/sourcekind"
)

// Source is what a plan knows of a pipeline's source (plan/decide.go).
type Source struct {
	Name, Type, Object string
	Columns            []source.Column
	Query              bool
	Unreachable        string
	// UnreachableInSentences is the new field (#524, point 8): pipelinerun
	// sets it from connected.IsInSentences.
	UnreachableInSentences bool
}

// kind: plan/decide.go:201. An empty type is SQL Server, as today.
func (s Source) kind() sourcekind.Description {
	name := s.Type
	if name == "" {
		name = "sqlserver"
	}
	k, ok := kinds.Named(name)
	if !ok {
		panic("the plan's source type: the source kind " + name + " is not in the list")
	}
	return k
}

// readsFiles: plan/decide.go:198, at its eight places.
func (s Source) readsFiles() bool {
	_, ok := kinds.Files(s.kind())
	return ok
}

// unread: plan/decide.go:429. The first arm asks the mark and no kind.
func unread(src Source) (sentence string) {
	switch {
	case src.UnreachableInSentences:
		return "the source %s could not be connected to: %s"
	case src.Unreachable != "" && src.readsFiles():
		return "the source %s could not be connected to: %s"
	}
	return "the source %s could not be connected to: %s; check its connection values and that it is up"
}

// derive: plan/decide.go:1119-1178. The step for ssas before the switch,
// the switch with a case for each kind, and the check for sqlserver after
// it are one call. takeFromTarget runs between the type refusal and
// SQL Server's check today, and touches only an SSAS definition, so the
// order of the blocks is kept.
func derive(src Source, rename map[string]string) (definition.Definition, []source.Column, *sourcekind.Refusal, error) {
	got, err := src.kind().Derive(sourcekind.Extract{
		Object: src.Object, Columns: src.Columns, Query: src.Query, Rename: rename,
	})
	var refused *sourcekind.Refusal
	switch {
	case errors.As(err, &refused):
		return definition.Definition{}, nil, refused, nil // blocked(refused.Code, refused.Message)
	case err != nil:
		return definition.Definition{}, nil, nil, err // in.refusedType(err), as today
	}
	return got.Definition, got.Columns, nil, nil
}

// watermarkFamily: plan/watermark.go:82-113. Three answers, and the type
// switch needs no default that panics: the three are the contract's, not
// one for each kind.
func watermarkFamily(src Source, column source.Column, landsAs definition.Column) source.Family {
	switch w := src.kind().Watermark().(type) {
	case sourcekind.StartAtSource:
		return w.Family(column, src.Query)
	case sourcekind.RowAge:
		// The family of the type the column lands as: shared code, here.
		// It asks source.SQLServerWatermark, because the type is the
		// target's and the target is a SQL Server: see the README.
		return ""
	case sourcekind.NoWatermark:
		// Refused by validate.
	}
	return ""
}

// less and cut: plan/watermark.go:143-167. They are reached only with a
// StartAtSource in hand, so their two panics go.
func less(w sourcekind.StartAtSource, c source.Column, value string, o source.Overlap) string {
	return w.Less(c, value, o)
}

// settlesForNothing: plan/decide.go:935, which names s3 today.
func settlesForNothing(src Source) bool {
	files, ok := kinds.Files(src.kind())
	return ok && files.ListedWhole
}

// The sweep with no effect: plan/sweep.go:83, which names ssas today.
// "%s reads an SSAS source, where no pipeline can declare a watermark, ..."
func noSweepForNoWatermark(src Source) (aSource string, ok bool) {
	_, ok = src.kind().Watermark().(sourcekind.NoWatermark)
	return src.kind().Wording().ASource, ok
}
