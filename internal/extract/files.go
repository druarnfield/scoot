package extract

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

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
	// Columns are the columns of the data the pipeline declares. The extract
	// has them in this order, then a column for each name part of the
	// pattern, in its order, and then From's.
	Columns []FileColumn
	// NameParts are what the pipeline declares of the pattern's name parts.
	// One that is not here is text (definition.NamePartType).
	NameParts []NamePartColumn
	// SheetParts are the columns of the name parts of a workbook pipeline's
	// sheet pattern, in its order, each with its type filled in. Their
	// values are the reader's: they differ by sheet and not by data file.
	SheetParts []NamePartColumn
	// From are the columns whose value is the file's name, the sheet's or the
	// row's number, in their order.
	From []FromColumn
	// Block are the keys given once in the format's block for every column
	// (ADR 0026).
	Block fileread.Block
	// CSV is how a CSV file is written; its zero value is every default.
	CSV CSVKeys
	// Excel is which sheet of a workbook is read and which of its rows
	// count; its zero value for any other format.
	Excel ExcelKeys
	// PasswordVar is the environment variable the password of an encrypted
	// workbook is read from; empty where the pipeline declares none. The
	// source reads it when the query is opened.
	PasswordVar string
}

// ExcelKeys are the excel block's keys of the sheet and its rows.
type ExcelKeys = fileread.ExcelKeys

// DroppedRows is how many rows of a data file one rule dropped.
type DroppedRows = fileread.Dropped

// CSVKeys is how a CSV data file is written.
type CSVKeys = fileread.CSVKeys

// FileColumn is one column a pipeline declares for its data files: its name,
// its SQL Server type as the pipeline writes it, whether it may be NULL, and
// its own keys of how its values are written.
type FileColumn struct {
	Name, Type string
	Nullable   bool
	Keys       fileread.Keys

	// Header, Position and Optional are how the column is found in a file:
	// see fileread.Column.
	Header   []string
	Position int
	Optional bool
	// The keys of a workbook's column that does not come from one cell of
	// its row (fileread.Column).
	FillDown      bool
	HeadingIn     string
	Like, RightOf string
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
	// FileSet are the matching files a name says one thing of, in the order
	// of their names: the data files the extract reads, unless ReadFiles
	// names fewer.
	FileSet []ListedFile
	// Address is where the files are.
	Address Address
	// AgeUnknown is why the times of the listing do not say how old a file
	// is, so that none can be held to a settling time; empty where they do.
	AgeUnknown string
	// Misnamed is how many of the matching names hold a name part whose text
	// does not fit its type, and NameMisfits what does not in the first
	// shownMisnamed of them. They are in the file set all the same.
	Misnamed    int
	NameMisfits []NameMisfit
	// Ambiguous is how many of the matching names fit the pattern in more
	// than one way, which are not in the file set, and Unclear the first.
	Ambiguous int
	Unclear   *UnclearFile
	// CaseOnly is how many listed names fit the pattern only when case is
	// ignored, and CaseOnlyNames the first of them. None matches. Where the
	// pattern reads folders below its start, or the source is s3, only the
	// names under the start as written are seen. None is said where the
	// start's folder could not be listed whole.
	CaseOnly      int
	CaseOnlyNames []string
	// WithSlashes is how many names on the source would fit the pattern with
	// each backslash in it read as /; 0 for a pattern that holds none.
	WithSlashes int
}

// Address is where a file source's data files are: its kind and its address
// down to the root. A local source has no host.
type Address struct {
	Kind, Host, Root string
}

// ListedFile is one data file of a file set, as its listing gave it.
type ListedFile struct {
	Name string
	Size int64
	// Modified is when it was last modified, and ETag an S3 object's; empty
	// on any other kind.
	Modified time.Time
	ETag     string
	// NameParts are the texts the pattern's name parts take, in its order.
	NameParts []string
	// values are what those texts stand for, each as DuckDB casts text to its
	// part's type; empty for one that does not fit.
	values []string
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
	// Dropped are the rows the pipeline's rules dropped, a count for each
	// rule; none for a format that has no rule.
	Dropped []DroppedRows
}

// HashedFile is one data file whose bytes scoot has read, and the listing
// those bytes were read under: the file was as Size and Modified say from
// before the first byte to after the last.
type HashedFile struct {
	Name     string
	Size     int64
	Modified time.Time
	ETag     string
	// SHA256 is that of its bytes: 64 hexadecimal characters in lower case.
	SHA256 string
	// Rows are the rows it gave the extract; zero for a file that was only
	// hashed.
	Rows int64
}

// listing is an opened source query over data files.
type listing interface {
	listed() Listing
	readFiles(names []string) error
	markFiles(column string)
	hash(ctx context.Context, name string) (HashedFile, error)
	filesRead() []HashedFile
	nameValues(name string) ([]string, bool)
	holdsRow(ctx context.Context, name string) (bool, error)
}

// ReadFiles has Extract read only the data files named, which are of the
// listing's file set: the file set as it was decided. It is an error for any
// other source query.
func (q *SourceQuery) ReadFiles(names []string) error {
	query, ok := q.opened.(listing)
	if !ok {
		return errors.New("this source query reads no data files")
	}
	return query.readFiles(names)
}

// MarkFiles has Extract give the extract table one more column, an INTEGER
// under the name given: the place of each row's data file among those the
// extract reads, from 0, in the order FilesRead gives them. An extract of one
// data file may leave the column out. It is an error for any other source
// query.
func (q *SourceQuery) MarkFiles(column string) error {
	query, ok := q.opened.(listing)
	if !ok {
		return errors.New("this source query reads no data files")
	}
	query.markFiles(column)
	return nil
}

// HashFile reads one data file of the listing to take the SHA-256 of its
// bytes, and no row of it: what tells a changed file from one whose listing
// alone moved. A file that changes meanwhile is an error.
func (q *SourceQuery) HashFile(ctx context.Context, name string) (HashedFile, error) {
	query, ok := q.opened.(listing)
	if !ok {
		return HashedFile{}, errors.New("this source query reads no data files")
	}
	return query.hash(ctx, name)
}

// HoldsRow says whether a data file of the listing gives any row, as Extract
// would read it, and keeps none. It reads no further than the file's first
// rows. A file of a source that is not on this machine is fetched for it,
// unless it was for its hash.
func (q *SourceQuery) HoldsRow(ctx context.Context, name string) (bool, error) {
	query, ok := q.opened.(listing)
	if !ok {
		return false, errors.New("this source query reads no data files")
	}
	return query.holdsRow(ctx, name)
}

// NameValues are what the pattern's name parts stand for in a data file's
// name, in the pattern's order: a text as it is, a whole number without
// leading zeros and a date as yyyy-MM-dd, so that two names of one value give
// the same. The file need not be there. It is false for a name that the
// pattern does not read in one way, or whose text does not fit its type, and
// for any other source query.
func (q *SourceQuery) NameValues(name string) ([]string, bool) {
	query, ok := q.opened.(listing)
	if !ok {
		return nil, false
	}
	return query.nameValues(name)
}

// FilesRead are the data files Extract read, in the order it read them, once
// it has returned without an error; nil for any other source query.
func (q *SourceQuery) FilesRead() []HashedFile {
	query, ok := q.opened.(listing)
	if !ok {
		return nil
	}
	return query.filesRead()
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
	switch {
	case src.Type == project.SourceLocal:
		return "the root exists, is a folder and can be listed"
	case src.Type == project.SourceS3:
		// A store has no login: each request is signed with the key.
		return "reached the store with the access key and listed the root"
	case project.IsFileSource(src.Type):
		return "connected, logged in and listed the root"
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
	return &fileSource{db: db, driver: local, local: local, address: Address{Kind: project.SourceLocal, Root: cfg.Root}}, nil
}

// fileSource is a connected file source of any kind. local is set for a
// source whose data files are on this machine, which are read where they
// are; the files of any other are fetched first, to copies.
type fileSource struct {
	db      *duck.DB
	driver  filesource.Driver
	local   *filesource.LocalRoot
	address Address
	// dial makes a new connection to the source, for the attempt after a
	// lost one; nil for a local source, which has none to lose. The error of
	// a login the source refused has ErrLoginRefused in its chain.
	dial func(ctx context.Context) (filesource.Driver, error)
	// dead says the last call on driver lost its connection and no new one
	// took its place: the source then carries no other source query.
	dead bool
	// note is what Check says of a connection that is not fully checked.
	note string
	// ageUnknown is why the times this source lists do not say how old a
	// file is; empty where they do.
	ageUnknown string
	// copies are the fetched copies of the source query that is open.
	copies fetchedCopies
	// lookup reads an environment variable: the password of an encrypted
	// workbook is one's value.
	lookup project.Lookup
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
	// The whole of the start's folder is listed where that costs nothing
	// more, so that a name that fits but for its case can be said: a kind
	// with folders reads the folder to list any start in it. Not below it,
	// where the folders a start leaves out would be read as well, and not on
	// s3, which lists by the start alone.
	wide := under
	if !deep && s.address.Kind != project.SourceS3 {
		wide = under[:strings.LastIndex(under, "/")+1]
	}
	var every []filesource.File
	var whole bool // says every is what the wide listing gave
	// The connection may have died since the source query before this one, or
	// since it was made: a plan's stands idle between two pipelines.
	err = s.attempts(ctx, "", o.Progress.Retried, func(driver filesource.Driver) error {
		var err error
		every, err = driver.List(ctx, wide, deep)
		whole = err == nil
		if !whole && wide != under && !errors.Is(err, filesource.ErrLost) {
			// It may have failed over an entry the pattern never asked for,
			// which is no reason to fail the run. One it did ask for fails
			// this listing too.
			every, err = driver.List(ctx, under, deep)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	files := every
	if whole && wide != under {
		files = nil
		for _, f := range every {
			if strings.HasPrefix(f.Name, under) {
				files = append(files, f)
			}
		}
	}
	parts, err := q.Files.nameParts(pattern)
	if err != nil {
		return nil, err
	}
	out := &listedFiles{source: s, query: *q.Files, pattern: pattern, parts: parts, progress: o.Progress, found: pick(files, pattern, parts, except)}
	if whole { // of a part of the names a count would be wrong
		out.found.CaseOnly, out.found.CaseOnlyNames = butForCase(every, *q.Files)
	}
	out.found.WithSlashes = s.withSlashes(ctx, *q.Files)
	if name := q.Files.PasswordVar; name != "" && s.lookup != nil {
		out.query.Excel.Password, _ = s.lookup(name)
	}
	out.found.Under, out.found.Address, out.found.AgeUnknown = under, s.address, s.ageUnknown
	out.set = out.found.FileSet
	for _, c := range q.Files.Columns {
		column := source.Column{Name: c.Name, Type: c.Type, Nullable: c.Nullable}
		if q.Files.Format == fileread.Parquet {
			// Its type is its file's, which no footer has said yet: what
			// the pipeline declares for it is a column override.
			column.Type, column.Nullable = "", true
		}
		out.declared = append(out.declared, column)
	}
	out.declared = append(out.declared, q.Files.fileColumns(parts)...)
	return out, nil
}

// withSlashes is how many names on the source would fit the file pattern
// with each backslash in it read as /, the exceptions read so too; 0 for a
// pattern that holds none. It lists the source once more, which only such a
// pattern costs, and a listing that fails says nothing: the pattern as it is
// written is what the pipeline reads.
func (s *fileSource) withSlashes(ctx context.Context, q Files) int {
	if !strings.Contains(q.Pattern, `\`) {
		return 0
	}
	slashed := func(written string) *filepattern.Pattern {
		p, err := filepattern.Parse(strings.ReplaceAll(written, `\`, "/"))
		if err != nil {
			return nil
		}
		return p
	}
	pattern := slashed(q.Pattern)
	var except []*filepattern.Pattern
	for _, written := range q.Except {
		except = append(except, slashed(written))
	}
	if pattern == nil || slices.Contains(except, nil) {
		return 0
	}
	under, deep := pattern.From()
	files, err := s.driver.List(ctx, under, deep)
	if err != nil {
		s.dead = s.dead || errors.Is(err, filesource.ErrLost)
		return 0
	}
	fits := func(p *filepattern.Pattern, name string) bool {
		fit := p.Match(name).Fit
		return fit == filepattern.Fits || fit == filepattern.Ambiguous
	}
	n := 0
	for _, f := range files {
		if fits(pattern, f.Name) && !slices.ContainsFunc(except, func(e *filepattern.Pattern) bool { return fits(e, f.Name) }) {
			n++
		}
	}
	return n
}

// shownCaseOnly is how many names that fit but for their case a listing
// keeps.
const shownCaseOnly = 10

// butForCase are the listed names that fit the pattern only when case is
// ignored: how many, and the first of them. Such a name matches nothing, and
// is no data file of the pipeline. One an exception leaves out, in any case,
// is not among them, and neither is a hidden one.
func butForCase(files []filesource.File, q Files) (int, []string) {
	lower := func(written string) *filepattern.Pattern {
		// A pattern that parsed as written parses in lower case.
		p, _ := filepattern.Parse(strings.ToLower(written))
		return p
	}
	exact, _ := filepattern.Parse(q.Pattern)
	loose := lower(q.Pattern)
	var except []*filepattern.Pattern
	for _, written := range q.Except {
		except = append(except, lower(written))
	}
	if exact == nil || loose == nil || slices.Contains(except, nil) {
		return 0, nil
	}
	var names []string
	n := 0
	for _, f := range files {
		name := strings.ToLower(f.Name)
		fits := func(p *filepattern.Pattern) bool {
			fit := p.Match(name).Fit
			return fit == filepattern.Fits || fit == filepattern.Ambiguous
		}
		if exact.Match(f.Name).Fit != filepattern.No || !fits(loose) || slices.ContainsFunc(except, fits) {
			continue
		}
		if n++; n <= shownCaseOnly {
			names = append(names, f.Name)
		}
	}
	return n, names
}

// pick matches the names listed against the pattern, and reads the text of
// each name part as its type. An exception is asked first, so that it also
// leaves out a name the pattern can read in two ways.
func pick(files []filesource.File, pattern *filepattern.Pattern, parts []namePart, except []*filepattern.Pattern) Listing {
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
			values, misfits := readNameParts(f.Name, parts, m.Values)
			if misfits != nil {
				if found.Misnamed++; found.Misnamed <= shownMisnamed {
					found.NameMisfits = append(found.NameMisfits, misfits...)
				}
			}
			found.FileSet = append(found.FileSet, ListedFile{Name: f.Name, Size: f.Size, Modified: f.Modified, ETag: f.ETag, NameParts: m.Values, values: values})
		}
	}
	return found
}

// check has nothing left to ask: connecting listed the root.
func (s *fileSource) check(context.Context) (string, error) { return s.note, nil }

// close gives the source up, and deletes what was fetched from it.
func (s *fileSource) close() {
	s.copies.remove()
	_ = s.driver.Close()
}

// listedFiles is an open source query over data files: the file set is
// decided and nothing is held on the source.
type listedFiles struct {
	source   *fileSource
	query    Files
	pattern  *filepattern.Pattern
	parts    []namePart
	progress Progress
	found    Listing
	declared []source.Column
	// shape are the columns a Parquet file set loads, once its footers were
	// compared; nil until then, and for any other format.
	shape []fileread.Column
	// set are the data files the extract reads, and was read those it has
	// read, each with its hash and its rows.
	set     []ListedFile
	wasRead []HashedFile
	// mark is the column that holds the place of each row's file in set;
	// empty when the extract has none.
	mark string
}

// columns are the columns of the data the pipeline declares, each one's Type
// the SQL Server type as the pipeline writes it, and then the file columns.
// Of a Parquet file set the Type of a column of the data is the type its
// files state, and empty until their footers are compared and for a column
// they were not compared on.
func (l *listedFiles) columns() []source.Column { return l.declared }

func (l *listedFiles) listed() Listing { return l.found }

func (l *listedFiles) filesRead() []HashedFile { return l.wasRead }

func (l *listedFiles) markFiles(column string) { l.mark = column }

func (l *listedFiles) nameValues(name string) ([]string, bool) {
	m := l.pattern.Match(name)
	if m.Fit != filepattern.Fits {
		return nil, false
	}
	values, misfits := readNameParts(name, l.parts, m.Values)
	return values, misfits == nil
}

// readFiles narrows what the extract reads to the files named.
func (l *listedFiles) readFiles(names []string) error {
	var set []ListedFile
	for _, f := range l.found.FileSet {
		if slices.Contains(names, f.Name) {
			set = append(set, f)
		}
	}
	if len(set) != len(names) {
		return fmt.Errorf("%d data files were to be read and the listing has %d of them", len(names), len(set))
	}
	l.set = set
	return nil
}

// close deletes what was fetched for the query. The connection can carry
// another, unless it died under this one.
func (l *listedFiles) close() (reusable bool) {
	l.source.copies.remove()
	return !l.source.dead
}

// extract reads the file set into the table, one data file after another in
// the order of their names. A value that does not fit fails the read only
// once every file is read, so that one run reports them all.
func (l *listedFiles) extract(ctx context.Context, duckTable string) (int64, error) {
	set := l.set
	l.wasRead = nil
	switch {
	case len(set) == 0:
		return 0, fmt.Errorf("no data file matches %s", l.query.Pattern)
	case l.found.Misnamed > 0:
		// The decision blocks on it before anything is read.
		return 0, fmt.Errorf("the name of the data file %s does not fit the types of its name parts", l.found.NameMisfits[0].File)
	}
	// The fetched copies are deleted as soon as the extract table is filled,
	// and when the extract fails or is cancelled (ADR 0020).
	defer l.source.copies.remove()
	if err := l.fetch(ctx, set); err != nil {
		return 0, err
	}
	if len(set) == 1 && !l.query.ofTheName(l.parts) {
		return l.read(ctx, set[0], duckTable)
	}
	// The reader makes a table for each data file, whose rows move on into
	// the extract table with what the file's name gives them.
	one := duckTable + "_file"
	drop := func(table string) {
		// Best effort: the table goes with the DuckDB if this fails.
		_, _ = l.source.db.ExecContext(context.WithoutCancel(ctx), "DROP TABLE IF EXISTS "+sqltext.DuckName(table))
	}
	var rows int64
	// What does not fit is gathered over the whole file set, and only then
	// fails the extract.
	var unfit *fileread.MisfitError
	for i, f := range set {
		n, err := l.read(ctx, f, one)
		var misfit *fileread.MisfitError
		if errors.As(err, &misfit) {
			if unfit == nil {
				unfit = &fileread.MisfitError{}
			}
			unfit.Add(misfit)
			continue
		}
		if err == nil && unfit == nil {
			err = l.move(ctx, one, duckTable, f, i)
		}
		drop(one)
		if err != nil {
			drop(duckTable)
			return 0, err
		}
		rows += n
	}
	if unfit != nil {
		drop(duckTable)
		// Every file was read, those whose values all fitted too, and the
		// columns are reported in the pipeline's order.
		unfit.Files = len(set)
		place := func(name string) int {
			return slices.IndexFunc(l.query.Columns, func(c FileColumn) bool { return c.Name == name })
		}
		slices.SortStableFunc(unfit.Columns, func(a, b fileread.ColumnMisfits) int { return place(a.Name) - place(b.Name) })
		return 0, unfit
	}
	return rows, nil
}

// read reads one data file into a new table, which has the columns the
// pipeline declares. Its bytes are hashed first, in one more read, and it
// must be as it was then when the reader is done (ADR 0020).
func (l *listedFiles) read(ctx context.Context, f ListedFile, duckTable string) (int64, error) {
	hashed, err := l.hashed(ctx, f.Name)
	if err != nil {
		return 0, err
	}
	rows, err := l.readRows(ctx, f, duckTable)
	if ctx.Err() != nil {
		// A cancel that arrives as the read ends leaves no error of the
		// reader's: the extract is cancelled all the same, and is never one
		// of no rows.
		if err == nil {
			err = context.Cause(ctx)
		}
		return 0, err
	}
	// Asked first: what a file that was being written gave the reader is
	// no finding about the file.
	if moved := l.unmoved(hashed); moved != nil {
		if err == nil {
			// Best effort: the table goes with the DuckDB if this fails.
			_, _ = l.source.db.ExecContext(context.WithoutCancel(ctx), "DROP TABLE IF EXISTS "+sqltext.DuckName(duckTable))
		}
		return 0, moved
	}
	if err != nil {
		return 0, err
	}
	hashed.Rows = rows
	l.wasRead = append(l.wasRead, hashed)
	return rows, nil
}

// hash hashes one data file and reads no row of it.
func (l *listedFiles) hash(ctx context.Context, name string) (HashedFile, error) {
	hashed, err := l.hashed(ctx, name)
	if err != nil {
		return HashedFile{}, err
	}
	return hashed, l.unmoved(hashed)
}

// hashed is a data file's listing and the SHA-256 of its bytes. A local file
// is read once more for it, where it is. A file of any other kind was hashed
// as it arrived, or is fetched now.
func (l *listedFiles) hashed(ctx context.Context, name string) (HashedFile, error) {
	if l.source.local == nil {
		file, err := l.ofTheListing(name)
		if err != nil {
			return HashedFile{}, err
		}
		copied, err := l.copyOf(ctx, file)
		return copied.hashed, err
	}
	before, err := l.source.local.Stat(name)
	if err != nil {
		return HashedFile{}, fmt.Errorf("the data file %w", err)
	}
	sum := sha256.New()
	if err := l.source.driver.Fetch(ctx, name, sum); err != nil {
		if ctx.Err() != nil {
			return HashedFile{}, context.Cause(ctx)
		}
		return HashedFile{}, fmt.Errorf("the data file %w", err)
	}
	return HashedFile{Name: name, Size: before.Size, Modified: before.Modified, ETag: before.ETag, SHA256: hex.EncodeToString(sum.Sum(nil))}, nil
}

// unmoved is nil when a data file's listing is still what it was when it was
// hashed, and otherwise the failure of a file that changed while it was read.
// Only a local file is asked again: a fetched copy cannot change under the
// reader.
func (l *listedFiles) unmoved(hashed HashedFile) error {
	if l.source.local == nil {
		return nil
	}
	after, err := l.source.local.Stat(hashed.Name)
	if err != nil {
		return fmt.Errorf("the data file %s changed while it was read: %w", hashed.Name, err)
	}
	if after.Size == hashed.Size && after.Modified.Equal(hashed.Modified) && after.ETag == hashed.ETag {
		return nil
	}
	const stamp = "2006-01-02 15:04:05.000000 UTC"
	return fmt.Errorf("the data file %s changed while it was read: it was %s, modified at %s, before and %s, modified at %s, after; nothing of it is loaded: run again once it is whole",
		hashed.Name, numtext.Count(hashed.Size, "byte"), hashed.Modified.UTC().Format(stamp), numtext.Count(after.Size, "byte"), after.Modified.UTC().Format(stamp))
}

// placeOf is where a data file's bytes are on this machine: where a local
// file is, or the fetched copy of any other, which is fetched now if it has
// not been.
func (l *listedFiles) placeOf(ctx context.Context, f ListedFile) (string, error) {
	if l.source.local != nil {
		return l.source.local.Path(f.Name), nil
	}
	copied, err := l.copyOf(ctx, f)
	return copied.path, err
}

// readRows has the format's reader read one data file into a new table.
func (l *listedFiles) readRows(ctx context.Context, f ListedFile, duckTable string) (int64, error) {
	read, err := l.readerOf(ctx, f)
	if err != nil {
		return 0, err
	}
	return read.Into(ctx, l.source.db, duckTable)
}

// readerOf is the read of one data file, where its bytes are on this
// machine.
func (l *listedFiles) readerOf(ctx context.Context, f ListedFile) (fileread.Read, error) {
	place, err := l.placeOf(ctx, f)
	if err != nil {
		return fileread.Read{}, err
	}
	read := fileread.Read{
		Format: l.query.Format, CSV: l.query.CSV, Excel: l.query.Excel, Block: l.query.Block,
		Files: []fileread.DataFile{{Name: f.Name, Path: place, Size: f.Size}},
	}
	if read.Columns = l.shape; read.Columns == nil {
		read.Columns = l.listedColumns()
	}
	read.RowColumns, read.FileColumns = l.query.ofTheReader(l.parts)
	if finished := l.progress.FileFinished; finished != nil {
		read.FileFinished = func(f fileread.Finished) {
			finished(FileRead{Name: f.File, Rows: f.Rows, Bytes: f.Bytes, Took: f.Took, Dropped: f.Dropped})
		}
	}
	return read, nil
}

func (l *listedFiles) holdsRow(ctx context.Context, name string) (bool, error) {
	file, err := l.ofTheListing(name)
	if err != nil {
		return false, err
	}
	read, err := l.readerOf(ctx, file)
	if err != nil {
		return false, err
	}
	return read.HoldsRow(ctx, l.source.db)
}

// listedColumns are the columns of the data the pipeline lists, as the
// reader takes them.
func (l *listedFiles) listedColumns() []fileread.Column {
	var out []fileread.Column
	for _, c := range l.query.Columns {
		out = append(out, fileread.Column{
			Name: c.Name, Type: c.Type, Nullable: c.Nullable, Keys: c.Keys,
			Header: c.Header, Position: c.Position, Optional: c.Optional,
			FillDown: c.FillDown, HeadingIn: c.HeadingIn, Like: c.Like, RightOf: c.RightOf,
		})
	}
	return out
}

// dataColumns are the names of the columns of the data the extract has: the
// listed ones, or those of a Parquet file set whose footers were compared.
func (l *listedFiles) dataColumns() []string {
	columns := l.shape
	if columns == nil {
		columns = l.listedColumns()
	}
	names := make([]string, len(columns))
	for i, c := range columns {
		names[i] = c.Name
	}
	return names
}

// move puts a data file's rows into the extract table, which the first file
// makes, each with the file's columns in their place. place is the file's
// place among those the extract reads, which the marked column holds.
func (l *listedFiles) move(ctx context.Context, from, into string, f ListedFile, place int) error {
	selected := l.query.selected(l.dataColumns(), l.parts, f)
	if l.mark != "" {
		selected += fmt.Sprintf(", CAST(%d AS INTEGER) AS %s", place, sqltext.DuckName(l.mark))
	}
	does := "INSERT INTO " + sqltext.DuckName(into)
	if place == 0 {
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
