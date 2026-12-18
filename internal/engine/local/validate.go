package local

import (
	"context"
	"slices"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/project"
)

// Validate checks a project's files without connecting to anything: it opens
// no DuckDB and loads no extension.
func (e *Engine) Validate(ctx context.Context, req engine.ValidateRequest) (result engine.ValidateResult, err error) {
	defer e.newCall().recovered(&err)
	if err := ctx.Err(); err != nil {
		return engine.ValidateResult{}, err
	}
	loaded, err := project.Load(req.ProjectDir)
	if err != nil {
		return engine.ValidateResult{}, err
	}
	problems := loaded.Problems
	if problem, differs := loaded.Project.EngineProblem(engine.Version()); differs {
		// It belongs with the project file's other problems, which come
		// first.
		i := 0
		for i < len(problems) && problems[i].Path == problem.Path && problems[i].Line <= problem.Line {
			i++
		}
		problems = slices.Insert(problems, i, problem)
	}
	return engine.ValidateResult{
		Valid:    len(problems) == 0,
		Files:    orEmpty(loaded.Files),
		EnvVars:  orEmpty(loaded.EnvVars),
		Problems: problems,
	}, nil
}

// orEmpty makes a nil list empty: a list in a result is [], never null.
func orEmpty[T any](list []T) []T {
	if list == nil {
		return []T{}
	}
	return list
}
