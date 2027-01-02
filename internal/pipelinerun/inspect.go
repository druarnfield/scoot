package pipelinerun

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/extract"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/state"
)

// RefusedLogins are the sources that refused the login during one run, each
// with what it said (extract.LoginRefusal). A run of several pipelines shares
// one, so a wrong password is one bad login and not one for each pipeline,
// which could lock the account (SSAS spec #123, section 7). A source that
// could not be reached is not remembered: it may have come back. The
// pipelines of a run are run one after another, so it is not for several
// goroutines.
type RefusedLogins struct {
	errors map[string]string
}

// of is what the source said when it refused the login, if it has.
func (l *RefusedLogins) of(source string) (string, bool) {
	if l == nil {
		return "", false
	}
	text, refused := l.errors[source]
	return text, refused
}

func (l *RefusedLogins) remember(source, text string) {
	if l == nil {
		return
	}
	if l.errors == nil {
		l.errors = map[string]string{}
	}
	l.errors[source] = text
}

// Subject is one pipeline and where to read what a decision about it is
// made from.
type Subject struct {
	// Environment reads the instance the target is on, and scoot's records
	// there.
	Environment mssql.Executor
	// LockWait is the environment's lock wait: how long a read waits for
	// another session, or a few seconds when that is longer.
	LockWait time.Duration
	// Project is the project's name.
	Project string
	// StateSchemaExists is false when the environment has no state schema:
	// it then holds no record, and no target is managed.
	StateSchemaExists bool
	Pipeline          *project.Pipeline
	Source            *project.Source
	// Connection is the connection to the source; nil when there is none,
	// and Unreachable is then why, if it was tried.
	Connection  *extract.Connection
	Unreachable string
	// Target is the target, its database filled in.
	Target definition.Table
	// CreateSchemas is the environment's create_schemas.
	CreateSchemas bool
	// FullRefresh says the run is a full refresh, and Reread that it is a
	// reread.
	FullRefresh, Reread bool
	// RereadFrom is the value a reread starts from; empty when none was given.
	RereadFrom string
	// Sweep says a sweep was asked for.
	Sweep bool
	// ColumnsOnly says no row will be read. The source query is then closed
	// once its columns are read, and there is no Extract.
	ColumnsOnly bool
	// Now is the clock a settling time is counted back from: that of the
	// machine the run is on, taken once for the whole run.
	Now time.Time
	// Progress is told how the extract goes, from when the source query is
	// opened.
	Progress extract.Progress
	// Succeeded is the pipeline's earlier success under the run's run key,
	// or nil. When it is set nothing of the source or the target is read:
	// the pipeline is skipped whatever they hold.
	Succeeded *plan.EarlierSuccess
}

// Facts are what plan.Decide is given for one pipeline, and what a run
// needs of the source to read it.
type Facts struct {
	Input plan.Input
	// Extract reads the source's rows into a new DuckDB table and returns
	// how many it read; nil when the source's metadata could not be read,
	// and under ColumnsOnly.
	Extract func(ctx context.Context, duckTable string) (int64, error)
	// StartAt has Extract read only from a value of one column on; nil when
	// Extract is.
	StartAt func(source.Start) error
	// AlsoRead has Extract read ranges of that column as well, once StartAt
	// was called; nil when Extract is.
	AlsoRead func([]source.Range) error
	// ReadFiles has Extract read only the data files named, of those the
	// listing matched; nil unless the pipeline reads data files, and when
	// Extract is.
	ReadFiles func(names []string) error
	// FilesRead are the data files Extract read, each with its hash and its
	// rows, once it has returned without an error; nil when ReadFiles is.
	FilesRead func() []extract.HashedFile
	// MarkFiles has Extract add a column of that name to the staged extract,
	// the place of each row's data file among FilesRead; nil when ReadFiles
	// is.
	MarkFiles func(column string) error
	// Address is where the data files are; nil when there was no listing.
	Address *extract.Address
	// LoginRefused is what a source said that refused the login of a new
	// connection, made to list its files once the first was lost; empty
	// otherwise. It is not to be asked again.
	LoginRefused string
	// query is the source query, once its columns are read.
	query *extract.SourceQuery
	// listed is the source query of a pipeline that reads data files, kept
	// open under ColumnsOnly until the loaded files whose listing moved are
	// hashed.
	listed *extract.SourceQuery
}

// read is what a pipeline reads, as a message names it.
func read(p *project.Pipeline) string {
	switch file := p.File; {
	case p.ReadsFiles():
		return "the data files " + file.Files
	case file.QueryFile != "":
		return "the query file " + path.Join(project.QueriesDir, file.QueryFile)
	case p.ReadsQuery():
		return "the query"
	case file.Table != "":
		return file.Table
	}
	panic(fmt.Sprintf("pipelinerun: the pipeline %s gives neither a table nor a query", p.Name))
}

// Inspect reads everything a decision about one pipeline is made from, and
// nothing else: the source's column metadata, whether the target's
// database, schema and table exist, the target's record in the state
// schema, and a managed target's live columns and row count. It writes
// nothing and reads no source row, but for those of an SSAS pipeline's
// values statement, which it runs to its end, and, for a plan, the first rows
// of the data files findEmpty looks into. Plan and Run both decide from
// what it returns. The error is of the environment: what could
// not be read from the instance or the state schema.
func Inspect(ctx context.Context, s Subject) (Facts, error) {
	file := s.Pipeline.File
	facts := Facts{Input: plan.Input{
		Pipeline: s.Pipeline.Name, Strategy: file.Strategy, ClusteredIndex: file.ClusteredIndex,
		Overrides: overrides(s.Pipeline), Rename: file.Rename, CreateSchemas: s.CreateSchemas,
		Protected: file.Protected, FullRefresh: s.FullRefresh, Reread: s.Reread, RereadFrom: s.RereadFrom,
		Sweep: s.Sweep, Newest: file.Strategy == project.StrategyMerge && file.DuplicateKeys == project.DuplicatesNewest,
		Source: plan.Source{
			Name: s.Source.Name, Type: s.Source.Type, Object: read(s.Pipeline), Query: s.Pipeline.ReadsQuery(), Chunked: file.Chunks != nil,
			Unreachable: s.Unreachable,
		},
	}}
	if facts.Input.Source.Query {
		facts.Input.Source.QuerySHA256 = s.Pipeline.QuerySHA256()
	}
	if file.Strategy == project.StrategyGroupReplace {
		facts.Input.GroupBy = file.GroupBy
	}
	if file.Strategy == project.StrategyMerge {
		facts.Input.Key, facts.Input.Watermark = file.Key, file.Watermark
		// Validate read it, so it is an overlap or there is none.
		facts.Input.Overlap, _ = source.ParseOverlap(file.Overlap)
	}
	if s.Succeeded != nil {
		facts.Input.Succeeded = s.Succeeded
		facts.Input.Target.Name = s.Target.String()
		return facts, nil
	}

	if s.Connection != nil {
		facts.readSource(ctx, s)
	}
	if listed := facts.listed; listed != nil {
		defer listed.Close()
	}

	metadata := state.WithMetadataWait(s.Environment, s.LockWait)
	there, err := mssql.ReadTarget(ctx, metadata, s.Target.Database, s.Target.Schema, s.Target.Name)
	if err != nil {
		return Facts{}, err
	}
	facts.Input.Target = plan.Target{
		Name: s.Target.String(), Table: s.Target, DatabaseExists: there.DatabaseExists, SchemaExists: there.SchemaExists, TableExists: there.TableExists,
		Collation: there.Collation, CodePage: there.CodePage,
	}
	if s.StateSchemaExists {
		records := state.WithLockWait(s.Environment, s.LockWait)
		recorded, err := state.ReadTarget(ctx, records, s.Project, s.Target.Key())
		if err != nil {
			return Facts{}, err
		}
		if recorded != nil {
			// The record is what makes the target managed, and what the
			// guard on a changed strategy, grouping columns or key reads.
			t := &facts.Input.Target
			t.Managed, t.Strategy, t.GroupBy, t.Key = true, recorded.Strategy, recorded.GroupBy, recorded.Key
		}
		// Read whatever the pipeline declares: damage stops one that has no
		// watermark too. A file can be accepted before anything is loaded, so
		// a pipeline that reads data files may have a list and no target.
		if recorded != nil || s.Pipeline.ReadsFiles() {
			t := &facts.Input.Target
			loaded, err := state.ReadAllLoadState(ctx, records, s.Project, s.Target.Key())
			if err != nil {
				return Facts{}, err
			}
			if t.LoadStateDamage = loaded.Damage; loaded.Watermark != nil {
				t.Watermark = &loaded.Watermark.Watermark
			}
			if err := facts.readLoadedFiles(ctx, records, s, loaded.Files); err != nil {
				return Facts{}, err
			}
		}
	}
	facts.compareFiles(ctx)
	if facts.listed != nil {
		if err := facts.findEmpty(ctx, s.Pipeline); err != nil {
			return Facts{}, err
		}
	}
	if facts.Input.Target.TableExists && facts.Input.Target.Managed {
		if err := facts.readTarget(ctx, metadata, s.Target); err != nil {
			return Facts{}, err
		}
	}
	if facts.query != nil && facts.query.NoRow() {
		facts.takeColumns()
	}
	return facts, nil
}

// overrides are a pipeline's column overrides, in name order: each with the
// type, the nullability or both that its entry gives. A pipeline that reads
// data files has none: its columns are its whole table, and the source query
// is given them. Unless the files are Parquet, whose types are their own:
// what an entry of a column of the data declares there is an override of its
// file's. A file column's entry never is one.
func overrides(p *project.Pipeline) []definition.Override {
	file := p.File
	names := slices.Collect(maps.Keys(file.Columns))
	if p.ReadsFiles() {
		if file.Format != project.FormatParquet {
			return nil
		}
		names = nil
		for _, c := range p.FileColumns() {
			names = append(names, c.Name)
		}
	}
	slices.Sort(names)
	var out []definition.Override
	for _, name := range names {
		entry := file.Columns[name]
		o := definition.Override{Column: name}
		if entry == nil || !entry.Has("type") && !entry.Has("nullable") {
			continue // a Parquet column listed under its file's type
		}
		if entry.Has("type") {
			o.Type = entry.Type
		}
		if entry.Has("nullable") {
			nullable := entry.Nullable
			o.Nullable = &nullable
		}
		out = append(out, o)
	}
	return out
}

// readTarget reads a managed target's live definition, its clustered index
// and its row count, all from metadata.
func (f *Facts) readTarget(ctx context.Context, metadata mssql.Executor, target definition.Table) error {
	object, err := source.ParseSQLServerObject(target.Quoted())
	if err != nil {
		return err
	}
	columns, err := mssql.Columns(ctx, metadata, object)
	if err != nil {
		return err
	}
	rows, err := mssql.TableRows(ctx, metadata, target.Database, target.Schema, target.Name)
	if err != nil {
		return err
	}
	index, err := mssql.ClusteredIndex(ctx, metadata, target.Database, target.Schema, target.Name)
	if err != nil {
		return err
	}
	f.Input.Target.Columns = definition.OfLiveTable(columns).Columns
	f.Input.Target.Rows = &rows
	f.Input.Target.ClusteredIndex = index
	return nil
}

// readSource opens the pipeline's source query for its columns; a failure is
// a fact. With no row to read, the query is closed at once.
func (f *Facts) readSource(ctx context.Context, s Subject) {
	// The source query is opened here, so what is told of its values
	// statement is told before Open returns, whatever it returns.
	progress := s.Progress
	progress.ValuesStatementRan = func() { f.Input.Source.ValuesStatementRan = true }
	query, err := s.Connection.Open(ctx, queryOf(s.Pipeline), extract.Options{
		TimeLimit: s.Pipeline.OwnTimeLimit(), Once: s.ColumnsOnly, ColumnsOnly: s.ColumnsOnly, Progress: progress,
	})
	var invalid *extract.InvalidChunkValuesError
	var unwrappable *extract.UnwrappableQueryError
	switch {
	case errors.As(err, &invalid):
		f.Input.Source.InvalidChunkValues = invalid.Error()
		return
	case errors.As(err, &unwrappable):
		f.Input.Source.Unwrappable = unwrappable.Error()
		return
	case err != nil:
		f.Input.Source.MetadataError = err.Error()
		f.LoginRefused, _ = extract.LoginRefusal(err)
		return
	}
	f.query, f.Input.Source.Columns = query, query.Columns()
	if listing := query.Files(); listing != nil {
		f.Input.Source.Files, f.Address = filesOf(s.Pipeline, listing), &listing.Address
		if settled := s.Pipeline.SettledFor(); settled > 0 {
			f.Input.Source.Files.SettledBy = s.Now.Add(-settled)
		}
	}
	switch {
	case s.ColumnsOnly && f.Input.Source.Files != nil:
		// Inspect closes it, once it has hashed what it must.
		f.listed = query
		return
	case s.ColumnsOnly:
		query.Close()
		return
	}
	f.Extract, f.StartAt, f.AlsoRead = query.Extract, query.StartAt, query.AlsoRead
	if f.Input.Source.Files != nil {
		f.ReadFiles, f.FilesRead, f.MarkFiles = query.ReadFiles, query.FilesRead, query.MarkFiles
	}
}

// readLoadedFiles reads the target's list of loaded files, where the pipeline
// reads data files and the target has one, and then the bytes of each
// matching file the list holds under a listing that has moved: only its hash
// says whether it changed (file sources spec #394, section 16, step 2). No
// row of a data file is read. A file that cannot be hashed is a fact.
// recorded is the record beside the list, nil when the target has none: where
// the source is not the one it names, every matching file is hashed.
func (f *Facts) readLoadedFiles(ctx context.Context, records mssql.Executor, s Subject, recorded *state.FilesSource) error {
	files := f.Input.Source.Files
	if files == nil || recorded == nil {
		return nil
	}
	files.Recorded, files.Now = (*plan.FilesSource)(recorded), plan.FilesSource(*FilesSource(*f.Address, s.Pipeline))
	list, err := state.ReadLoadedFiles(ctx, records, s.Project, s.Target.Key())
	if err != nil {
		return err
	}
	files.List = make(map[string]plan.LoadedFile, len(list))
	for _, file := range list {
		files.List[file.Name] = plan.LoadedFile{Size: file.Size, Modified: file.Modified, ETag: file.ETag, SHA256: file.SHA256, Rows: file.Rows, Accepted: file.Accepted}
	}
	for _, place := range f.Input.FilesToHash() {
		file := &files.Matching[place]
		hashed, err := f.query.HashFile(ctx, file.Name)
		if err != nil && files.Settling(*file) && ctx.Err() == nil {
			continue // it is being written, and waits as any file still settling does
		}
		if err != nil {
			files.Unhashed = err.Error()
			break
		}
		// The listing the bytes were read under is the one to record.
		file.Size, file.Modified, file.ETag, file.SHA256 = hashed.Size, hashed.Modified, hashed.ETag, hashed.SHA256
	}
	return f.groupFiles(ctx, s)
}

// compareFiles reads the footers of a Parquet file set and compares them,
// where the pipeline's columns are known only from its files (file sources
// spec #394, section 9): the file set is the one the listing and the list of
// loaded files decide. No row of a data file is read. What the footers say
// is a fact, and so is one that cannot be read.
func (f *Facts) compareFiles(ctx context.Context) {
	files := f.Input.Source.Files
	if files == nil || f.query == nil || !f.query.ComparesFiles() {
		return
	}
	files.Parquet = &plan.ParquetFiles{}
	if files.Ageless() || files.Unclear != nil || files.Misnamed > 0 || files.Unhashed != "" {
		return // the decision stops at each, before it asks for a column
	}
	names := f.Input.FileSet().Names()
	if len(names) == 0 {
		files.Parquet.NoFile = true
		return
	}
	compared, err := f.query.CompareFiles(ctx, names)
	if err != nil {
		files.Parquet.Unread = err.Error()
		return
	}
	files.Parquet.Compared, files.Parquet.Bytes = compared.Files, compared.Bytes
	if d := compared.Differ; d != nil {
		files.Parquet.Differ = &plan.FilesDiffer{Column: d.Column, One: d.One, OneType: d.OneType, Other: d.Other, OtherType: d.OtherType}
		return
	}
	f.Input.Source.Columns = f.query.Columns()
}

// filesOf is a pipeline's listing as a decision is made from it.
func filesOf(p *project.Pipeline, found *extract.Listing) *plan.Files {
	files := &plan.Files{
		Pattern: p.File.Files, Parts: found.Parts, From: len(p.FromColumns()), NoFilesOK: p.File.NoFiles == project.NoFilesOK, Under: found.Under, Format: p.File.Format,
		Listed: found.Listed, Matched: found.Matched, Hidden: found.Hidden, LeftOut: found.LeftOut, Ambiguous: found.Ambiguous,
		AgeUnknown: found.AgeUnknown, CaseOnly: found.CaseOnly, CaseOnlyNames: found.CaseOnlyNames, WithSlashes: found.WithSlashes,
	}
	for _, file := range found.FileSet {
		files.Matching = append(files.Matching, plan.File{
			Name: file.Name, NameParts: file.NameParts, Size: file.Size, Modified: file.Modified, ETag: file.ETag,
		})
	}
	files.Misnamed = found.Misnamed
	for _, m := range found.NameMisfits {
		files.NameMisfits = append(files.NameMisfits, plan.NameMisfit(m))
	}
	if u := found.Unclear; u != nil {
		files.Unclear = &plan.UnclearFile{Name: u.Name, One: u.One, Other: u.Other}
	}
	return files
}

// takeColumns gives an MDX extract with no row the columns it lacks, which no
// schema block said, from the target: an empty extract is then no change of the
// target's definition. They are all the target's columns the extract lacks,
// for nothing tells one that went with its axis from one the author has taken
// out of the statement: the next extract with a row does. With no managed
// target there is nothing to take them from.
func (f *Facts) takeColumns() {
	in := &f.Input
	in.Source.NoRow = true
	// A rename key the extract has no column for is the server's name of one
	// of them.
	server, rename, lacked := source.Names(in.Source.Columns), map[string]string{}, map[string]string{}
	for from, to := range in.Rename {
		if slices.Contains(server, from) {
			rename[from] = to
		} else {
			lacked[strings.ToLower(to)] = from
		}
	}
	names, err := definition.NameSSASColumns(server, rename)
	if err != nil {
		return // the decision says what is wrong with them
	}
	var taken []definition.Column
	for _, column := range in.Target.Columns {
		if slices.ContainsFunc(names, func(name string) bool { return strings.EqualFold(name, column.Name) }) {
			continue
		}
		name, renamed := lacked[strings.ToLower(column.Name)]
		if !renamed {
			name = definition.ServerSSASName(column.Name)
		}
		column.Name = name
		taken = append(taken, column)
	}
	if taken == nil {
		return
	}
	f.query.AddColumns(taken)
	in.Source.Columns, in.Source.FromTarget = slices.Clone(f.query.Columns()), len(taken)
	for i, column := range taken {
		// A measure, by its type there. One whose type an override declares may
		// pass for a column of the row axis: only the record of the target's
		// definition knows better.
		if !strings.Contains(column.Type, "char") {
			in.Source.Columns[i].Type = ""
		}
	}
}

// queryOf is the pipeline's source query, with everything of the pipeline a
// source may read it by.
func queryOf(p *project.Pipeline) extract.Query {
	if p.ReadsFiles() {
		files := &extract.Files{
			Pattern: p.File.Files, Except: p.File.Except, Format: p.File.Format,
			CSV: extract.CSVKeys(p.CSVKeys()), Block: p.FileBlock(), PasswordVar: p.WorkbookPasswordVar(),
		}
		sheet := p.SheetTable()
		files.Excel = extract.ExcelKeys{
			Sheet: sheet.Sheet, Sheets: sheet.Sheets, ExcelTable: sheet.ExcelTable, NamedRange: sheet.NamedRange, Range: sheet.Range,
			HeaderRows: sheet.HeaderRows, NoHeader: sheet.NoHeader,
			EveryRowHas: sheet.EveryRowHas, DropRows: sheet.DropRows, EndsAt: sheet.EndsAt, EndsAtBlankRow: sheet.EndsAtBlankRow,
		}
		for _, c := range p.FileColumns() {
			files.Columns = append(files.Columns, extract.FileColumn{
				Name: c.Name, Type: c.Type, Nullable: c.Nullable, Keys: c.Keys,
				Header: c.Header, Position: c.Position, Optional: c.Optional,
				FillDown: c.FillDown, HeadingIn: c.HeadingIn, Like: c.Like, RightOf: c.RightOf,
			})
		}
		for _, c := range p.NamePartColumns() {
			files.NameParts = append(files.NameParts, extract.NamePartColumn(c))
		}
		for _, c := range p.SheetPartColumns() {
			files.SheetParts = append(files.SheetParts, extract.NamePartColumn(c))
		}
		for _, c := range p.FromColumns() {
			files.From = append(files.From, extract.FromColumn(c))
		}
		return extract.Query{Files: files}
	}
	q := extract.Query{
		Object: p.File.Table, Statement: p.SQL, Language: p.Language,
		// On every run, the first included: a query that cannot be told where to
		// start is refused at once and not on the second run.
		Startable: p.ReadsQuery() && p.File.Watermark != "",
		Rename:    p.File.Rename, Overrides: overrides(p),
	}
	if chunks := p.File.Chunks; chunks != nil {
		q.Chunks = &extract.Chunks{Type: chunks.Type, Values: chunks.Values, Statement: p.ValuesStatement}
	}
	return q
}
