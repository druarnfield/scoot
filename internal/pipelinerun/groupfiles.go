package pipelinerun

import (
	"context"
	"maps"
	"slices"
	"strconv"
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
	files := f.Input.Source.Files
	if files.Unhashed != "" || !f.Input.GroupsFiles() {
		return nil
	}
	names := make([]string, len(files.Matching))
	matches := make(map[string]bool, len(files.Matching))
	for i, file := range files.Matching {
		names[i], matches[file.Name] = file.Name, true
	}
	for _, name := range slices.Sorted(maps.Keys(files.List)) {
		if !matches[name] {
			names = append(names, name)
		}
	}
	groups, err := f.groupsOf(ctx, s, names)
	if err != nil {
		return err
	}
	for i, name := range names {
		group, known := groups[name]
		switch {
		case i < len(files.Matching):
			// One whose name is not read blocks the pipeline before its group
			// matters.
			files.Matching[i].Group = group
		case known:
			files.Gone = append(files.Gone, plan.File{Name: name, Group: group})
		}
	}
	return nil
}

// groupsOf are the groups of the data files named, by name, without those
// whose name does not tell it.
func (f *Facts) groupsOf(ctx context.Context, s Subject, names []string) (map[string]string, error) {
	columns := groupedByName(s.Pipeline)
	read := make(map[string][]string, len(names))
	for _, name := range names {
		if row, ok := f.valuesOf(name, columns); ok {
			read[name] = row
		}
	}
	for i, column := range columns {
		// With no database there is no collation, and the pipeline is blocked.
		if !column.text || f.Input.Target.Collation == "" {
			continue
		}
		var texts []string
		for _, row := range read {
			texts = append(texts, row[i])
		}
		same, err := mssql.SameText(ctx, state.WithMetadataWait(s.Environment, s.LockWait), f.Input.Target.Collation, column.typ, texts)
		if err != nil {
			return nil, err
		}
		for _, row := range read {
			row[i] = strconv.FormatInt(same[row[i]], 10)
		}
	}
	groups := make(map[string]string, len(read))
	for name, row := range read {
		// No value of a file's name holds a NUL.
		groups[name] = strings.Join(row, "\x00")
	}
	return groups, nil
}

// valuesOf are the values a data file's name gives the columns, and false
// where the pattern does not read a name part one of them needs.
func (f *Facts) valuesOf(name string, columns []nameColumn) ([]string, bool) {
	row := make([]string, len(columns))
	for i, column := range columns {
		if column.part < 0 {
			row[i] = name
			continue
		}
		parts, read := f.query.NameValues(name)
		if !read {
			return nil, false
		}
		row[i] = parts[column.part]
	}
	return row, true
}
