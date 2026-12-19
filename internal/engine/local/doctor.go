package local

import (
	"cmp"
	"context"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"syscall"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/numtext"
	"github.com/druarnfield/scoot/internal/pipelinerun"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/sqltext"
	"github.com/druarnfield/scoot/internal/state"
)

// Doctor reports whether this container can reach what the project needs.
// It is read-only towards every database, and every check that can be
// evaluated runs even after another fails. A check that depends on one that
// failed is left out, so one fault shows as one failure.
func (e *Engine) Doctor(ctx context.Context, req engine.DoctorRequest) (result engine.DoctorResult, err error) {
	// Nothing leaves the engine with a password in it.
	c := e.newCall()
	defer func() {
		r := c.redactor()
		result, err = engine.Redact(r, result), r.Error(err)
	}()
	defer cancelled(ctx, &result, &err)
	defer c.recovered(&err)
	if err := ctx.Err(); err != nil {
		return engine.DoctorResult{}, err
	}

	// Outside a project there is none to read.
	var p *project.Project
	var envName string
	var env *project.Environment
	if req.ProjectDir != "" {
		loaded, err := project.Load(req.ProjectDir)
		if err != nil {
			return engine.DoctorResult{}, err
		}
		if len(loaded.Problems) > 0 {
			return engine.DoctorResult{}, invalidProject(loaded.Problems)
		}
		p = loaded.Project
		c.setRedactor(p, e.lookup())
		if envName, env, err = p.Environment(req.Environment); err != nil {
			return engine.DoctorResult{}, err
		}
	}

	// No extension is loaded at the start: each one is a check.
	db, err := duck.Open(ctx, duck.Options{ExtensionDir: extensionDir(e.opts), TempDir: tempDir(e.opts)})
	if err != nil {
		return engine.DoctorResult{}, err
	}
	defer db.Close()

	d := &doctor{engine: e, ctx: ctx, db: db, project: p, envName: envName, env: env, lookup: e.lookup(), loaded: map[string]bool{}}
	d.engineVersion()
	d.extensions()
	d.caBundle()
	d.tempDir()
	d.memoryLimit()
	if p != nil {
		d.envVars()
		d.environment()
		d.sources()
		d.shortPasswords()
	}
	if err := ctx.Err(); err != nil {
		return engine.DoctorResult{}, err
	}
	return d.result(), nil
}

// doctor is one call of Doctor: what it examines and what it has found.
type doctor struct {
	engine  *Engine
	ctx     context.Context
	db      *duck.DB
	project *project.Project
	// envName and env are the chosen environment; nil outside a project.
	envName string
	env     *project.Environment
	lookup  project.Lookup
	// loaded says which extensions loaded.
	loaded map[string]bool

	checks   []engine.Check
	warnings []engine.DoctorWarning
}

func (d *doctor) check(code engine.CheckCode, subject string, ok bool, format string, args ...any) {
	d.checks = append(d.checks, engine.Check{Check: code, Subject: subject, OK: ok, Message: fmt.Sprintf(format, args...)})
}

func (d *doctor) warn(code engine.DoctorWarningCode, subject string, statement *string, format string, args ...any) {
	d.warnings = append(d.warnings, engine.DoctorWarning{Code: code, Subject: subject, Message: fmt.Sprintf(format, args...), Statement: statement})
}

func (d *doctor) result() engine.DoctorResult {
	r := engine.DoctorResult{Checks: orEmpty(d.checks), Warnings: orEmpty(d.warnings)}
	r.Summary.Checks, r.Summary.Warnings = len(r.Checks), len(r.Warnings)
	for _, c := range r.Checks {
		if !c.OK {
			r.Summary.Failed++
		}
	}
	return r
}

// engineVersion compares the running engine with the project's, and reports
// the engine and DuckDB versions either way.
func (d *doctor) engineVersion() {
	running := d.engine.version
	versions := fmt.Sprintf("engine %s, DuckDB %s", running, d.db.Version)
	dev := running == engine.DevVersion
	if dev {
		d.warn(engine.DoctorDevBuild, engine.SubjectEngine, nil,
			"this build has no stamped version, so the engine_version check compared nothing")
	}
	switch {
	case d.project == nil:
		d.check(engine.CheckEngineVersion, engine.SubjectEngine, true, "%s", versions)
	case dev:
		d.check(engine.CheckEngineVersion, engine.SubjectEngine, true,
			"%s; a dev build is not compared with the project's engine %s", versions, d.project.File.Engine)
	case d.project.File.Engine != running:
		d.check(engine.CheckEngineVersion, engine.SubjectEngine, false,
			"the project is written for engine %s and this is %s; they must be equal exactly", d.project.File.Engine, versions)
	default:
		d.check(engine.CheckEngineVersion, engine.SubjectEngine, true, "%s, the engine the project is written for", versions)
	}
}

// extensions loads every extension in the lock, whatever the project uses.
func (d *doctor) extensions() {
	for _, ext := range engine.Extensions() {
		if err := d.db.Load(d.ctx, ext); err != nil {
			var engErr *engine.Error
			msg := err.Error()
			if errors.As(err, &engErr) {
				msg = engErr.Message
			}
			d.check(engine.CheckExtensionLoads, ext.Name, false, "%s", msg)
			continue
		}
		d.loaded[ext.Name] = true
		d.check(engine.CheckExtensionLoads, ext.Name, true, "loaded version %s, the version in the lock", ext.Version)
	}
}

// caBundle checks the CA bundle the extensions verify certificates against,
// when a variable names one.
func (d *doctor) caBundle() {
	if path := variable(d.engine.opts, engine.EnvCAFile); path != "" {
		data, err := os.ReadFile(path)
		certificates := 0
		for err == nil {
			var block *pem.Block
			if block, data = pem.Decode(data); block == nil {
				break
			}
			if block.Type == "CERTIFICATE" {
				certificates++
			}
		}
		switch {
		case err != nil:
			d.check(engine.CheckCABundle, path, false, "%s names a file that cannot be read: %s", engine.EnvCAFile, osReason(err))
		case certificates == 0:
			d.check(engine.CheckCABundle, path, false, "%s names a file that holds no certificate in PEM form", engine.EnvCAFile)
		default:
			d.check(engine.CheckCABundle, path, true, "%s: readable; holds %s", engine.EnvCAFile, numtext.Count(certificates, "certificate"))
		}
	}
	if path := variable(d.engine.opts, engine.EnvCADir); path != "" {
		entries, err := os.ReadDir(path)
		if err != nil {
			d.check(engine.CheckCABundle, path, false, "%s names a directory that cannot be read: %s", engine.EnvCADir, osReason(err))
		} else {
			d.check(engine.CheckCABundle, path, true, "%s: readable; holds %s", engine.EnvCADir, numtext.Count(len(entries), "file"))
		}
	}
}

// osReason is why a file operation failed, without repeating the path.
func osReason(err error) string {
	var pathErr *os.PathError
	if errors.As(err, &pathErr) {
		return pathErr.Err.Error()
	}
	return err.Error()
}

// tempDir checks that the directory DuckDB spills to can be written to,
// making it as DuckDB would. No amount of free space fails it.
func (d *doctor) tempDir() {
	path := tempDir(d.engine.opts)
	if err := os.MkdirAll(path, 0o755); err != nil {
		d.check(engine.CheckTempDir, path, false, "cannot be created: %s", osReason(err))
		return
	}
	probe, err := os.CreateTemp(path, "scoot_doctor_*")
	if err != nil {
		d.check(engine.CheckTempDir, path, false, "not writable: %s", osReason(err))
		return
	}
	probe.Close()
	os.Remove(probe.Name())
	var fs syscall.Statfs_t
	if err := syscall.Statfs(path, &fs); err != nil {
		d.check(engine.CheckTempDir, path, true, "writable; its free space could not be read: %v", err)
		return
	}
	d.check(engine.CheckTempDir, path, true, "writable; %s free", bytesText(fs.Bavail*uint64(fs.Bsize)))
}

// bytesText writes a size in the largest binary unit that keeps it at one
// or more.
func bytesText(n uint64) string {
	units := []string{"bytes", "KiB", "MiB", "GiB", "TiB"}
	size, unit := float64(n), 0
	for size >= 1024 && unit < len(units)-1 {
		size /= 1024
		unit++
	}
	if unit == 0 {
		return fmt.Sprintf("%d bytes", n)
	}
	return fmt.Sprintf("%.1f %s", size, units[unit])
}

// memoryLimit reports the DuckDB memory limit in effect. It fails only when
// SCOOT_MEMORY_LIMIT holds something DuckDB does not accept.
func (d *doctor) memoryLimit() {
	source := "DuckDB's default, 80% of what the container is given"
	if limit := memoryLimit(d.engine.opts); limit != "" {
		if err := d.db.SetMemoryLimit(d.ctx, limit); err != nil {
			d.check(engine.CheckMemoryLimit, engine.SubjectEngine, false, "%s: %v", engine.EnvMemoryLimit, err)
			return
		}
		source = "set by " + engine.EnvMemoryLimit
	}
	limit, err := d.db.MemoryLimit(d.ctx)
	if err != nil {
		d.check(engine.CheckMemoryLimit, engine.SubjectEngine, false, "the DuckDB memory limit could not be read: %v", err)
		return
	}
	d.check(engine.CheckMemoryLimit, engine.SubjectEngine, true, "the DuckDB memory limit is %s (%s)", limit, source)
}

// envVars checks every variable the chosen environment and the project's
// sources refer to, used by a pipeline or not. It gives names, never values.
func (d *doctor) envVars() {
	names := d.env.EnvVars()
	for _, src := range d.project.Sources {
		names = append(names, src.EnvVars()...)
	}
	slices.Sort(names)
	for _, name := range slices.Compact(names) {
		if len(project.MissingEnvVars(d.lookup, []string{name})) > 0 {
			d.check(engine.CheckEnvVarSet, name, false, "not set, or set to nothing")
			continue
		}
		d.check(engine.CheckEnvVarSet, name, true, "set")
	}
}

// environment checks the environment's instance and everything read from
// it. Each is left out when what it depends on failed: the connection when
// mssql did not load or a variable it needs is unset, and the rest when the
// connection failed.
func (d *doctor) environment() {
	if !d.loaded[alwaysLoaded] || len(project.MissingEnvVars(d.lookup, d.env.EnvVars())) > 0 {
		return
	}
	settings, problems := d.env.Resolve(d.lookup)
	if len(problems) > 0 {
		d.check(engine.CheckEnvironmentConnects, d.envName, false, "%s", problems[0].Message)
		return
	}
	instance, err := mssql.Connect(d.ctx, d.db, "environment", instanceConfig(settings))
	if err != nil {
		d.check(engine.CheckEnvironmentConnects, d.envName, false, "%v", err)
		return
	}
	defer instance.Close()
	d.check(engine.CheckEnvironmentConnects, d.envName, true, "connected to %s:%d as %s, database %s",
		settings.Host, settings.Port, settings.User, settings.Database)

	stateExists, stateKnown := d.stateSchema(instance)
	existing := d.databases(instance, settings)
	// The right to create a schema is needed for a target's schema, or for
	// the state schema the first run creates.
	if settings.CreateSchemas || stateKnown && !stateExists {
		d.createSchemaRight(instance, settings, existing)
	}
	d.orphanLoadTables(instance, settings, existing)
	if stateExists {
		d.targetsWithoutPipeline(instance, settings)
	}
}

// stateSchema checks the state schema: it fails only when it is newer than
// the engine. It returns whether the schema exists, and whether that could
// be read at all.
func (d *doctor) stateSchema(instance *mssql.Server) (exists, known bool) {
	version, exists, err := state.ReadVersion(d.ctx, instance)
	switch {
	case err != nil:
		d.check(engine.CheckStateSchema, d.envName, false, "the state schema's version could not be read: %v", err)
		return false, false
	case !exists:
		d.check(engine.CheckStateSchema, d.envName, true, "missing; the first run creates it")
	case version > state.Version:
		d.check(engine.CheckStateSchema, d.envName, false, "%s", state.Newer(version).Message)
	case version < state.Version:
		d.check(engine.CheckStateSchema, d.envName, true, "at version %d, older than this engine's version %d; the next run migrates it", version, state.Version)
	default:
		d.check(engine.CheckStateSchema, d.envName, true, "current, at version %d", version)
	}
	return exists, true
}

// targets is every pipeline's target, selected or not, with the
// environment's default database filled in.
func (d *doctor) targets(settings project.ResolvedEnvironment) []definition.Table {
	var out []definition.Table
	for _, pipeline := range d.project.Pipelines {
		out = append(out, targetOf(pipeline, settings.Database))
	}
	return out
}

// databases checks, once each, the environment's default database and every
// database a pipeline's target names, and returns the ones that exist.
func (d *doctor) databases(instance *mssql.Server, settings project.ResolvedEnvironment) (existing []string) {
	names := []string{settings.Database}
	for _, target := range d.targets(settings) {
		if !slices.ContainsFunc(names, func(n string) bool { return strings.EqualFold(n, target.Database) }) {
			names = append(names, target.Database)
		}
	}
	slices.Sort(names[1:])
	for _, name := range names {
		rows, err := instance.Query(d.ctx, "SELECT recovery_model_desc FROM sys.databases WHERE name = "+sqltext.NString(name))
		switch {
		case err != nil:
			d.check(engine.CheckDatabaseExists, name, false, "whether it exists could not be read: %v", err)
		case len(rows) == 0:
			d.check(engine.CheckDatabaseExists, name, false, "does not exist on the instance; scoot never creates a database")
		default:
			d.check(engine.CheckDatabaseExists, name, true, "exists; recovery model %s", mssql.String(rows[0][0]))
			existing = append(existing, name)
		}
	}
	return existing
}

// createSchemaRight checks that the login may create a schema: in the
// default database, and with create_schemas in every database a target
// names.
func (d *doctor) createSchemaRight(instance *mssql.Server, settings project.ResolvedEnvironment, existing []string) {
	var lacking []string
	for _, name := range existing {
		if !settings.CreateSchemas && !strings.EqualFold(name, settings.Database) {
			continue
		}
		rows, err := instance.Query(d.ctx, fmt.Sprintf("SELECT HAS_PERMS_BY_NAME(%s, 'DATABASE', 'CREATE SCHEMA') AS allowed", sqltext.NString(name)))
		if err != nil {
			d.check(engine.CheckCreateSchemaRight, d.envName, false, "the login's rights in %s could not be read: %v", name, err)
			return
		}
		if len(rows) != 1 || mssql.Null(rows[0][0]) || mssql.Int(rows[0][0]) != 1 {
			lacking = append(lacking, name)
		}
	}
	if len(lacking) > 0 {
		d.check(engine.CheckCreateSchemaRight, d.envName, false,
			"the login %s may not create a schema in %s: grant it CREATE SCHEMA, or create the schemas beforehand and set create_schemas: false",
			settings.User, strings.Join(lacking, ", "))
		return
	}
	d.check(engine.CheckCreateSchemaRight, d.envName, true, "the login %s may create a schema", settings.User)
}

// orphanLoadTables lists the load tables no pipeline of the project owns,
// each with the statement that drops it. Scoot drops nothing itself.
func (d *doctor) orphanLoadTables(instance *mssql.Server, settings project.ResolvedEnvironment, existing []string) {
	owned := map[string]bool{}
	for _, target := range d.targets(settings) {
		owned[definition.LoadTable(target).Key()] = true
	}
	for _, database := range existing {
		rows, err := instance.Query(d.ctx, fmt.Sprintf(
			`SELECT s.name AS schema_name, t.name AS table_name FROM %[1]s.sys.tables AS t JOIN %[1]s.sys.schemas AS s ON s.schema_id = t.schema_id WHERE t.name LIKE N'scoot[_]load[_]%%' ORDER BY s.name, t.name`,
			sqltext.Bracket(database)))
		if err != nil {
			// Nothing a run needs: the list is only advice.
			continue
		}
		for _, row := range rows {
			table := definition.Table{Database: database, Schema: mssql.String(row[0]), Name: mssql.String(row[1])}
			if owned[table.Key()] {
				continue
			}
			statement := definition.DropTable(table)
			d.warn(engine.DoctorOrphanLoadTable, table.String(), &statement,
				"a load table no pipeline of this project owns; when no run of another project is using it, it can be dropped")
		}
	}
}

// targetsWithoutPipeline lists the managed targets of the project that no
// pipeline writes to any more.
func (d *doctor) targetsWithoutPipeline(instance *mssql.Server, settings project.ResolvedEnvironment) {
	written := map[string]bool{}
	for _, target := range d.targets(settings) {
		written[target.Key()] = true
	}
	managed, err := state.Targets(d.ctx, instance, d.project.File.Name)
	if err != nil {
		return
	}
	for _, t := range managed {
		if !written[strings.ToLower(t.Target)] {
			d.warn(engine.DoctorTargetWithoutPipeline, t.Target, nil,
				"a managed target, last written by the pipeline %s; no pipeline of the project writes to it now", t.Pipeline)
		}
	}
}

// sources checks every source in the project, used by a pipeline or not.
// One is left out when its extension did not load or a variable it needs is
// unset.
func (d *doctor) sources() {
	for i, src := range d.project.Sources {
		extension := alwaysLoaded
		if src.Type == project.SourceOracle {
			extension = "oracle_scanner"
		}
		if !d.loaded[extension] || len(project.MissingEnvVars(d.lookup, src.EnvVars())) > 0 {
			continue
		}
		if src.SSAS != nil {
			// The check that logs in and runs a fixed statement is not built.
			d.check(engine.CheckSourceConnects, src.Name, false, "this engine cannot read an ssas source yet")
			continue
		}
		conn := pipelinerun.ConnectSource(d.ctx, d.db, fmt.Sprintf("src_%d", i), src, d.lookup)
		if why := cmp.Or(conn.Unreachable, conn.MetadataError); why != "" {
			d.check(engine.CheckSourceConnects, src.Name, false, "%s", why)
			continue
		}
		conn.Close()
		d.check(engine.CheckSourceConnects, src.Name, true, "connected and answered a query")
	}
}

// shortPasswords warns of every password variable whose value is too short
// to redact. It gives the name, never the value.
func (d *doctor) shortPasswords() {
	for _, name := range d.project.PasswordEnvVars() {
		if v, ok := d.lookup(name); ok && v != "" && len(v) < engine.MinRedactedLength {
			d.warn(engine.DoctorShortPassword, name, nil,
				"its value is shorter than %d characters, so it is not redacted from what scoot prints", engine.MinRedactedLength)
		}
	}
}
