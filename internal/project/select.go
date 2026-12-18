package project

import (
	"fmt"
	"slices"
	"strings"

	"github.com/druarnfield/scoot/internal/engine"
)

// tagSelector starts a selector that names a tag; any other selector is an
// exact pipeline name.
const tagSelector = "tag:"

// Select gives the pipelines a command works on, in name order: the union of
// the selectors, or every pipeline when there is none, less those the
// excludes match. A selector that matches nothing is the engine error
// selector_matches_nothing; a selection that comes out empty is
// empty_selection.
func (p *Project) Select(selectors, excludes []string) ([]*Pipeline, error) {
	if len(p.Pipelines) == 0 {
		return nil, selectionError(engine.CodeEmptySelection, "the project has no pipelines")
	}
	for _, selector := range slices.Concat(selectors, excludes) {
		if !slices.ContainsFunc(p.Pipelines, func(pipeline *Pipeline) bool { return matches(selector, pipeline) }) {
			return nil, selectionError(engine.CodeSelectorMatchesNothing, "the selector %q matches no pipeline", selector)
		}
	}
	matchesAny := func(selectors []string, pipeline *Pipeline) bool {
		return slices.ContainsFunc(selectors, func(selector string) bool { return matches(selector, pipeline) })
	}
	var selected []*Pipeline
	for _, pipeline := range p.Pipelines {
		if (len(selectors) == 0 || matchesAny(selectors, pipeline)) && !matchesAny(excludes, pipeline) {
			selected = append(selected, pipeline)
		}
	}
	if len(selected) == 0 {
		return nil, selectionError(engine.CodeEmptySelection, "--exclude removes every selected pipeline")
	}
	return selected, nil
}

func matches(selector string, pipeline *Pipeline) bool {
	if tag, ok := strings.CutPrefix(selector, tagSelector); ok {
		return slices.Contains(pipeline.File.Tags, tag)
	}
	return selector == pipeline.Name
}

func selectionError(code engine.ErrorCode, format string, args ...any) error {
	return &engine.Error{Code: code, Message: fmt.Sprintf(format, args...), Problems: []engine.Problem{}}
}
