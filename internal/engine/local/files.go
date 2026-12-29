package local

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/extract"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/numtext"
	"github.com/druarnfield/scoot/internal/pipelinerun"
	"github.com/druarnfield/scoot/internal/plan"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/state"
)

// The operations on a target's list of loaded files (file sources spec #394,
// section 21). Each is of one pipeline in one environment.

// ListFiles reads the list of loaded files of one pipeline's target from
// scoot's records. It connects to no source and never writes.
func (e *Engine) ListFiles(ctx context.Context, req engine.FilesListRequest) (result engine.FilesListResult, err error) {
	// Nothing leaves the engine with a password in it.
	c := e.newCall()
	defer func() {
		r := c.redactor()
		result, err = engine.Redact(r, result), r.Error(err)
	}()
	defer cancelled(ctx, &result, &err)
	defer c.recovered(&err)
	on, err := e.openFiles(ctx, c, req.ProjectDir, req.Environment, req.Pipeline, withoutSources)
	if err != nil {
		return engine.FilesListResult{}, err
	}
	defer on.close()

	result = engine.FilesListResult{
		Project: on.project(), Environment: on.prep.envName, Pipeline: on.pipeline.Name, Target: on.target.String(),
		StateSchemaExists: on.stateExists, Files: []engine.LoadedFile{},
	}
	if !on.stateExists {
		return result, nil
	}
	list, err := on.read(ctx, on.records)
	if err != nil {
		return engine.FilesListResult{}, unreadable(on.prep.envName, err, "the loaded files of %s could not be read", on.target)
	}
	result.ListExists = list.exists
	if list.damage != "" {
		result.Damaged = &list.damage
	}
	picked := list.names()
	if len(req.Files) > 0 {
		if picked, _, err = project.SelectFiles(req.Files, picked); err != nil {
			return engine.FilesListResult{}, filesRefused("%v", err)
		}
	}
	result.Files = on.rows(list, picked)
	return result, nil
}

// ForgetFiles takes data files out of the list of loaded files of one
// pipeline's target, under the target's lock. A dry run takes no lock and
// writes nothing.
func (e *Engine) ForgetFiles(ctx context.Context, req engine.FilesChangeRequest) (result engine.FilesForgetResult, err error) {
	c := e.newCall()
	defer func() {
		r := c.redactor()
		result, err = engine.Redact(r, result), r.Error(err)
	}()
	defer cancelled(ctx, &result, &err)
	defer c.recovered(&err)
	if err := filesNamed(req); err != nil {
		return engine.FilesForgetResult{}, err
	}
	on, err := e.openFiles(ctx, c, req.ProjectDir, req.Environment, req.Pipeline, withoutSources)
	if err != nil {
		return engine.FilesForgetResult{}, err
	}
	defer on.close()

	result = engine.FilesForgetResult{
		Project: on.project(), Environment: on.prep.envName, Pipeline: on.pipeline.Name, Target: on.target.String(),
		Strategy: on.pipeline.File.Strategy, DryRun: req.DryRun,
	}
	err = on.change(ctx, req.DryRun, func(list loadedList) (filesChange, error) {
		if !list.exists {
			return filesChange{}, filesRefused("%s has no list of loaded files, so there is nothing to forget", on.target)
		}
		picked, unmatched, err := project.SelectFiles(req.Files, list.names())
		if err != nil {
			return filesChange{}, filesRefused("%v", err)
		}
		if len(unmatched) > 0 {
			return filesChange{}, filesRefused("nothing was forgotten: %s picks none of the %s of %s, whose names `scoot files list %s` shows",
				strings.Join(unmatched, ", "), numtext.Count(len(list.files), "loaded file"), on.target, on.pipeline.Name)
		}
		result.Files = on.rows(list, picked)
		return filesChange{files: state.FilesLoaded{Gone: picked}}, nil
	})
	if err != nil {
		return engine.FilesForgetResult{}, err
	}
	return result, nil
}

// AcceptFiles records matching data files of one pipeline as loaded without
// loading them, under the target's lock. The files are hashed before the lock
// is taken, so that a long read holds no run up: what becomes of each is
// decided from the list as it is under the lock. A dry run hashes them too,
// takes no lock and writes nothing.
func (e *Engine) AcceptFiles(ctx context.Context, req engine.FilesChangeRequest) (result engine.FilesAcceptResult, err error) {
	c := e.newCall()
	defer func() {
		r := c.redactor()
		result, err = engine.Redact(r, result), r.Error(err)
	}()
	defer cancelled(ctx, &result, &err)
	defer c.recovered(&err)
	if err := filesNamed(req); err != nil {
		return engine.FilesAcceptResult{}, err
	}
	on, err := e.openFiles(ctx, c, req.ProjectDir, req.Environment, req.Pipeline, withSources)
	if err != nil {
		return engine.FilesAcceptResult{}, err
	}
	defer on.close()
	if !on.stateExists {
		return engine.FilesAcceptResult{}, engine.Errorf(engine.CodeStateSchemaOlder,
			"the environment %s has no state schema %s to record a file in: the first run creates it, whatever becomes of its pipelines", on.prep.envName, state.Schema)
	}
	hashed, source, err := on.hash(ctx, req.Files)
	if err != nil {
		return engine.FilesAcceptResult{}, err
	}

	result = engine.FilesAcceptResult{
		Project: on.project(), Environment: on.prep.envName, Pipeline: on.pipeline.Name, Target: on.target.String(),
		Strategy: on.pipeline.File.Strategy, DryRun: req.DryRun, Files: []engine.AcceptedFile{}, AlreadyLoaded: []string{},
	}
	err = on.change(ctx, req.DryRun, func(list loadedList) (filesChange, error) {
		held := map[string]state.LoadedFile{}
		for _, file := range list.files {
			held[file.Name] = file
		}
		// Rows an older list left are no part of the one that begins here.
		change := filesChange{files: state.FilesLoaded{Replace: !list.exists}}
		if !list.exists {
			change.source = source
		}
		for _, file := range hashed {
			before, known := held[file.Name]
			if known && before.SHA256 == file.SHA256 {
				result.AlreadyLoaded = append(result.AlreadyLoaded, file.Name)
				continue
			}
			result.Files = append(result.Files, engine.AcceptedFile{FileName: file.Name, SizeBytes: file.Size, SHA256: file.SHA256, Changed: known})
			// The rows loaded under the name are still in the target.
			change.files.Read = append(change.files.Read, state.LoadedFile{
				Name: file.Name, Size: file.Size, Modified: file.Modified, ETag: file.ETag, SHA256: file.SHA256, Rows: before.Rows, Accepted: true,
			})
		}
		return change, nil
	})
	if err != nil {
		return engine.FilesAcceptResult{}, err
	}
	return result, nil
}

// hash connects to the pipeline's source, picks the files asked for among
// those that match now, and hashes each. With them comes the record that
// stands beside a list of loaded files.
func (on *filesOf) hash(ctx context.Context, asked []string) ([]extract.HashedFile, *state.FilesSource, error) {
	name := on.pipeline.File.Source
	conn, err := extract.Connect(ctx, on.db, on.prep.project.Source(name), on.prep.lookup, extract.ConnectOptions{})
	if err != nil {
		return nil, nil, engine.Errorf(engine.CodeSourceUnreachable, "the source %s could not be connected to: %v", name, err)
	}
	defer conn.Close()
	query, err := pipelinerun.OpenListing(ctx, conn, on.pipeline)
	if err != nil {
		return nil, nil, engine.Errorf(engine.CodeSourceUnreachable, "the data files of %s on the source %s could not be listed: %v", on.pipeline.Name, name, err)
	}
	defer query.Close()

	listing := query.Files()
	names := make([]string, len(listing.FileSet))
	for i, file := range listing.FileSet {
		names[i] = file.Name
	}
	picked, unmatched, err := project.SelectFiles(asked, names)
	if err != nil {
		return nil, nil, filesRefused("%v", err)
	}
	if len(unmatched) > 0 {
		return nil, nil, filesRefused("nothing was accepted: %s picks none of the %s that %s finds on the source %s now, by its files and except",
			strings.Join(unmatched, ", "), numtext.Count(len(names), "matching file"), on.pipeline.Name, name)
	}
	// Neither a run nor this can keep such a name in the list: it is refused
	// before any file is read.
	if count, said := plan.Unlistable(picked); count > 0 {
		names, rename := "the name of 1 file", "rename the file"
		if count > 1 {
			names, rename = "the names of "+numtext.Count(count, "file"), "rename the files"
		}
		return nil, nil, filesRefused("nothing was accepted: the list of loaded files cannot hold %s picked: %s; %s, or pick other files", names, said, rename)
	}
	var hashed []extract.HashedFile
	for _, name := range picked {
		file, err := query.HashFile(ctx, name)
		if err != nil {
			return nil, nil, filesRefused("nothing was accepted: %v", err)
		}
		hashed = append(hashed, file)
	}
	return hashed, pipelinerun.FilesSource(listing.Address, on.pipeline), nil
}

// filesRefused is a request about loaded files that is refused as a whole:
// nothing was written.
func filesRefused(format string, args ...any) error {
	return engine.Errorf(engine.CodeFilesRefused, format, args...)
}

// filesNamed refuses a change that names no file: --file is compulsory.
func filesNamed(req engine.FilesChangeRequest) error {
	if len(req.Files) == 0 {
		return filesRefused("say which files with --file: exact names, or a file pattern in quotes")
	}
	return nil
}

// filesChange is what becomes of a target's list of loaded files. source is
// the record to write beside a list that begins with this change; nil when
// the target has one.
type filesChange struct {
	files  state.FilesLoaded
	source *state.FilesSource
}

// change reads the list, has decide say what becomes of it, and writes that.
// It holds the target's lock from before the read to the commit, as a
// pipeline run does, so that no run decides from a list that is changing, and
// it does not wait for the lock. A dry run reads without it and writes
// nothing. An error of decide's changes nothing.
func (on *filesOf) change(ctx context.Context, dryRun bool, decide func(loadedList) (filesChange, error)) error {
	decided := func(from mssql.Executor) (filesChange, error) {
		var list loadedList
		if on.stateExists {
			var err error
			if list, err = on.read(ctx, from); err != nil {
				return filesChange{}, unreadable(on.prep.envName, err, "the loaded files of %s could not be read", on.target)
			}
		}
		if list.damage != "" {
			return filesChange{}, filesRefused("the load state of %s cannot be read: %s; run with --full-refresh, which replaces it", on.target, list.damage)
		}
		return decide(list)
	}
	if dryRun || !on.stateExists {
		_, err := decided(on.records)
		return err
	}

	tx, err := on.instance.Begin(ctx)
	if err != nil {
		return unwritable(err, "could not open a transaction to change the loaded files of %s", on.target)
	}
	defer tx.Rollback()
	granted, err := tx.Lock(ctx, state.TargetLock(on.target.Key()), 0)
	if err != nil {
		return unwritable(err, "could not take the lock on %s", on.target)
	}
	if !granted {
		return engine.Errorf(engine.CodeTargetLockHeld, "another run holds the lock on %s, and nothing was changed: try again when it is done", on.target)
	}
	// From here to the commit no migration can start.
	if err := state.HoldVersion(ctx, tx, on.prep.lockWait()); err != nil {
		var engErr *engine.Error
		if errors.As(err, &engErr) {
			return err
		}
		return unwritable(err, "could not check the state schema's version")
	}
	change, err := decided(tx)
	if err != nil {
		return err
	}
	if change.source != nil {
		err = state.StartLoadedFiles(ctx, tx, on.project(), on.target.Key(), on.pipeline.Name, "", *change.source)
	}
	if err == nil {
		err = state.RecordLoadedFiles(ctx, tx, on.project(), on.target.Key(), on.pipeline.Name, "", change.files)
	}
	if err == nil {
		err = on.beforeCommit(ctx, tx)
	}
	if err != nil {
		return unwritable(err, "could not change the loaded files of %s, and nothing was changed", on.target)
	}
	if err = tx.Commit(ctx); err == nil {
		if injected := on.afterCommit(ctx); injected != nil {
			err = &mssql.CommitError{Err: injected}
		}
	}
	var sent *mssql.CommitError
	if errors.As(err, &sent) {
		return unwritable(err, "the commit of the change to the loaded files of %s returned an error, so it may have landed or not: `scoot files list %s` shows which",
			on.target, on.pipeline.Name)
	}
	if err != nil {
		return unwritable(err, "could not change the loaded files of %s, and nothing was changed", on.target)
	}
	return nil
}

// filesOf is what an operation on loaded files works on: one pipeline that
// reads data files, its target, and the environment that holds the list.
type filesOf struct {
	prep     *prepared
	pipeline *project.Pipeline
	target   definition.Table
	db       *duck.DB
	instance *mssql.Server
	// records reads scoot's records outside a transaction.
	records     mssql.Executor
	stateExists bool
	// points is for the crash-safety tests only; it holds nothing in a
	// released build.
	points engine.StagePoints //nolint:unused // read only in a build with the stage points
}

func (on *filesOf) project() string { return on.prep.project.File.Name }

func (on *filesOf) close() {
	on.instance.Close()
	on.db.Close()
}

// openFiles finds the pipeline and connects to the environment. A state
// schema of another version is an engine error; one that is missing is not.
func (e *Engine) openFiles(ctx context.Context, c *call, projectDir, environment, pipeline string, sources bool) (*filesOf, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	prep, err := e.prepareWith(c, projectDir, environment, func(p *project.Project) ([]*project.Pipeline, error) {
		i := slices.IndexFunc(p.Pipelines, func(one *project.Pipeline) bool { return one.Name == pipeline })
		if i < 0 {
			return nil, engine.Errorf(engine.CodeUnknownPipeline, "there is no pipeline %q: the project %s has no file for it", pipeline, p.File.Name)
		}
		if !p.Pipelines[i].ReadsFiles() {
			return nil, filesRefused("%s reads no data files, so it has no loaded files", pipeline)
		}
		return p.Pipelines[i : i+1], nil
	}, sources)
	if err != nil {
		return nil, err
	}
	db, instance, err := e.connect(ctx, prep)
	if err != nil {
		return nil, err
	}
	on := &filesOf{
		prep: prep, pipeline: prep.pipelines[0], target: targetOf(prep.pipelines[0], prep.settings.Database),
		db: db, instance: instance, records: state.WithLockWait(instance, prep.lockWait()),
		points: e.opts.StagePoints,
	}
	version, exists, err := state.ReadVersion(ctx, on.records)
	switch {
	case err != nil:
		err = unreadable(prep.envName, err, "the state schema's version could not be read")
	case version > state.Version:
		err = state.Newer(version)
	case exists && version < state.Version:
		err = state.Older(version)
	}
	if err != nil {
		on.close()
		return nil, err
	}
	on.stateExists = exists
	return on, nil
}

// loadedList is a target's list of loaded files as it was read.
type loadedList struct {
	// exists is false when the target has no list; whatever rows an older
	// one left are then no list, and files is empty.
	exists bool
	// damage is why the record beside the list cannot be read.
	damage string
	files  []state.LoadedFile
}

func (l loadedList) names() []string {
	names := make([]string, len(l.files))
	for i, file := range l.files {
		names[i] = file.Name
	}
	return names
}

func (on *filesOf) read(ctx context.Context, from mssql.Executor) (loadedList, error) {
	loaded, err := state.ReadAllLoadState(ctx, from, on.project(), on.target.Key())
	if err != nil {
		return loadedList{}, err
	}
	list := loadedList{exists: loaded.Files != nil || loaded.Damage != "", damage: loaded.Damage}
	if list.exists {
		list.files, err = state.ReadLoadedFiles(ctx, from, on.project(), on.target.Key())
	}
	return list, err
}

// rows are the files of the list that were picked, as the result gives them.
func (on *filesOf) rows(list loadedList, picked []string) []engine.LoadedFile {
	out := []engine.LoadedFile{}
	for _, file := range list.files {
		if !slices.Contains(picked, file.Name) {
			continue
		}
		out = append(out, engine.LoadedFile{
			Project: on.project(), Target: strings.ToLower(on.target.Key()), FileName: file.Name,
			SizeBytes: file.Size, ModifiedAt: file.Modified.UTC().Format("2006-01-02T15:04:05.0000000Z07:00"), ETag: nullable(file.ETag),
			SHA256: file.SHA256, RowsLoaded: file.Rows, LoadedAt: rfc3339(file.LoadedAt), RunID: nullable(file.RunID), Pipeline: file.Pipeline,
			Accepted: file.Accepted, AcceptedBy: nullable(file.AcceptedBy),
		})
	}
	return out
}

// nullable is nil for a value that is empty because there is none.
func nullable(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}
