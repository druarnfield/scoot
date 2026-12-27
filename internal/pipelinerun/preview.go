package pipelinerun

import (
	"context"
	"fmt"
	"strings"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/extract"
	"github.com/druarnfield/scoot/internal/project"
)

// Preview of a pipeline that reads data files (file sources spec #394,
// section 22): what one of its files holds, against what the pipeline
// declares. It needs the pipeline's source and nothing of an environment.
//
// Built for Parquet, whose preview is of columns: a file's footer against
// the declaration. A format read as rows (CSV, a workbook) adds its rows to
// FilePreview and a case to PreviewFile.

// PreviewRefused is the error of a preview that cannot be made, in words
// for whoever asked for it.
type PreviewRefused struct{ Why string }

func (e *PreviewRefused) Error() string { return e.Why }

func refused(format string, args ...any) error {
	return &PreviewRefused{Why: fmt.Sprintf(format, args...)}
}

// FilePreview is what a pipeline would read from one data file.
type FilePreview struct {
	// Matched is how many files match the pattern, and File the one shown.
	Matched int
	File    string
	// Columns are the columns the pipeline loads, each against the file's.
	Columns []PreviewColumn
	// NotLoaded are the file's columns the pipeline does not load.
	NotLoaded []extract.FooterColumn
	// Compared is the whole file set compared; nil unless it was asked for.
	Compared *extract.FilesCompared
	// Problems are what a run would fail on, as far as the file shows.
	Problems []string
}

// PreviewColumn is one column the pipeline loads, against the file.
type PreviewColumn struct {
	Name string
	// Declared is the type the pipeline declares; empty when it declares
	// none. Optional says a file may lack the column.
	Declared string
	Optional bool
	// InFile and FileType are the file's column of the name; empty when the
	// file lacks it.
	InFile, FileType string
	// LandsAs is the SQL Server type it lands as; empty when nothing gives
	// one.
	LandsAs string
	Note    string
}

// PreviewFile previews one data file of a pipeline that reads them: the one
// named, or with no name the newest that matches. With all it compares the
// whole file set too. The error is a *PreviewRefused, or that of a file that
// could not be read.
func PreviewFile(ctx context.Context, conn *extract.Connection, p *project.Pipeline, named string, all bool) (FilePreview, error) {
	if !p.ReadsFiles() {
		return FilePreview{}, refused("the pipeline %s reads no data file: preview shows what a pipeline would read from one", p.Name)
	}
	if p.File.Format != project.FormatParquet {
		return FilePreview{}, refused("preview is not yet built for the format %s: it shows the columns of a Parquet file", p.File.Format)
	}
	query, err := conn.Open(ctx, queryOf(p), extract.Options{Once: true})
	if err != nil {
		return FilePreview{}, refused("the data files %s could not be listed on the source %s: %v", p.File.Files, p.File.Source, err)
	}
	defer query.Close()
	listing := query.Files()
	if listing == nil || len(listing.FileSet) == 0 {
		return FilePreview{}, refused("no data file matches %s on the source %s, so there is none to preview", p.File.Files, p.File.Source)
	}
	out := FilePreview{Matched: listing.Matched}
	// The newest by its modified time, and of two as new the later name.
	shown := listing.FileSet[0]
	for _, file := range listing.FileSet {
		if named == "" && !file.Modified.Before(shown.Modified) {
			shown = file
		}
		if named != "" && file.Name == named {
			shown = file
		}
	}
	if named != "" && shown.Name != named {
		return FilePreview{}, refused("%s is not a data file that matches %s on the source %s: give a name as scoot lists it under the root, such as %s",
			named, p.File.Files, p.File.Source, listing.FileSet[0].Name)
	}
	out.File = shown.Name
	footer, err := query.FileFooter(ctx, shown.Name)
	if err != nil {
		return FilePreview{}, err
	}
	out.against(p, footer)
	if all {
		names := make([]string, len(listing.FileSet))
		for i, file := range listing.FileSet {
			names[i] = file.Name
		}
		compared, err := query.CompareFiles(ctx, names)
		if err != nil {
			return FilePreview{}, err
		}
		out.Compared = &compared
	}
	return out, nil
}

// against sets the pipeline's columns against one file's footer.
func (v *FilePreview) against(p *project.Pipeline, footer extract.FileFooter) {
	listed := p.FileColumns()
	if len(listed) == 0 {
		for _, c := range footer.Columns {
			listed = append(listed, project.FileColumn{Name: c.Name, Nullable: true})
		}
	}
	if footer.FileColumn != "" {
		v.Problems = append(v.Problems, footer.FileColumn)
	}
	loaded := map[int]bool{}
	for _, c := range listed {
		column := PreviewColumn{Name: c.Name, Optional: c.Optional}
		if c.Type != "" {
			column.Declared = c.Type
			// Validated, so it parses.
			if declared, err := definition.ParseWritableType(c.Type); err == nil {
				column.Declared = declared.String()
			}
			column.LandsAs = column.Declared
		}
		var found []int
		for i, has := range footer.Columns {
			if strings.EqualFold(has.Name, c.Name) {
				found = append(found, i)
				loaded[i] = true
			}
		}
		switch {
		case len(found) == 0 && c.Optional && c.Type != "":
			column.Note = "not in the file: NULL"
		case len(found) == 0 && c.Optional:
			column.Note = "not in the file: NULL, under the type another file of the run states"
		case len(found) == 0:
			column.Note = "not in the file"
			v.Problems = append(v.Problems, fmt.Sprintf("the data file %s has no column %s: list it as optional, which gives NULL where a file lacks it, or take it out of columns", footer.Name, c.Name))
		case len(found) > 1:
			column.InFile = footer.Columns[found[0]].Name + " and " + footer.Columns[found[1]].Name
			column.Note = "twice in the file"
			v.Problems = append(v.Problems, fmt.Sprintf("the data file %s has two columns named %s, %s and %s: a column is found by its name, whatever its case, so neither can be loaded",
				footer.Name, c.Name, footer.Columns[found[0]].Name, footer.Columns[found[1]].Name))
		default:
			has := footer.Columns[found[0]]
			column.InFile, column.FileType = has.Name, has.Type
			lands, ok := definition.ParquetLandsAs(has.Type)
			switch {
			case !ok:
				column.LandsAs, column.Note = "", "no SQL Server type"
				v.Problems = append(v.Problems, fmt.Sprintf("the column %s is %s, a type with no SQL Server type: leave it out of the pipeline's columns, which then lists every column it loads", has.Name, has.Type))
			case c.Type != "":
				column.Note = "converted from the file's type"
				if strings.EqualFold(lands, column.Declared) {
					column.Note = ""
				}
			default:
				column.LandsAs = lands
				if lands == definition.UnknownLengthString || lands == definition.UnknownLengthBytes {
					column.Note = "no length in the file: declare a type to give it its own"
				}
			}
		}
		v.Columns = append(v.Columns, column)
	}
	for i, has := range footer.Columns {
		if !loaded[i] {
			v.NotLoaded = append(v.NotLoaded, has)
		}
	}
}
