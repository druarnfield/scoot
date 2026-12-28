package pipelinerun

import (
	"context"
	"fmt"
	"strings"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/extract"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/project"
)

// Preview of a pipeline that reads data files (file sources spec #394,
// section 22): what one of its files holds, against what the pipeline
// declares. It needs the pipeline's source and nothing of an environment.
//
// A Parquet file's preview is of its columns: its footer against the
// declaration. A CSV file's is of its header and its records, each beside
// what it became. A workbook's is of its sheets, row by row, with what became
// of each row; one whose pipeline declares no columns yet shows its cells as
// they are stored. What a file's name gives is the same for each.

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
	// Columns are the columns the pipeline loads, those of the data each
	// against the file's, and then the file columns.
	Columns []PreviewColumn
	// NotLoaded are the file's columns the pipeline does not load.
	NotLoaded []NotLoadedColumn
	// Records are what a file read as records holds; nil for any other, and
	// for one that could not be read to its end. Its values are in the order
	// of the columns of the data.
	Records *extract.FileRecords
	// Sheets are a workbook's sheets, row by row; nil for any other format.
	// Undeclared says the pipeline declares no columns yet, and the rows
	// are the sheets' cells as stored.
	Sheets     []fileSheet
	Undeclared bool
	// Compared is the whole file set compared; nil unless it was asked for.
	Compared *extract.FilesCompared
	// Problems are what a run would fail on, as far as the file and the
	// names of the matching files show.
	Problems []string
}

type fileSheet = extract.FileSheet

// NotLoadedColumn is a column of the file the pipeline does not load: its
// name as the file writes it, its place from 1, and the type the file states,
// empty where it states none.
type NotLoadedColumn struct {
	Name     string
	Position int
	Type     string
}

// PreviewColumn is one column the pipeline loads, against the file.
type PreviewColumn struct {
	Name string
	// From is what of the data file a file column holds, one of engine's
	// PreviewFrom; empty for a column of the data. Value is what the file's
	// name gives it, nil for one a row fills or whose text does not fit.
	From  string
	Value *string
	// Declared is the type the pipeline declares; empty when it declares
	// none. Optional says a file may lack the column.
	Declared string
	Optional bool
	// InFile and FileType are the file's column of the name; empty when the
	// file lacks it. Position is its place there, from 1, or 0.
	InFile, FileType string
	Position         int
	// LandsAs is the SQL Server type it lands as; empty when nothing gives
	// one.
	LandsAs string
	Note    string
}

// PreviewFile previews one data file of a pipeline that reads them: the one
// named, or with no name the newest that matches. With all it compares the
// whole file set too. most is how many records are shown of a file read as
// records, or negative for every one, and last how many of the last rows of
// data of each sheet of a workbook are shown too. The error is a
// *PreviewRefused, or that of a file that could not be read.
func PreviewFile(ctx context.Context, conn *extract.Connection, p *project.Pipeline, named string, all bool, most, last int) (FilePreview, error) {
	if !p.ReadsFiles() {
		return FilePreview{}, refused("the pipeline %s reads no data file: preview shows what a pipeline would read from one", p.Name)
	}
	switch {
	case p.File.Format != project.FormatParquet && p.File.Format != project.FormatCSV && p.File.Format != project.FormatExcel:
		return FilePreview{}, refused("preview is not yet built for the format %s: it shows a CSV file's records, a workbook's rows and a Parquet file's columns", p.File.Format)
	case p.File.Format == project.FormatCSV && all:
		return FilePreview{}, refused("only Parquet files are compared with each other: each CSV file is matched to the pipeline's columns by its own header, so name the one to preview")
	case p.File.Format == project.FormatExcel && all:
		return FilePreview{}, refused("only Parquet files are compared with each other: each workbook's sheet table is found by its own header, so name the one to preview")
	}
	query, out, fromName, err := pickFile(ctx, conn, p, named, "preview")
	if err != nil {
		return FilePreview{}, err
	}
	defer query.Close()
	if p.File.Format == project.FormatCSV {
		records, err := query.FileRecords(ctx, out.File, most)
		if err != nil {
			return FilePreview{}, err
		}
		out.asRecords(p, records)
		out.fileColumns(p, fromName)
		return out, nil
	}
	if p.File.Format == project.FormatExcel {
		if err := out.asSheets(ctx, p, query, out.File, most, last); err != nil {
			return FilePreview{}, err
		}
		out.fileColumns(p, fromName)
		return out, nil
	}
	footer, err := query.FileFooter(ctx, out.File)
	if err != nil {
		// The file's name is shown all the same.
		out.Problems = append(out.Problems, err.Error())
		out.unread(p)
		out.fileColumns(p, fromName)
		return out, nil
	}
	out.against(p, footer)
	out.fileColumns(p, fromName)
	if all {
		listing := query.Files()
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

// pickFile lists a pipeline's data files and picks the one to show: the one
// named, or with no name the newest that matches. It gives the opened query,
// which its caller closes, the preview as far as the listing fills it, and
// what the file's name gives the pipeline's file columns. to says what is
// done with the file, for the refusal of a pattern that matches none.
func pickFile(ctx context.Context, conn *extract.Connection, p *project.Pipeline, named, to string) (*extract.SourceQuery, FilePreview, []extract.NameColumn, error) {
	query, err := conn.Open(ctx, queryOf(p), extract.Options{Once: true})
	if err != nil {
		return nil, FilePreview{}, nil, refused("the data files %s could not be listed on the source %s: %v", p.File.Files, p.File.Source, err)
	}
	out, fromName, err := pickListed(query, p, named, to)
	if err != nil {
		query.Close()
		return nil, FilePreview{}, nil, err
	}
	return query, out, fromName, nil
}

func pickListed(query *extract.SourceQuery, p *project.Pipeline, named, to string) (FilePreview, []extract.NameColumn, error) {
	listing := query.Files()
	if listing == nil {
		return FilePreview{}, nil, refused("the source %s lists no data file", p.File.Source)
	}
	misnamed := plan.NameProblems(p.File.Source, *filesOf(p, listing))
	switch {
	case len(listing.FileSet) == 0 && len(misnamed) > 0:
		return FilePreview{}, nil, refused("%s", strings.Join(misnamed, "; "))
	case len(listing.FileSet) == 0:
		return FilePreview{}, nil, refused("no data file matches %s on the source %s, so there is none to %s", p.File.Files, p.File.Source, to)
	}
	out := FilePreview{Matched: listing.Matched, Problems: misnamed}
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
		return FilePreview{}, nil, refused("%s is not a data file that matches %s on the source %s: give a name as scoot lists it under the root, such as %s",
			named, p.File.Files, p.File.Source, listing.FileSet[0].Name)
	}
	out.File = shown.Name
	fromName, err := query.NameColumns(shown.Name)
	return out, fromName, err
}

// declaredColumn is a column of the data as the pipeline declares it.
func declaredColumn(c project.FileColumn) PreviewColumn {
	column := PreviewColumn{Name: c.Name, Optional: c.Optional}
	if c.Type != "" {
		column.Declared = writtenType(c.Type)
		column.LandsAs = column.Declared
	}
	return column
}

// writtenType is a type of a validated pipeline as scoot spells it.
func writtenType(typ string) string {
	if declared, err := definition.ParseWritableType(typ); err == nil {
		return declared.String()
	}
	return typ
}

// asRecords sets the pipeline's columns against one CSV file's header, with
// its records.
func (v *FilePreview) asRecords(p *project.Pipeline, records extract.FileRecords) {
	for i, c := range p.FileColumns() {
		column := declaredColumn(c)
		found := records.Columns[i].Found
		var headers []string
		for _, h := range found {
			headers = append(headers, h.Header)
		}
		column.InFile = strings.Join(headers, " and ")
		if len(found) == 1 {
			column.Position = found[0].Place
		}
		switch loads := records.Columns[i].Loads; {
		case loads && len(found) == 0:
			// Where the file has no record nothing was looked for.
			if c.Optional {
				column.Note = "not in the file: NULL"
			}
		case loads:
		case len(found) == 0:
			column.Note = "not in the file"
		case len(found) > 1:
			column.Note = "more than once in the file"
		default:
			column.Note = fmt.Sprintf("not where its entry says: column: %d", c.Position)
		}
		v.Columns = append(v.Columns, column)
	}
	for _, h := range records.NotLoaded {
		v.NotLoaded = append(v.NotLoaded, NotLoadedColumn{Name: h.Header, Position: h.Place})
	}
	if records.Failure != nil {
		v.Problems = append(v.Problems, records.Failure.Error())
	}
	if records.Complete {
		v.Records = &records
	}
}

// asSheets goes through one workbook's sheets row by row: as a run would
// read them, or as their stored cells where the pipeline declares no columns
// yet.
func (v *FilePreview) asSheets(ctx context.Context, p *project.Pipeline, query *extract.SourceQuery, name string, most, last int) error {
	v.Undeclared = p.DeclaresNoColumns()
	sheets, err := query.FileSheets(ctx, name, most, last, !v.Undeclared)
	if err != nil {
		return err
	}
	if v.Sheets = sheets.Sheets; v.Sheets == nil {
		v.Sheets = []fileSheet{}
	}
	if sheets.Failure != nil {
		v.Problems = append(v.Problems, sheets.Failure.Error())
	}
	// Where each column is on a sheet is said sheet by sheet.
	v.unread(p)
	return nil
}

// unread lists the pipeline's columns of a file that could not be read.
func (v *FilePreview) unread(p *project.Pipeline) {
	for _, c := range p.FileColumns() {
		v.Columns = append(v.Columns, declaredColumn(c))
	}
}

// fileColumns adds the pipeline's file columns as the file shown fills them.
func (v *FilePreview) fileColumns(p *project.Pipeline, columns []extract.NameColumn) {
	for _, c := range columns {
		column := PreviewColumn{Name: c.Name, LandsAs: writtenType(c.Type), Note: c.Misfit}
		for name, entry := range p.File.Columns {
			if entry != nil && entry.Type != "" && strings.EqualFold(name, c.Name) {
				column.Declared = column.LandsAs
			}
		}
		switch {
		case c.Part:
			column.From = engine.PreviewFromNamePart
		case c.From == extract.FileName:
			column.From = engine.PreviewFromFileName
		default:
			column.From = c.From
		}
		if c.Misfit == "" && (c.Part || c.From == extract.FileName) {
			column.Value = &c.Value
		}
		v.Columns = append(v.Columns, column)
	}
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
		column := declaredColumn(c)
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
			column.InFile, column.FileType, column.Position = has.Name, has.Type, found[0]+1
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
			v.NotLoaded = append(v.NotLoaded, NotLoadedColumn{Name: has.Name, Position: i + 1, Type: has.Type})
		}
	}
}
