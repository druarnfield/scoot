package project

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/druarnfield/scoot/internal/conversion"
	"github.com/druarnfield/scoot/internal/engine"
)

// The layout of a project directory.
const (
	ProjectFileName = engine.ProjectFileName
	SourcesDir      = "sources"
	PipelinesDir    = "pipelines"
	QueriesDir      = "queries"

	extension      = ".yaml"
	wrongExtension = ".yml"
)

// Project is a project directory as read: the project file, every source and
// every pipeline.
type Project struct {
	// Dir is the project directory.
	Dir  string
	File ProjectFile
	// Sources and Pipelines are in name order.
	Sources   []*Source
	Pipelines []*Pipeline
}

// Source is one file under sources/. Its name is the file's base name.
type Source struct {
	Name string
	// Path is relative to the project directory, with forward slashes.
	Path string
	// Type is one of SourceKinds, and says which of those below is set. It
	// is empty, and all are nil, when the file's type could not be read.
	Type      string
	Oracle    *OracleSource
	SQLServer *SQLServerSource
	SSAS      *SSASSource
	Local     *LocalSource
	SFTP      *SFTPSource
	FTP       *FTPSource
	S3        *S3Source
}

// Pipeline is one file under pipelines/. Its name is the file's base name,
// whatever directory it is in.
type Pipeline struct {
	Name string
	// Path is relative to the project directory, with forward slashes.
	Path string
	File PipelineFile
	// text is the pipeline file's content without its byte order mark, for
	// the fingerprint of the declaration.
	text string
	// SQL is the query of a query or query_file pipeline, as written: the
	// inline query, or the content of the query file. Empty for a table
	// pipeline. On an SSAS source it is the statement, in DAX or MDX.
	SQL string
	// Language is the language of an SSAS pipeline's statement, given by the
	// file or by the query file's extension; empty on any other source.
	Language string
	// ValuesStatement is the statement that returns an SSAS pipeline's chunk
	// values, as written; empty when they are listed or there are no chunks.
	ValuesStatement string
	// Secrets are the values of the secret keys the file declares, each a
	// reference to a variable.
	Secrets []Value[string]
}

// ReadsQuery reports whether the pipeline gives a query, inline or in a file.
// One that gives no table does not read a query for that alone.
func (p *Pipeline) ReadsQuery() bool { return p.SQL != "" }

// ReadsFiles reports whether the pipeline reads data files: it gives a file
// pattern and neither a table nor a query.
func (p *Pipeline) ReadsFiles() bool { return p.File.Files != "" }

// FileColumn is one column of the data a pipeline that reads data files
// loads, as its `columns` declares it.
type FileColumn struct {
	Name string
	// Type is the declared type as the file writes it.
	Type string
	// Nullable is true unless the entry says nullable: false.
	Nullable bool
	// Keys are the entry's own keys of how its values are written.
	Keys conversion.Keys

	// Header, Position and Optional are how the column is found in a data
	// file: what its header reads in place of Name, its place from 1 or 0
	// for none given, and whether a file may lack it.
	Header   []string
	Position int
	Optional bool

	// The keys of a workbook's column that does not come from one cell of
	// its row: fill_down, heading_in with like, and right_of.
	FillDown      bool
	HeadingIn     string
	Like, RightOf string
}

// FileColumns are the columns of the data a pipeline that reads data files
// loads, in the order the file lists them. They and the file columns, which
// stand after them (NamePartColumns, FromColumns), are its whole table.
func (p *Pipeline) FileColumns() []FileColumn {
	var out []FileColumn
	for _, name := range p.File.entries["columns"] {
		entry := p.File.Columns[name]
		if entry == nil || entry.seen["from"] || p.isNamePart(name) {
			continue // it could not be read, which is reported, or is a file column
		}
		out = append(out, FileColumn{
			Name: name, Type: entry.Type, Nullable: entry.nullable(), Keys: entry.conversionKeys(),
			Header: entry.Header, Position: entry.Column.Number, Optional: entry.Optional,
			FillDown: entry.FillDown, HeadingIn: entry.HeadingIn, Like: entry.Like, RightOf: entry.RightOf,
		})
	}
	return out
}

// FileBlock are the conversion's keys the pipeline gives once for every
// column, in its format's block.
func (p *Pipeline) FileBlock() conversion.Block {
	if block := p.File.Excel; block != nil && p.File.Format == FormatExcel {
		return conversion.Block{
			DecimalMark: block.DecimalMark, ThousandsMark: block.ThousandsMark,
			Negative: given(&block.Fields, "negative", block.Negative), Symbols: given(&block.Fields, "symbols", block.Symbols),
			Formats: given(&block.Fields, "formats", block.Formats), NullWords: given(&block.Fields, "null_words", block.NullWords),
			ShortDate: block.ShortDate,
		}
	}
	block := p.File.CSV
	if block == nil || p.File.Format == FormatExcel {
		return conversion.Block{}
	}
	return conversion.Block{
		DecimalMark: block.DecimalMark, ThousandsMark: block.ThousandsMark,
		Negative: given(&block.Fields, "negative", block.Negative), Symbols: given(&block.Fields, "symbols", block.Symbols),
		Formats: given(&block.Fields, "formats", block.Formats), NullWords: given(&block.Fields, "null_words", block.NullWords),
	}
}

// SheetTable is what a pipeline's excel block says of the sheet table it
// reads: which sheet, and which of its rows count.
type SheetTable struct {
	// Sheet is a sheet's name or a pattern; empty where the block gives none.
	Sheet string
	// Sheets is the pattern of every sheet read, given in place of Sheet.
	Sheets string
	// ExcelTable, NamedRange and Range narrow where scoot looks.
	ExcelTable, NamedRange, Range string
	// HeaderRows is how many rows deep the header is, where the block says
	// more than the one row a header has unsaid. NoHeader says the block
	// gives header_rows: 0: the sheet table has no header.
	HeaderRows int
	NoHeader   bool
	// EveryRowHas are the columns every row of data holds, DropRows the
	// texts that drop a row, and EndsAt the text the table ends at.
	EveryRowHas, DropRows []string
	EndsAt                string
	EndsAtBlankRow        bool
}

// SheetTable is the sheet table a pipeline of format excel reads; the zero
// value for any other pipeline.
func (p *Pipeline) SheetTable() SheetTable {
	block := p.File.Excel
	if block == nil || p.File.Format != FormatExcel {
		return SheetTable{}
	}
	table := SheetTable{
		Sheet: block.Sheet, Sheets: block.Sheets, ExcelTable: block.ExcelTable, NamedRange: block.NamedRange, Range: block.Range,
		EveryRowHas: block.EveryRowHas, DropRows: block.DropRows, EndsAt: block.EndsAt, EndsAtBlankRow: block.EndsAtBlankRow,
	}
	if block.Has("header_rows") {
		table.NoHeader = block.HeaderRows == 0
		if block.HeaderRows > 1 {
			table.HeaderRows = block.HeaderRows
		}
	}
	return table
}

// conversionKeys are the entry's own keys of the conversion.
func (c *ColumnOverride) conversionKeys() conversion.Keys {
	return conversion.Keys{
		DecimalMark: c.DecimalMark, ThousandsMark: c.ThousandsMark,
		Negative: given(&c.Fields, "negative", c.Negative), Symbols: given(&c.Fields, "symbols", c.Symbols),
		Percent: c.Percent, Duration: c.Duration, Formats: given(&c.Fields, "formats", c.Formats),
		Yes: given(&c.Fields, "yes", c.Yes), No: given(&c.Fields, "no", c.No),
		NoSerials: c.Has("serials") && !c.Serials,
		ShortDate: c.ShortDate,
	}
}

// given is a list as the conversion takes one: nil when the file did not
// give its key, and never nil when it did, an empty list included.
func given(fields *Fields, key string, list []string) []string {
	if !fields.seen[key] {
		return nil
	}
	return append([]string{}, list...)
}

// Loaded is what reading a project directory gives: the project as far as it
// could be read, and every problem found in it.
type Loaded struct {
	Project *Project
	// Files are the files read, relative to the project directory.
	Files []string
	// EnvVars are the environment variables the project refers to, sorted.
	EnvVars []string
	// Problems are in file order, then by line. Empty when the project is
	// valid.
	Problems []engine.Problem
}

// Load reads and validates the project in dir without connecting to
// anything. A project with problems is not an error: they are in the result.
// The error is the engine error no_project when dir holds no project file.
func Load(dir string) (*Loaded, error) {
	if dir == "" {
		dir = "."
	}
	return LoadWith(dir, nil)
}

// LoadWith reads a project as Load does, with files held in memory: each is
// named by its path in the project, as pipelines/orders.yaml, and stands for
// the file of that path, there or not. Nothing is written. With no dir the
// project is the held files alone, and nothing is read from disk. It is how
// scoot suggest reads its draft back as a pipeline file (file sources spec
// #394, section 22).
func LoadWith(dir string, held map[string]string) (*Loaded, error) {
	if _, inMemory := held[ProjectFileName]; inMemory {
	} else if _, err := os.Stat(filepath.Join(dir, ProjectFileName)); err != nil {
		msg := fmt.Sprintf("no %s in %s", ProjectFileName, dir)
		yml := strings.TrimSuffix(ProjectFileName, extension) + wrongExtension
		if _, ymlErr := os.Stat(filepath.Join(dir, yml)); ymlErr == nil {
			msg = fmt.Sprintf("no %s in %s: rename %s to %s", ProjectFileName, dir, yml, ProjectFileName)
		} else if !errors.Is(err, fs.ErrNotExist) {
			msg = fmt.Sprintf("cannot read %s in %s: %v", ProjectFileName, dir, errText(err))
		}
		return nil, engine.Errorf(engine.CodeNoProject, "%s", msg)
	}

	l := &loader{dir: dir, held: held, project: &Project{Dir: dir}}
	l.projectFile()
	l.sources()
	l.pipelines()
	l.validate()

	sort.Slice(l.project.Sources, func(i, j int) bool { return l.project.Sources[i].Name < l.project.Sources[j].Name })
	sort.SliceStable(l.project.Pipelines, func(i, j int) bool { return l.project.Pipelines[i].Name < l.project.Pipelines[j].Name })
	slices.Sort(l.envVars)

	order := map[string]int{}
	for i, p := range l.seen {
		order[p] = i
	}
	sort.SliceStable(l.problems, func(i, j int) bool {
		a, b := l.problems[i], l.problems[j]
		if a.Path != b.Path {
			return order[a.Path] < order[b.Path]
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return a.Column < b.Column
	})
	if l.problems == nil {
		l.problems = []engine.Problem{}
	}
	return &Loaded{Project: l.project, Files: l.files, EnvVars: slices.Compact(l.envVars), Problems: l.problems}, nil
}

type loader struct {
	dir string
	// held are the files held in memory, by their path in the project.
	held    map[string]string
	project *Project
	// files are the files read; seen adds those only complained about, and
	// gives the problems their order.
	files, seen []string
	envVars     []string
	problems    []engine.Problem
}

// add reports a problem at a place in a file.
func (l *loader) add(file string, pos Pos, format string, args ...any) {
	if !slices.Contains(l.seen, file) {
		l.seen = append(l.seen, file)
	}
	l.problems = append(l.problems, engine.Problem{
		Path: file, Line: pos.Line, Column: pos.Column, Message: fmt.Sprintf(format, args...),
	})
}

// read reads one file into a schema struct through decode, which is handed
// the decoder and the file's content.
func (l *loader) read(file string, decode func(d *decoder, data []byte)) {
	l.files = append(l.files, file)
	l.seen = append(l.seen, file)
	d := &decoder{path: file}
	data, err := []byte(l.held[file]), error(nil)
	if _, inMemory := l.held[file]; !inMemory {
		data, err = os.ReadFile(filepath.Join(l.dir, filepath.FromSlash(file)))
	}
	if err != nil {
		d.add(top, "cannot read the file: %s", errText(err))
	} else {
		decode(d, data)
	}
	l.problems = append(l.problems, d.problems...)
	l.envVars = append(l.envVars, d.envVars...)
}

// errText is a file error without the path, which the problem already gives.
func errText(err error) string {
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		return pathErr.Err.Error()
	}
	return err.Error()
}

func (l *loader) projectFile() {
	l.read(ProjectFileName, func(d *decoder, data []byte) {
		d.decodeFile(data, &l.project.File)
	})
}

// A source's, a pipeline's and a tag's name.
var nameForm = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

const nameRule = "a name starts with a lower-case letter, holds only lower-case letters, digits and underscores, and is at most 64 characters"

func validName(name string) bool {
	return len(name) <= 64 && nameForm.MatchString(name)
}

// sources reads sources/<name>.yaml. The directory is flat.
func (l *loader) sources() {
	one := func(file string) {
		if !l.yamlFile(file, "source") {
			return
		}
		source := &Source{Name: strings.TrimSuffix(path.Base(file), extension), Path: file}
		l.project.Sources = append(l.project.Sources, source)
		l.read(file, func(d *decoder, data []byte) { decodeSource(d, data, source) })
	}
	defer func() {
		for _, file := range l.heldIn(SourcesDir) {
			one(file)
		}
	}()
	if l.dir == "" {
		return
	}
	entries, err := os.ReadDir(filepath.Join(l.dir, SourcesDir))
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			l.add(SourcesDir, top, "cannot read the directory: %s", errText(err))
		}
		return
	}
	for _, entry := range entries {
		file := path.Join(SourcesDir, entry.Name())
		switch {
		case strings.HasPrefix(entry.Name(), "."):
		case entry.IsDir():
			l.walk(file, func(nested string) {
				l.add(nested, top, "source files sit directly in %s/: move it to %s", SourcesDir, path.Join(SourcesDir, yamlName(nested)))
			})
		default:
			one(file)
		}
	}
}

// heldIn are the files held in memory under a directory of the project that
// were not read from disk, in order.
func (l *loader) heldIn(dir string) []string {
	var out []string
	for file := range l.held {
		if strings.HasPrefix(file, dir+"/") && !slices.Contains(l.files, file) {
			out = append(out, file)
		}
	}
	slices.Sort(out)
	return out
}

// pipelines reads pipelines/**/<name>.yaml.
func (l *loader) pipelines() {
	byName := map[string]string{}
	defer func() {
		for _, file := range l.heldIn(PipelinesDir) {
			l.pipeline(file, byName)
		}
	}()
	if l.dir == "" {
		return
	}
	l.walk(PipelinesDir, func(file string) { l.pipeline(file, byName) })
}

// pipeline reads one pipeline file. byName holds the file of each pipeline
// name read so far.
func (l *loader) pipeline(file string, byName map[string]string) {
	if !l.yamlFile(file, "pipeline") {
		return
	}
	name := strings.TrimSuffix(path.Base(file), extension)
	pipeline := &Pipeline{Name: name, Path: file}
	l.project.Pipelines = append(l.project.Pipelines, pipeline)
	l.read(file, func(d *decoder, data []byte) {
		pipeline.text = strings.TrimPrefix(string(data), byteOrderMark)
		d.decodeFile(data, &pipeline.File)
		pipeline.Secrets = pipeline.File.secrets()
	})
	if first, taken := byName[name]; taken {
		l.add(file, top, "the pipeline name %q is already taken by %s; a pipeline's name is its file's base name, whatever directory it is in", name, first)
	} else {
		byName[name] = file
	}
}

// yamlFile reports whether a file is one to read. A .yml file is a problem
// that names the fix; a file of another kind is left alone. A .yaml file
// whose base name is not a name is read, and reported.
func (l *loader) yamlFile(file, kind string) bool {
	switch path.Ext(file) {
	case wrongExtension:
		l.add(file, top, "project files end in %s: rename it to %s", extension, path.Join(path.Dir(file), yamlName(file)))
		return false
	case extension:
		if name := strings.TrimSuffix(path.Base(file), extension); !validName(name) {
			l.add(file, top, "%q is not a %s name (the file's base name): %s", name, kind, nameRule)
		}
		return true
	}
	return false
}

// yamlName is a file's base name with the .yaml extension.
func yamlName(file string) string {
	base := path.Base(file)
	return strings.TrimSuffix(base, path.Ext(base)) + extension
}

// walk calls each for every .yaml and .yml file under a directory of the
// project, in lexical order, skipping hidden files and directories.
func (l *loader) walk(dir string, each func(file string)) {
	root := filepath.Join(l.dir, filepath.FromSlash(dir))
	err := filepath.WalkDir(root, func(full string, entry fs.DirEntry, err error) error {
		if err != nil {
			if full == root && errors.Is(err, fs.ErrNotExist) {
				return fs.SkipAll
			}
			return err
		}
		if full != root && strings.HasPrefix(entry.Name(), ".") {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			return nil
		}
		if ext := filepath.Ext(full); ext != extension && ext != wrongExtension {
			return nil
		}
		rel, err := filepath.Rel(l.dir, full)
		if err != nil {
			return err
		}
		each(filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		l.add(dir, top, "cannot read the directory: %s", errText(err))
	}
}

// decodeSource reads a source file. Its `type` decides which keys it has, so
// that is read first.
func decodeSource(d *decoder, data []byte, source *Source) {
	root := d.parse(data)
	if root == nil {
		return
	}
	var typ *yaml.Node
	for i := 0; i+1 < len(root.Content); i += 2 {
		if key := root.Content[i]; key.Kind == yaml.ScalarNode && key.Value == "type" {
			typ = root.Content[i+1]
			break
		}
	}
	last := len(SourceKinds) - 1
	types := strings.Join(SourceKinds[:last], ", ") + " or " + SourceKinds[last]
	switch {
	case typ == nil:
		d.add(top, "missing required key \"type\": %s", types)
	case typ.Kind == yaml.AliasNode:
	case typ.Kind == yaml.ScalarNode && typ.Value == SourceOracle:
		source.Type, source.Oracle = SourceOracle, &OracleSource{}
		d.decodeStruct(root, reflect.ValueOf(source.Oracle).Elem(), top, "")
	case typ.Kind == yaml.ScalarNode && typ.Value == SourceSQLServer:
		source.Type, source.SQLServer = SourceSQLServer, &SQLServerSource{}
		d.decodeStruct(root, reflect.ValueOf(source.SQLServer).Elem(), top, "")
	case typ.Kind == yaml.ScalarNode && typ.Value == SourceSSAS:
		source.Type, source.SSAS = SourceSSAS, &SSASSource{}
		d.decodeStruct(root, reflect.ValueOf(source.SSAS).Elem(), top, "")
	case typ.Kind == yaml.ScalarNode && typ.Value == SourceLocal:
		source.Type, source.Local = SourceLocal, &LocalSource{}
		d.decodeStruct(root, reflect.ValueOf(source.Local).Elem(), top, "")
	case typ.Kind == yaml.ScalarNode && typ.Value == SourceSFTP:
		source.Type, source.SFTP = SourceSFTP, &SFTPSource{}
		d.decodeStruct(root, reflect.ValueOf(source.SFTP).Elem(), top, "")
	case typ.Kind == yaml.ScalarNode && typ.Value == SourceFTP:
		source.Type, source.FTP = SourceFTP, &FTPSource{}
		d.decodeStruct(root, reflect.ValueOf(source.FTP).Elem(), top, "")
	case typ.Kind == yaml.ScalarNode && typ.Value == SourceS3:
		source.Type, source.S3 = SourceS3, &S3Source{}
		d.decodeStruct(root, reflect.ValueOf(source.S3).Elem(), top, "")
	default:
		d.add(at(typ), "type: expected %s, found %s", types, describe(typ))
	}
}

// EngineProblem compares the project file's `engine` with the running
// engine's version, which must be equal exactly. A dev build, one with no
// stamped version, compares nothing.
func (p *Project) EngineProblem(running string) (engine.Problem, bool) {
	file := &p.File
	if running == engine.DevVersion || !file.Has("engine") || file.Engine == "" || file.Engine == running {
		return engine.Problem{}, false
	}
	pos := file.At("engine")
	return engine.Problem{
		Path: ProjectFileName, Line: pos.Line, Column: pos.Column,
		Message: "engine: " + engine.VersionsDiffer(file.Engine, "engine "+running),
	}, true
}
