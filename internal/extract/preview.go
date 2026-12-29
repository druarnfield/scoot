package extract

import (
	"context"
	"errors"
	"slices"

	"github.com/druarnfield/scoot/internal/fileread"
	"github.com/druarnfield/scoot/internal/suggest"
)

// The preview of one data file (file sources spec #394, section 22): its
// records beside what a run would make of them, and what its name gives its
// file columns.

// FileRecords is what one CSV data file holds, and what a run would make of
// it.
type FileRecords = fileread.Preview

// NameColumn is a file column as one data file fills it.
type NameColumn struct {
	Name string
	// Part says the column is a name part's, and From is otherwise what its
	// entry declares: FileName, fileread.SheetName or fileread.RowNumber.
	Part bool
	From string
	// Type is the column's SQL Server type as the pipeline writes it, or the
	// one it gets.
	Type string
	// Value is what the file's name gives it; empty for a column a row fills,
	// and for a text that does not fit. Misfit is then why, as a sentence.
	Value, Misfit string
}

// FileSheets is what one workbook holds, sheet by sheet and row by row, and
// what a run would make of it.
type FileSheets = fileread.SheetsPreview

// FileSheet is one sheet of a workbook, row by row, and SheetCell one cell
// as the workbook stores it.
type (
	FileSheet = fileread.SheetPreview
	SheetCell = fileread.SheetCell
)

// previewer is an opened source query one of whose files can be previewed.
type previewer interface {
	records(ctx context.Context, name string, most int) (FileRecords, error)
	sheets(ctx context.Context, name string, most, last int, declared bool) (FileSheets, error)
	nameColumns(name string) ([]NameColumn, error)
}

// FileRecords reads one CSV data file of the listing and gives its records
// beside what each became, at most so many of them, or all when most is
// negative. Nothing of it is staged for a load.
func (q *SourceQuery) FileRecords(ctx context.Context, name string, most int) (FileRecords, error) {
	query, ok := q.opened.(previewer)
	if !ok {
		return FileRecords{}, errors.New("this source query reads no data files")
	}
	return query.records(ctx, name, most)
}

// FileSheets reads one workbook of the listing as a run would and says what
// became of each row of the sheets the pipeline reads, with the values of at
// most so many rows of data, or of all when most is negative, and of the last
// so many of each sheet. Where the
// pipeline declares no columns yet, declared is false, and the sheets' cells
// are shown as the workbook stores them. Nothing of it is staged for a load.
func (q *SourceQuery) FileSheets(ctx context.Context, name string, most, last int, declared bool) (FileSheets, error) {
	query, ok := q.opened.(previewer)
	if !ok {
		return FileSheets{}, errors.New("this source query reads no data files")
	}
	return query.sheets(ctx, name, most, last, declared)
}

func (l *listedFiles) sheets(ctx context.Context, name string, most, last int, declared bool) (FileSheets, error) {
	file, err := l.ofTheListing(name)
	if err != nil {
		return FileSheets{}, err
	}
	read, err := l.readerOf(ctx, file)
	if err != nil {
		return FileSheets{}, err
	}
	if !declared {
		return read.StoredSheets(ctx, most)
	}
	return read.PreviewSheets(ctx, l.source.db, most, last)
}

// DraftBook reads one workbook of the listing for scoot suggest to guess
// from: its sheets' cells, at most so many rows of each. Nothing is staged.
func (q *SourceQuery) DraftBook(ctx context.Context, name string, most int) (suggest.Book, error) {
	query, ok := q.opened.(*listedFiles)
	if !ok {
		return suggest.Book{}, errors.New("this source query reads no data files")
	}
	file, err := query.ofTheListing(name)
	if err != nil {
		return suggest.Book{}, err
	}
	read, err := query.readerOf(ctx, file)
	if err != nil {
		return suggest.Book{}, err
	}
	return read.DraftBook(ctx, most)
}

// NameColumns are the pipeline's file columns as one data file of the
// listing fills them, in the extract's order. The file is not opened.
func (q *SourceQuery) NameColumns(name string) ([]NameColumn, error) {
	query, ok := q.opened.(previewer)
	if !ok {
		return nil, errors.New("this source query reads no data files")
	}
	return query.nameColumns(name)
}

func (l *listedFiles) ofTheListing(name string) (ListedFile, error) {
	at := slices.IndexFunc(l.found.FileSet, func(f ListedFile) bool { return f.Name == name })
	if at < 0 {
		return ListedFile{}, errors.New("the listing has no data file " + name)
	}
	return l.found.FileSet[at], nil
}

func (l *listedFiles) records(ctx context.Context, name string, most int) (FileRecords, error) {
	file, err := l.ofTheListing(name)
	if err != nil {
		return FileRecords{}, err
	}
	read, err := l.readerOf(ctx, file)
	if err != nil {
		return FileRecords{}, err
	}
	return read.Preview(ctx, l.source.db, most)
}

func (l *listedFiles) nameColumns(name string) ([]NameColumn, error) {
	file, err := l.ofTheListing(name)
	if err != nil {
		return nil, err
	}
	// Read again: a listing keeps what does not fit of its first files only.
	values, misfits := readNameParts(name, l.parts, file.NameParts)
	var out []NameColumn
	for i, part := range l.parts {
		c := NameColumn{Name: part.Name, Part: true, Type: part.Type, Value: values[i]}
		for _, m := range misfits {
			if m.Part == part.Name {
				c.Misfit = `"` + m.Text + `" ` + m.Reason
			}
		}
		out = append(out, c)
	}
	// The name parts of a workbook's sheet pattern, which each sheet gives.
	for _, part := range l.query.SheetParts {
		out = append(out, NameColumn{Name: part.Name, From: fileread.SheetPart, Type: part.Type})
	}
	for _, from := range l.query.From {
		c := NameColumn{Name: from.Name, From: from.From, Type: from.Type}
		if from.From == FileName {
			c.Value = name
		}
		out = append(out, c)
	}
	return out, nil
}

// NoWorkbookPassword says a failure is an encrypted workbook for which no
// password is declared.
func NoWorkbookPassword(err error) bool { return fileread.NoPassword(err) }
