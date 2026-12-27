package pipelinerun

import (
	"context"
	"fmt"
	"strings"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/state"
)

// Which group each data file of a group replace pipeline is in (ADR 0022;
// file sources spec #394, section 15). It is told by the file's name alone,
// before a file is read: by the grouping columns that are name parts of the
// file pattern or the file's name. A sheet's name and a row's number are not
// known before the read, and a column of the data is not either, so they say
// nothing of which files are read.

// nameColumn is a grouping column whose value the file's name gives.
type nameColumn struct {
	// part is the place of its name part in the pattern, and -1 for the
	// file's name itself.
	part int
	typ  string
	// text says it is of a text type, whose values are equal as the target's
	// collation has them. Any other's are equal when they are written alike.
	text bool
}

// groupedByName are the pipeline's grouping columns whose values the file's
// name gives.
func groupedByName(p *project.Pipeline) []nameColumn {
	var out []nameColumn
	add := func(part int, typ string) {
		if t, err := definition.ParseWritableType(typ); err == nil {
			text := strings.HasSuffix(t.Name, "char") // char, varchar, nchar and nvarchar
			out = append(out, nameColumn{part: part, typ: t.String(), text: text})
		}
	}
	for _, column := range p.File.GroupBy {
		for i, part := range p.NamePartColumns() {
			if strings.EqualFold(part.Name, column) {
				add(i, part.Type)
			}
		}
		for _, from := range p.FromColumns() {
			if strings.EqualFold(from.Name, column) && from.From == project.FromFileName {
				add(-1, from.Type)
			}
		}
	}
	return out
}

// groupFiles gives each matching file its group, and finds the loaded files
// that no longer match with theirs, where the decision needs them. A loaded
// file whose name the pattern no longer reads has no known group, unless no
// name part is a grouping column.
func (f *Facts) groupFiles(ctx context.Context, s Subject) error {
	if !f.Input.GroupsFiles() || f.Input.Source.Files.Unhashed != "" {
		return nil
	}
	files := f.Input.Source.Files
	matches := make(map[string]bool, len(files.Matching))
	for _, file := range files.Matching {
		matches[file.Name] = true
	}
	for name := range files.List {
		if !matches[name] {
			files.Gone = append(files.Gone, plan.File{Name: name})
		}
	}
	columns := groupedByName(s.Pipeline)
	if len(columns) == 0 {
		return nil // every file is of the one group
	}
	// The files to group, and the value each has of each grouping column.
	var all []*plan.File
	var values [][]string
	named := func(file *plan.File) bool {
		parts, read := f.query.NameValues(file.Name)
		row := make([]string, len(columns))
		for i, column := range columns {
			switch {
			case column.part < 0:
				row[i] = file.Name
			case !read:
				return false
			default:
				row[i] = parts[column.part]
			}
		}
		all, values = append(all, file), append(values, row)
		return true
	}
	for i := range files.Matching {
		// One that is not read stops the pipeline before its group matters.
		named(&files.Matching[i])
	}
	gone := files.Gone
	files.Gone = nil
	var known []*plan.File
	for i := range gone {
		if named(&gone[i]) {
			known = append(known, &gone[i])
		}
	}
	for i, column := range columns {
		if !column.text || f.Input.Target.Collation == "" {
			continue
		}
		texts := make([]string, len(values))
		for n, row := range values {
			texts[n] = row[i]
		}
		same, err := mssql.SameText(ctx, state.WithMetadataWait(s.Environment, s.LockWait), f.Input.Target.Collation, column.typ, texts)
		if err != nil {
			return err
		}
		for n, row := range values {
			row[i] = fmt.Sprint(same[n])
		}
	}
	for n, file := range all {
		// No value of a file's name holds a NUL.
		file.Group = strings.Join(values[n], "\x00")
	}
	for _, file := range known {
		files.Gone = append(files.Gone, *file)
	}
	return nil
}
