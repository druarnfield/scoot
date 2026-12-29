package project

import (
	"strings"

	"github.com/druarnfield/scoot/internal/engine"
)

// What validate says of a pipeline that reads data files and lists no
// columns.
const needsColumns = "format: %s needs columns, the list of every column it loads, each with its type"

// ProblemsOfAPreview are the project's problems that stand in the way of a
// preview of one pipeline. A preview needs the pipeline and its source and
// nothing else of the project, so the problems of another pipeline's files
// and of a source the pipeline does not read are passed over: those of the
// project file, of the pipeline's own file and of its source's file stand.
// With no pipeline, every problem stands.
func (l Loaded) ProblemsOfAPreview(p *Pipeline) []engine.Problem {
	if p == nil {
		return l.Problems
	}
	source := SourcesDir + "/" + p.File.Source + extension
	if l.Project != nil {
		if src := l.Project.Source(p.File.Source); src != nil {
			source = src.Path
		}
	}
	var out []engine.Problem
	for _, problem := range l.Problems {
		switch {
		case problem.Path == p.Path:
		case problem.Path == source:
		case strings.HasPrefix(problem.Path, PipelinesDir+"/"), strings.HasPrefix(problem.Path, SourcesDir+"/"):
			continue // a file the pipeline does not use
		}
		out = append(out, problem)
	}
	return out
}
