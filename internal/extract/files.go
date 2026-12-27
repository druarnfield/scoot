package extract

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/filepattern"
	"github.com/druarnfield/scoot/internal/fileread"
	"github.com/druarnfield/scoot/internal/filesource"
	"github.com/druarnfield/scoot/internal/numtext"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/sqltext"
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
	// Except are patterns without name parts: a file that fits one is left
	// out.
	Except []string
	// Format is the format the files are in.
	Format string
	// Columns are the columns the pipeline declares. The extract has them in
	// this order, and after them a column for each name part of the pattern.
	Columns []FileColumn
	// CSV is how a CSV file is written; its zero value is every default.
	CSV CSVKeys
}

// CSVKeys is how a CSV data file is written.
type CSVKeys = fileread.CSVKeys

// FileColumn is one column a pipeline declares for its data files: its name,
// its SQL Server type as the pipeline writes it, and whether it may be NULL.
type FileColumn struct {
	Name, Type string
	Nullable   bool

	// Header, Position and Optional are how the column is found in a file:
	// see fileread.Column.
	Header   []string
	Position int
	Optional bool
}

// Listing is what opening a source query over data files found.
type Listing struct {
	// Under is the part of the root that was listed, as a name under it
	// starts; empty for the root itself. Listed is how many names it holds.
	Under  string
	Listed int
	// Parts are the names of the pattern's name parts, in its order.
	Parts []string
	// Matched is how many names match. Hidden and LeftOut are those that fit
	// the pattern and do not match: hidden from its wildcards, and left out
	// by an exception.
	Matched, Hidden, LeftOut int
	// FileSet are the data files the extract reads, in the order of their
	// names.
	FileSet []ListedFile
	// Ambiguous is how many of the matching names fit the pattern in more
	// than one way, which are not in the file set, and Unclear the first.
	Ambiguous int
	Unclear   *UnclearFile
}

// ListedFile is one data file of a file set, as its listing gave it.
type ListedFile struct {
	Name string
	Size int64
	// NameParts are the texts the pattern's name parts take, in its order.
	NameParts []string
}

// UnclearFile is a data file whose name fits the pattern in more than one
// way, with two of them: each the texts the name parts take.
type UnclearFile struct {
	Name       string
	One, Other []string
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

// open lists the names the pattern can match and decides the file set: every
// name that matches. No data file is opened.
func (s *fileSource) open(ctx context.Context, q Query, o Options) (opened, error) {
	if q.Files == nil {
		return nil, errors.New("a file source has no source objects and takes no query: the pipeline gives files and format")
	}
	pattern, err := filepattern.Parse(q.Files.Pattern)
	if err != nil {
		return nil, fmt.Errorf("the file pattern: %w", err)
	}
	var except []*filepattern.Pattern
	for _, written := range q.Files.Except {
		one, err := filepattern.Parse(written)
		if err != nil {
			return nil, fmt.Errorf("a pattern of except: %w", err)
		}
		except = append(except, one)
	}
	under, deep := pattern.From()
	files, err := s.driver.List(ctx, under, deep)
	if err != nil {
		return nil, err
	}
	out := &listedFiles{source: s, query: *q.Files, progress: o.Progress, found: pick(files, pattern, except)}
	out.found.Under = under
	for _, c := range q.Files.Columns {
		out.declared = append(out.declared, source.Column{Name: c.Name, Type: c.Type, Nullable: c.Nullable})
	}
	for _, part := range pattern.Parts() {
		out.declared = append(out.declared, source.Column{Name: part, Type: definition.NamePartType, Nullable: true})
	}
	return out, nil
}

// pick matches the names listed against the pattern. An exception is asked
// first, so that it also leaves out a name the pattern can read in two ways.
func pick(files []filesource.File, pattern *filepattern.Pattern, except []*filepattern.Pattern) Listing {
	found := Listing{Listed: len(files), Parts: pattern.Parts()}
	for _, f := range files {
		m := pattern.Match(f.Name)
		excepted := m.Fit != filepattern.No && slices.ContainsFunc(except, func(e *filepattern.Pattern) bool {
			return e.Match(f.Name).Fit == filepattern.Fits
		})
		switch {
		case m.Fit == filepattern.No:
		case excepted:
			found.LeftOut++
		case m.Fit == filepattern.Hidden:
			found.Hidden++
		case m.Fit == filepattern.Ambiguous:
			found.Matched++
			if found.Ambiguous++; found.Unclear == nil {
				found.Unclear = &UnclearFile{Name: f.Name, One: m.Values, Other: m.Other}
			}
		default:
			found.Matched++
			found.FileSet = append(found.FileSet, ListedFile{Name: f.Name, Size: f.Size, NameParts: m.Values})
		}
	}
	return found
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

// columns are the columns the pipeline declares, each one's Type the SQL
// Server type as the pipeline writes it, and then the name parts'.
func (l *listedFiles) columns() []source.Column { return l.declared }

func (l *listedFiles) listed() Listing { return l.found }

func (l *listedFiles) close() (reusable bool) { return true }

// shownUnfit is how many data files a failure reports the values of.
const shownUnfit = 5

// extract reads the file set into the table, one data file after another in
// the order of their names. A value that does not fit fails the read only
// once every file is read, so that one run reports them all.
func (l *listedFiles) extract(ctx context.Context, duckTable string) (int64, error) {
	set := l.found.FileSet
	switch {
	case len(set) == 0:
		return 0, fmt.Errorf("no data file matches %s", l.query.Pattern)
	case len(set) == 1 && len(l.found.Parts) == 0:
		return l.read(ctx, set[0], duckTable)
	}
	// The reader makes a table for each data file, whose rows move on into
	// the extract table with the file's name parts.
	one := duckTable + "_file"
	drop := func(table string) {
		// Best effort: the table goes with the DuckDB if this fails.
		_, _ = l.source.db.ExecContext(context.WithoutCancel(ctx), "DROP TABLE IF EXISTS "+sqltext.DuckName(table))
	}
	var rows int64
	var unfit unfitFiles
	for i, f := range set {
		n, err := l.read(ctx, f, one)
		var misfit *fileread.MisfitError
		if errors.As(err, &misfit) {
			unfit.add(misfit)
			continue
		}
		if err == nil && unfit.files == 0 {
			err = l.move(ctx, one, duckTable, f, i == 0)
		}
		drop(one)
		if err != nil {
			drop(duckTable)
			return 0, err
		}
		rows += n
	}
	if unfit.files > 0 {
		drop(duckTable)
		return 0, unfit.of(len(set))
	}
	return rows, nil
}

// read reads one data file into a new table, which has the columns the
// pipeline declares.
func (l *listedFiles) read(ctx context.Context, f ListedFile, duckTable string) (int64, error) {
	read := fileread.Read{
		Format: l.query.Format, CSV: l.query.CSV,
		Files: []fileread.DataFile{{Name: f.Name, Path: l.source.path(f.Name), Size: f.Size}},
	}
	for _, c := range l.query.Columns {
		read.Columns = append(read.Columns, fileread.Column{
			Name: c.Name, Type: c.Type, Nullable: c.Nullable,
			Header: c.Header, Position: c.Position, Optional: c.Optional,
		})
	}
	if finished := l.progress.FileFinished; finished != nil {
		read.FileFinished = func(f fileread.Finished) {
			finished(FileRead{Name: f.File, Rows: f.Rows, Bytes: f.Bytes, Took: f.Took})
		}
	}
	return read.Into(ctx, l.source.db, duckTable)
}

// move puts a data file's rows into the extract table, which the first file
// makes, each with the file's name parts.
func (l *listedFiles) move(ctx context.Context, from, into string, f ListedFile, first bool) error {
	selected := "*"
	for i, part := range l.found.Parts {
		selected += fmt.Sprintf(", CAST(%s AS VARCHAR) AS %s", sqltext.String(f.NameParts[i]), sqltext.DuckName(part))
	}
	does := "INSERT INTO " + sqltext.DuckName(into)
	if first {
		does = "CREATE TABLE " + sqltext.DuckName(into) + " AS"
	}
	statement := fmt.Sprintf("%s SELECT %s FROM %s", does, selected, sqltext.DuckName(from))
	duck.Trace(ctx, statement)
	if _, err := l.source.db.ExecContext(ctx, statement); err != nil {
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		return fmt.Errorf("the rows of the data file %s could not be added to the extract: %w", f.Name, err)
	}
	return nil
}

// unfitFiles gathers the values that did not fit, data file by data file.
type unfitFiles struct {
	files   int
	values  int64
	reports []string
}

func (u *unfitFiles) add(m *fileread.MisfitError) {
	u.files++
	u.values += m.Values
	if len(u.reports) < shownUnfit {
		u.reports = append(u.reports, m.Error())
	}
}

// of is the failure of a file set of this many data files.
func (u *unfitFiles) of(read int) error {
	if read == 1 {
		return errors.New(u.reports[0])
	}
	do := "do"
	if u.values == 1 {
		do = "does"
	}
	report := fmt.Sprintf("%s in %d of the %s read %s not fit. %s",
		numtext.Count(u.values, "value"), u.files, numtext.Count(read, "data file"), do, strings.Join(u.reports, " "))
	if more := u.files - len(u.reports); more > 0 {
		report += fmt.Sprintf(" And so in %s.", numtext.Count(more, "more data file"))
	}
	return errors.New(report)
}
