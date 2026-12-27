package extract

import (
	"fmt"
	"slices"
	"strings"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/filepattern"
	"github.com/druarnfield/scoot/internal/fileread"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/sqltext"
)

// The file columns of an extract (ADR 0024; file sources spec #394, section
// 6), for every format in one place. A value comes from one of two: the
// data file's name, which is known here and is the same for all of its
// rows, or the format reader, which alone knows the row it is reading
// (fileread.RowColumn).

// FileName is the From of a column that holds the data file's whole name
// under its source's root. The others are fileread.SheetName and
// fileread.RowNumber.
const FileName = "file_name"

// NamePartColumn is what a pipeline declares of the column of one name part:
// its SQL Server type as the pipeline writes it, and how a date is written
// in the name.
type NamePartColumn struct {
	Name, Type, Format string
	Nullable           bool
}

// FromColumn is a column a pipeline declares with from: FileName,
// fileread.SheetName or fileread.RowNumber.
type FromColumn struct {
	Name, From, Type string
	Nullable         bool
}

// NameMisfit is the text of a name part in one data file's name that does
// not fit the part's type. Reason says why, as the rest of a sentence that
// starts with the text.
type NameMisfit struct {
	File, Part, Text, Type, Reason string
}

// shownMisnamed is how many data files a listing keeps the name misfits of.
const shownMisnamed = 10

// namePart is a name part's column with the reader of its text.
type namePart struct {
	NamePartColumn
	reads *fileread.NamePart
	// duckDB is the DuckDB type its values are cast to.
	duckDB string
}

// nameParts are the columns of the pattern's name parts, in its order.
func (f Files) nameParts(pattern *filepattern.Pattern) ([]namePart, error) {
	var out []namePart
	for _, name := range pattern.Parts() {
		c := NamePartColumn{Name: name, Type: definition.NamePartType, Nullable: true}
		if at := slices.IndexFunc(f.NameParts, func(d NamePartColumn) bool { return strings.EqualFold(d.Name, name) }); at >= 0 {
			c = f.NameParts[at]
		}
		reads, err := fileread.NewNamePart(c.Type, c.Format)
		if err != nil {
			return nil, fmt.Errorf("the name part %s: %w", name, err)
		}
		declared, _ := definition.ParseWritableType(c.Type) // NewNamePart read it
		out = append(out, namePart{c, reads, declared.DuckDB()})
	}
	return out, nil
}

// readNameParts reads the texts of one name's parts as their types.
func readNameParts(file string, parts []namePart, texts []string) (values []string, misfits []NameMisfit) {
	for i, part := range parts {
		value, reason := part.reads.Read(texts[i])
		if reason != "" {
			misfits = append(misfits, NameMisfit{File: file, Part: part.Name, Text: texts[i], Type: part.reads.Type(), Reason: reason})
		}
		values = append(values, value)
	}
	return values, misfits
}

// ofTheName says that some file column is given by the data file's name, or
// is a name part of the sheet pattern, which the reader gives as text and
// the extract casts to its type: a file's rows then move into the extract
// table through selected, even when the file is the only one.
func (f Files) ofTheName(parts []namePart) bool {
	return len(parts) > 0 || len(f.SheetParts) > 0 || slices.ContainsFunc(f.From, func(c FromColumn) bool { return c.From == FileName })
}

// ofTheReader are the file columns the format reader fills, and the names of
// every one, which no column of the data may have.
func (f Files) ofTheReader(parts []namePart) (rows []fileread.RowColumn, all []string) {
	for _, part := range parts {
		all = append(all, part.Name)
	}
	for _, part := range f.SheetParts {
		all = append(all, part.Name)
		rows = append(rows, fileread.RowColumn{Name: part.Name, From: fileread.SheetPart, Type: part.Type, Format: part.Format})
	}
	for _, c := range f.From {
		all = append(all, c.Name)
		if c.From != FileName {
			rows = append(rows, fileread.RowColumn{Name: c.Name, From: c.From})
		}
	}
	return rows, all
}

// fileColumns are the file columns as the source query gives them, which
// stand after the columns of the data: the name parts, then the from
// columns, each with the type the pipeline declares or the one it gets.
func (f Files) fileColumns(parts []namePart) []source.Column {
	var out []source.Column
	for _, part := range parts {
		out = append(out, source.Column{Name: part.Name, Type: part.Type, Nullable: part.Nullable})
	}
	for _, part := range f.SheetParts {
		out = append(out, source.Column{Name: part.Name, Type: part.Type, Nullable: part.Nullable})
	}
	for _, c := range f.From {
		out = append(out, source.Column{Name: c.Name, Type: c.Type, Nullable: c.Nullable})
	}
	return out
}

// selected are the columns of the extract in their order, each a DuckDB
// expression over the table the reader made of one data file: the data's,
// which are named, then the name parts, then the from columns.
func (f Files) selected(data []string, parts []namePart, file ListedFile) string {
	var out []string
	for _, name := range data {
		out = append(out, sqltext.DuckName(name))
	}
	for i, part := range parts {
		out = append(out, fmt.Sprintf("CAST(%s AS %s) AS %s", sqltext.String(file.values[i]), part.duckDB, sqltext.DuckName(part.Name)))
	}
	for _, part := range f.SheetParts {
		// The reader gives the part's value as DuckDB casts text to its type.
		duckDB := "VARCHAR"
		if declared, err := definition.ParseWritableType(part.Type); err == nil {
			duckDB = declared.DuckDB()
		}
		out = append(out, fmt.Sprintf("CAST(%[1]s AS %[2]s) AS %[1]s", sqltext.DuckName(part.Name), duckDB))
	}
	for _, c := range f.From {
		if c.From == FileName {
			out = append(out, fmt.Sprintf("CAST(%s AS VARCHAR) AS %s", sqltext.String(file.Name), sqltext.DuckName(c.Name)))
		} else {
			out = append(out, sqltext.DuckName(c.Name))
		}
	}
	return strings.Join(out, ", ")
}
