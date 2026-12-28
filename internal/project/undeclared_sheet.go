package project

import (
	"fmt"
	"strings"

	"github.com/druarnfield/scoot/internal/engine"
)

// A workbook pipeline that declares no columns yet (file sources spec #394,
// section 22). validate refuses it, and no run reads it: but its author has
// not seen the sheet's cells yet, and `scoot preview` is where they are
// shown. So the problems that say only that nothing is declared of the sheet
// are told apart here from every other, which a preview refuses as a run
// does.

// What validate says of a pipeline that reads data files and lists no
// columns, and of a workbook pipeline with no excel block.
const (
	needsColumns    = "format: %s needs columns, the list of every column it loads, each with its type"
	needsExcelBlock = "format: excel needs an excel block, which says with every_row_has the columns every row of data holds"
)

// DeclaresNoColumns reports whether the pipeline reads a workbook and has
// no columns key: nothing is declared of its sheet table yet.
func (p *Pipeline) DeclaresNoColumns() bool {
	return p.ReadsFiles() && p.File.Format == FormatExcel && !p.File.seen["columns"]
}

// ProblemsOfAPreview are the project's problems that stand in the way of a
// preview of one pipeline. A preview needs the pipeline and its source and
// nothing else of the project, so the problems of another pipeline's files
// and of a source the pipeline does not read are passed over: those of the
// project file, of the pipeline's own file and of its source's file stand.
// Of a workbook pipeline with no columns, those that say only that it
// declares nothing of its sheet table yet are passed over too. With no
// pipeline, every problem stands.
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
	undeclared := p.DeclaresNoColumns()
	var out []engine.Problem
	for _, problem := range l.Problems {
		m := problem.Message
		switch {
		case problem.Path == p.Path:
			if undeclared && (m == fmt.Sprintf(needsColumns, FormatExcel) || m == needsExcelBlock || strings.HasSuffix(m, `missing required key "every_row_has"`)) {
				continue
			}
		case problem.Path == source:
		case strings.HasPrefix(problem.Path, PipelinesDir+"/"), strings.HasPrefix(problem.Path, SourcesDir+"/"):
			continue // a file the pipeline does not use
		}
		out = append(out, problem)
	}
	return out
}
