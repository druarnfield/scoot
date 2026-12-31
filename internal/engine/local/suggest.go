package local

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/extract"
	"github.com/druarnfield/scoot/internal/pipelinerun"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/suggest"
)

// What stands for the three keys a draft leaves blank while the draft is
// read back, and for a project where a workbook is given by its path. None
// of it is printed in a draft.
const (
	draftPipeline = "draft"
	draftSource   = "folder"
	draftStrategy = "full"
	// A project of no environment anybody connects to.
	draftProject = "name: draft\nengine: 0.0.0\ndefault_environment: none\nenvironments:\n  none:\n    host: none\n    port: 1433\n    database: none\n    user: none\n    password: {env: NONE}\n"
)

// drafting is what a draft is made of and read back as: the project it
// stands in, with the pipeline's file held in memory.
type drafting struct {
	// dir is the project's directory; empty for a workbook given by its
	// path, whose project is held whole.
	dir  string
	held map[string]string
	// path is the pipeline file's path in the project and name the
	// pipeline's.
	path, name string
	// written is what the draft's text is written with: its files key, the
	// variable of its password, and what fills its blanks to read it back.
	written suggest.Written
}

// pipelineText is a pipeline of the draft's source and pattern that declares
// nothing of a sheet: what the workbook is found and opened by.
func (d drafting) pipelineText() string {
	text := fmt.Sprintf("source: %s\nfiles: %s\nformat: excel\ntarget: %s\nstrategy: %s\n", d.written.Source, strconv.Quote(d.written.Files), d.written.Target, d.written.Strategy)
	for i, except := range d.written.Except {
		if i == 0 {
			text += "except:\n"
		}
		text += "  - " + strconv.Quote(except) + "\n"
	}
	if d.written.PasswordVar != "" {
		text += "excel:\n  password: {env: " + d.written.PasswordVar + "}\n"
	}
	return text
}

// load reads the project with text as the pipeline's file, and gives the
// pipeline.
func (d drafting) load(text string) (*project.Loaded, *project.Pipeline, error) {
	held := map[string]string{d.path: text}
	for file, content := range d.held {
		held[file] = content
	}
	loaded, err := project.LoadWith(d.dir, held)
	if err != nil {
		return nil, nil, err
	}
	for _, p := range loaded.Project.Pipelines {
		if p.Path == d.path {
			return loaded, p, nil
		}
	}
	return loaded, nil, nil
}

func suggestRefused(format string, args ...any) error {
	return engine.Errorf(engine.CodeSuggestRefused, format, args...)
}

// isWorkbookPath says what was named is a file's path and not a pipeline's
// name: it ends as a file does, or holds a path separator. No pipeline is
// taken for a file by it: a pipeline's name holds lower-case letters, digits
// and underscores only (project.Load).
func isWorkbookPath(of string) bool {
	return filepath.Ext(of) != "" || strings.ContainsAny(of, `/\`)
}

// variableName is the name of an environment variable, as a project's files
// take one.
var variableName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// ofWorkbook is the drafting of a workbook given by its path: a project held
// in memory whose one source is the workbook's folder. passwordVar names the
// variable of its password, where it is encrypted.
func ofWorkbook(of, passwordVar string) (drafting, error) {
	if passwordVar != "" && !variableName.MatchString(passwordVar) {
		// Not said back: a password given in a variable's place is a secret.
		return drafting{}, suggestRefused("--password-env takes the name of an environment variable that holds the workbook's password, and not the password: letters, digits and _, not beginning with a digit")
	}
	path, err := filepath.Abs(of)
	if err != nil {
		return drafting{}, suggestRefused("%s is no path of a file: %v", of, err)
	}
	if ext := strings.ToLower(filepath.Ext(path)); ext != ".xlsx" && ext != ".xlsm" {
		return drafting{}, suggestRefused("%s is not a workbook: suggest drafts the declaration of a workbook, an .xlsx or .xlsm file, or of a pipeline that reads them, and a pipeline's name holds no dot and no slash", of)
	}
	if !utf8.ValidString(path) {
		return drafting{}, suggestRefused("%q is not UTF-8, and a pipeline file is, so no files: of one can name it: rename the file, or the folder it is in, or draft from a copy with another name", of)
	}
	if info, err := os.Stat(path); err != nil || info.IsDir() {
		return drafting{}, suggestRefused("there is no file %s", of)
	}
	return drafting{
		held: map[string]string{
			project.ProjectFileName:                          draftProject,
			project.SourcesDir + "/" + draftSource + ".yaml": "type: local\nroot: " + strconv.Quote(filepath.Dir(path)) + "\n",
		},
		path: project.PipelinesDir + "/" + draftPipeline + ".yaml", name: draftPipeline,
		written: suggest.Written{Files: suggest.FilesOf(filepath.Base(path)), PasswordVar: passwordVar, Source: draftSource, Target: "dbo." + draftPipeline, Strategy: draftStrategy},
	}, nil
}

// ofPipeline is the drafting of a pipeline of a project: its source, its
// pattern, what it leaves out and its password, whatever else its file declares or lacks.
func (e *Engine) ofPipeline(req engine.SuggestRequest) (drafting, error) {
	loaded, err := project.Load(req.ProjectDir)
	if err != nil {
		return drafting{}, err
	}
	if err := e.engineMatches(loaded.Project); err != nil {
		return drafting{}, err
	}
	var named *project.Pipeline
	for _, p := range loaded.Project.Pipelines {
		if p.Name == req.Of {
			named = p
		}
	}
	switch {
	case named == nil:
		return drafting{}, engine.Errorf(engine.CodeUnknownPipeline, "there is no pipeline %q: the project %s has no file for it. suggest takes a pipeline that reads workbooks, or the path of an .xlsx or .xlsm file", req.Of, loaded.Project.File.Name)
	case !named.ReadsFiles():
		return drafting{}, suggestRefused("the pipeline %s reads no data file: suggest drafts the declaration of a workbook, from a pipeline with a source, files and format: excel", named.Name)
	case named.File.Format != project.FormatExcel:
		return drafting{}, suggestRefused("the pipeline %s reads %s files: suggest drafts the declaration of a workbook, from a pipeline with format: excel", named.Name, named.File.Format)
	case req.PasswordEnv != "":
		return drafting{}, suggestRefused("--password-env is for a workbook given by its path: the pipeline %s declares its own password, as excel.password: {env: NAME}", named.Name)
	}
	target := named.File.Target
	if _, err := project.ParseTarget(target); err != nil {
		target = "dbo." + named.Name
	}
	return drafting{
		dir: req.ProjectDir, path: named.Path, name: named.Name,
		written: suggest.Written{Files: named.File.Files, Except: named.File.Except, PasswordVar: named.WorkbookPasswordVar(), Source: named.File.Source, Target: target, Strategy: draftStrategy},
	}, nil
}

// Suggest drafts the declaration of one sheet table of a workbook and
// previews what the draft reads (file sources spec #394, section 22). The
// guess is made here, once, for a person to check: a run never guesses. The
// preview is the run's own read of the workbook through the draft, with the
// draft's three blank keys filled in memory. Nothing is written, anywhere.
func (e *Engine) Suggest(ctx context.Context, req engine.SuggestRequest) (result engine.SuggestResult, err error) {
	// Nothing leaves the engine with a password in it.
	c := e.newCall()
	defer func() {
		r := c.redactor()
		result, err = engine.Redact(r, result), r.Error(err)
	}()
	defer cancelled(ctx, &result, &err)
	defer c.recovered(&err)
	if err := ctx.Err(); err != nil {
		return engine.SuggestResult{}, err
	}
	var d drafting
	if isWorkbookPath(req.Of) {
		d, err = ofWorkbook(req.Of, req.PasswordEnv)
	} else {
		d, err = e.ofPipeline(req)
	}
	if err != nil {
		return engine.SuggestResult{}, err
	}
	// The workbook is found and opened by a pipeline that declares nothing
	// of its sheets.
	loaded, pipeline, err := d.load(d.pipelineText())
	if err != nil {
		return engine.SuggestResult{}, err
	}
	if problems := loaded.ProblemsOfAPreview(pipeline); len(problems) > 0 || pipeline == nil {
		return engine.SuggestResult{}, invalidProject(problems)
	}
	p := loaded.Project
	lookup := e.lookup()
	c.setRedactor(p, lookup)
	src := p.Source(pipeline.File.Source)
	if missing := project.MissingEnvVars(lookup, append(src.NeededEnvVars(lookup), pipeline.EnvVars()...)); len(missing) > 0 {
		noun := "the environment variable"
		if len(missing) > 1 {
			noun = "the environment variables"
		}
		return engine.SuggestResult{}, engine.Errorf(engine.CodeMissingEnvVar, "%s %s must be set and not empty", noun, strings.Join(missing, ", "))
	}
	if problems := src.ResolveProblems(lookup); len(problems) > 0 {
		return engine.SuggestResult{}, invalidProject(problems)
	}
	db, err := startUpFor(ctx, e.opts, pipeline)
	if err != nil {
		return engine.SuggestResult{}, err
	}
	defer db.Close()
	conn, err := extract.Connect(ctx, db, src, lookup, extract.ConnectOptions{})
	if err != nil {
		return engine.SuggestResult{}, suggestRefused("the source %s could not be connected to: %v", src.Name, err)
	}
	defer conn.Close()

	hints := suggest.Hints{Sheet: req.Sheet, Range: req.Range, HeaderFirst: int(req.HeaderFirst), HeaderLast: int(req.HeaderLast)}
	drafted, err := pipelinerun.Draft(ctx, conn, pipeline, hints)
	var refused *pipelinerun.PreviewRefused
	switch {
	case ctx.Err() != nil:
		return engine.SuggestResult{}, ctx.Err()
	case errors.As(err, &refused):
		return engine.SuggestResult{}, suggestRefused("%s", refused.Why)
	case d.dir == "" && extract.NoWorkbookPassword(err):
		// The reader's words, and how a password is given to a draft.
		return engine.SuggestResult{}, suggestRefused("%v. For a workbook given by its path, name the environment variable that holds its password: --password-env NAME", err)
	case err != nil:
		return engine.SuggestResult{}, suggestRefused("%v", err)
	}
	blank := d.written
	blank.Source, blank.Target, blank.Strategy = "", "", ""
	result = engine.SuggestResult{Workbook: drafted.File, Sheet: drafted.Draft.Sheet, Draft: drafted.Draft.Text(blank), Unread: []string{}}

	// The draft is read back as the pipeline's file, with its blanks filled,
	// and previewed as any pipeline is.
	loaded, pipeline, err = d.load(drafted.Draft.Text(d.written))
	if err != nil {
		return engine.SuggestResult{}, err
	}
	for _, problem := range loaded.Problems {
		if problem.Path == d.path {
			result.Unread = append(result.Unread, problem.Message)
		}
	}
	if len(result.Unread) > 0 || pipeline == nil {
		return result, nil
	}
	preview, err := previewOf(ctx, conn, pipeline, src.Name, engine.PreviewRequest{File: drafted.File, MaxRecords: req.MaxRecords, LastRecords: req.LastRecords})
	if err != nil {
		return engine.SuggestResult{}, err
	}
	result.Preview = &preview
	return result, nil
}
