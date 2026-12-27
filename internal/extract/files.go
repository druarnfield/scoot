package extract

import (
	"context"
	"errors"
	"fmt"
	"path"
	"time"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/fileread"
	"github.com/druarnfield/scoot/internal/filesource"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/source"
)

// A file source behind the interface (file sources spec #394, section 25).
// Connecting reaches the root. Opening a source query lists the data files
// and decides the file set, and reads no file: the columns are the ones the
// pipeline declares. The extract reads the file set, in name order.

// Files is the third form of a source query: the data files a pipeline
// picks, and how it reads them.
type Files struct {
	// Pattern is the file pattern as the pipeline declares it, a name under
	// the source's root.
	Pattern string
	// Format is the format the files are in.
	Format string
	// Columns are the columns the pipeline declares, which are every column
	// of the extract, in its order.
	Columns []FileColumn
}

// FileColumn is one column a pipeline declares for its data files: its name,
// its SQL Server type as the pipeline writes it, and whether it may be NULL.
type FileColumn struct {
	Name, Type string
	Nullable   bool
}

// Listing is what opening a source query over data files found.
type Listing struct {
	// Under is the part of the root that was listed, as a name under it
	// starts; empty for the root itself. Listed is how many names it holds.
	Under  string
	Listed int
	// FileSet are the data files the extract reads, in the order of their
	// names.
	FileSet []ListedFile
}

// ListedFile is one data file of a file set, as its listing gave it.
type ListedFile struct {
	Name string
	Size int64
}

// FileRead is one data file read to its end.
type FileRead struct {
	// Name is the file's name under the root.
	Name string
	// Rows are the rows it gave the extract, and Bytes its size.
	Rows, Bytes int64
	// Took is how long reading and converting it took.
	Took time.Duration
}

// listing is an opened source query over data files.
type listing interface {
	listed() Listing
}

// Files is what a source query over data files found when it was opened; nil
// for any other source query.
func (q *SourceQuery) Files() *Listing {
	query, ok := q.opened.(listing)
	if !ok {
		return nil
	}
	found := query.listed()
	return &found
}

// Reached says what Check found of a source that answered it, as doctor's
// source_connects gives it.
func Reached(src *project.Source) string {
	if project.IsFileSource(src.Type) {
		return "the root exists, is a folder and can be listed"
	}
	return "connected and answered a query"
}

// connectLocal reaches a local file source: its root is checked to exist,
// to be a folder and to be listable, and nothing else of it is read.
func connectLocal(ctx context.Context, db *duck.DB, src *project.Source, lookup project.Lookup) (connected, error) {
	cfg, problems := src.Local.ResolveAt(src.Path, lookup)
	if err := unresolved(problems); err != nil {
		return nil, err
	}
	local := filesource.Local(cfg.Root)
	if err := local.Check(ctx); err != nil {
		return nil, err
	}
	return &fileSource{db: db, driver: local, path: local.Path}, nil
}

// fileSource is a connected file source of any kind. path is where a data
// file's bytes are on this machine: where a local source's are.
type fileSource struct {
	db     *duck.DB
	driver filesource.Driver
	path   func(name string) string
}

// open lists the pattern's folder and decides the file set: the one file the
// pattern names, when it is there. No data file is opened.
func (s *fileSource) open(ctx context.Context, q Query, o Options) (opened, error) {
	if q.Files == nil {
		return nil, errors.New("a file source has no source objects and takes no query: the pipeline gives files and format")
	}
	under := path.Dir(q.Files.Pattern) + "/"
	if under == "./" {
		under = ""
	}
	files, err := s.driver.List(ctx, under, false)
	if err != nil {
		return nil, err
	}
	out := &listedFiles{source: s, query: *q.Files, progress: o.Progress, found: Listing{Under: under, Listed: len(files)}}
	for _, f := range files {
		// Case counts, on every kind and every machine.
		if f.Name == q.Files.Pattern {
			out.found.FileSet = append(out.found.FileSet, ListedFile{Name: f.Name, Size: f.Size})
		}
	}
	for _, c := range q.Files.Columns {
		out.declared = append(out.declared, source.Column{Name: c.Name, Type: c.Type, Nullable: c.Nullable})
	}
	return out, nil
}

// check has nothing left to ask: connecting listed the root.
func (s *fileSource) check(context.Context) (string, error) { return "", nil }

func (s *fileSource) close() {}

// listedFiles is an open source query over data files: the file set is
// decided and nothing is held on the source.
type listedFiles struct {
	source   *fileSource
	query    Files
	progress Progress
	found    Listing
	declared []source.Column
}

// columns are the columns the pipeline declares: each one's Type is the SQL
// Server type as the pipeline writes it.
func (l *listedFiles) columns() []source.Column { return l.declared }

func (l *listedFiles) listed() Listing { return l.found }

func (l *listedFiles) close() (reusable bool) { return true }

// extract reads the file set into the table.
func (l *listedFiles) extract(ctx context.Context, duckTable string) (int64, error) {
	if len(l.found.FileSet) == 0 {
		return 0, fmt.Errorf("no data file matches %s", l.query.Pattern)
	}
	read := fileread.Read{Format: l.query.Format}
	for _, c := range l.query.Columns {
		read.Columns = append(read.Columns, fileread.Column{Name: c.Name, Type: c.Type, Nullable: c.Nullable})
	}
	for _, f := range l.found.FileSet {
		read.Files = append(read.Files, fileread.DataFile{Name: f.Name, Path: l.source.path(f.Name), Size: f.Size})
	}
	if finished := l.progress.FileFinished; finished != nil {
		read.FileFinished = func(f fileread.Finished) {
			finished(FileRead{Name: f.File, Rows: f.Rows, Bytes: f.Bytes, Took: f.Took})
		}
	}
	return read.Into(ctx, l.source.db, duckTable)
}
