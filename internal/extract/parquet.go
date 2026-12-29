package extract

import (
	"context"
	"errors"
	"slices"

	"github.com/druarnfield/scoot/internal/fileread"
	"github.com/druarnfield/scoot/internal/source"
)

// A Parquet file set (file sources spec #394, section 9, ADR 0025). A
// Parquet file states its columns' types, so a pipeline may leave a
// column's type out, or list no column at all. The columns of its extract
// are then known only once the footers of its file set are read and
// compared, which is asked for once the file set is decided and before any
// row is read.

// FilesCompared is what the footers of a Parquet file set said.
type FilesCompared struct {
	// Files is how many footers were read, and Bytes the size of those
	// files.
	Files int
	Bytes int64
	// Differ is the first column the files do not agree on; nil when they
	// agree on every column the pipeline loads.
	Differ *FilesDiffer
}

// FilesDiffer is a column two files of one file set disagree on. One has it
// as OneType; Other has it as OtherType, or lacks it when that is empty.
type FilesDiffer struct {
	Column           string
	One, OneType     string
	Other, OtherType string
}

// FileFooter is what one Parquet file states of its columns, each with the
// type it states, in the file's order.
type FileFooter struct {
	Name    string
	Columns []FooterColumn
	// FileColumn says that a column of the file has the name of one of the
	// pipeline's file columns, which fails a run that reads the file; empty
	// when none has.
	FileColumn string
}

// FooterColumn is one column of a Parquet file: its name as the file writes
// it and its type as the file states it, in the definition package's
// spelling.
type FooterColumn struct {
	Name, Type string
}

// footerReader is an opened source query over Parquet files.
type footerReader interface {
	comparesFiles() bool
	compare(ctx context.Context, names []string) (FilesCompared, error)
	footer(ctx context.Context, name string) (FileFooter, error)
}

// ComparesFiles reports whether the extract's columns are known only from
// the files: the pipeline reads Parquet files and lists no column, or lists
// one with no type. Columns then gives no type for such a column until
// CompareFiles has been called.
func (q *SourceQuery) ComparesFiles() bool {
	query, ok := q.opened.(footerReader)
	return ok && query.comparesFiles()
}

// CompareFiles reads the footers of the data files named, which are of the
// listing's file set, and compares them by column name. No row is read.
// When the files agree, Columns are from then on the columns the set loads,
// each with the type its files state, and Extract reads each file under
// them. The error is of a file whose footer could not be read, or that has
// two columns of a name the pipeline loads, or one of a file column's name.
func (q *SourceQuery) CompareFiles(ctx context.Context, names []string) (FilesCompared, error) {
	query, ok := q.opened.(footerReader)
	if !ok {
		return FilesCompared{}, errors.New("this source query reads no Parquet files")
	}
	return query.compare(ctx, names)
}

// FileFooter reads the footer of one data file of the listing.
func (q *SourceQuery) FileFooter(ctx context.Context, name string) (FileFooter, error) {
	query, ok := q.opened.(footerReader)
	if !ok {
		return FileFooter{}, errors.New("this source query reads no Parquet files")
	}
	return query.footer(ctx, name)
}

func (l *listedFiles) comparesFiles() bool {
	if l.query.Format != fileread.Parquet {
		return false
	}
	for _, c := range l.query.Columns {
		if c.Type == "" {
			return true
		}
	}
	return len(l.query.Columns) == 0
}

func (l *listedFiles) footer(ctx context.Context, name string) (FileFooter, error) {
	file, err := l.ofTheListing(name)
	if err != nil {
		return FileFooter{}, err
	}
	place, err := l.placeOf(ctx, file)
	if err != nil {
		return FileFooter{}, err
	}
	read, err := fileread.ReadFooter(ctx, l.source.db, fileread.DataFile{Name: name, Path: place})
	if err != nil {
		return FileFooter{}, err
	}
	out := FileFooter{Name: name}
	_, fileColumns := l.query.ofTheReader(l.parts)
	if err := read.NoFileColumn(fileColumns); err != nil {
		out.FileColumn = err.Error()
	}
	for _, c := range read.Columns {
		out.Columns = append(out.Columns, FooterColumn{Name: c.Name, Type: c.Type})
	}
	return out, nil
}

func (l *listedFiles) compare(ctx context.Context, names []string) (FilesCompared, error) {
	var compared FilesCompared
	var footers []fileread.Footer
	_, fileColumns := l.query.ofTheReader(l.parts)
	var named []ListedFile
	for _, f := range l.found.FileSet {
		if slices.Contains(names, f.Name) {
			named = append(named, f)
		}
	}
	if l.source.local == nil {
		// Fetched together, so that one listing after them shows that none
		// changed meanwhile.
		if err := l.fetchThese(ctx, named); err != nil {
			return FilesCompared{}, err
		}
	}
	for _, f := range named {
		place, err := l.placeOf(ctx, f)
		if err != nil {
			return FilesCompared{}, err
		}
		footer, err := fileread.ReadFooter(ctx, l.source.db, fileread.DataFile{Name: f.Name, Path: place, Size: f.Size})
		if err != nil {
			return FilesCompared{}, err
		}
		if err := footer.NoFileColumn(fileColumns); err != nil {
			return FilesCompared{}, err
		}
		footers = append(footers, footer)
		compared.Files, compared.Bytes = compared.Files+1, compared.Bytes+f.Size
	}
	loaded, differ, err := fileread.Compare(l.listedColumns(), footers)
	if err != nil {
		return FilesCompared{}, err
	}
	if differ != nil {
		compared.Differ = &FilesDiffer{Column: differ.Column, One: differ.One, OneType: differ.OneType, Other: differ.Other, OtherType: differ.OtherType}
		return compared, nil
	}
	l.shape = loaded
	l.declared = nil
	for _, c := range loaded {
		l.declared = append(l.declared, source.Column{Name: c.Name, Type: c.FileType, Nullable: true})
	}
	l.declared = append(l.declared, l.query.fileColumns(l.parts)...)
	return compared, nil
}
