package local

import (
	"context"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/extract"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/numtext"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/sqltext"
	"github.com/druarnfield/scoot/internal/state"
)

// Doctor reports whether this machine or container can reach what the project
// needs. It is read-only towards every database, and every check that can be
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

	db, err := duck.Open(ctx, duck.Options{TempDir: tempDir(e.opts)})
	if err != nil {
		return engine.DoctorResult{}, err
	}
	defer db.Close()

	d := &doctor{engine: e, ctx: ctx, db: db, project: p, envName: envName, env: env, lookup: e.lookup(), envFile: e.opts.EnvFile}
	d.engineVersion()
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
	// envFile is the env file lookup finds variables in beside the shell.
	envFile string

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
			"%s", engine.VersionsDiffer(d.project.File.Engine, versions))
	default:
		d.check(engine.CheckEngineVersion, engine.SubjectEngine, true, "%s, the engine the project is written for", versions)
	}
}

// caBundle checks the CA bundle a server's certificate is verified against,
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
	free, err := freeSpace(path)
	if err != nil {
		d.check(engine.CheckTempDir, path, true, "writable; its free space could not be read: %v", err)
		return
	}
	d.check(engine.CheckTempDir, path, true, "writable; %s free", bytesText(free))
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
	source := "DuckDB's default, about 80% of the machine's memory, or of the limit of its container or cgroup"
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

// envVars checks every variable the chosen environment, the project's
// sources, used by a pipeline or not, and its pipelines refer to. It gives names, never values.
// The user's and the password's are left out where a variable gives the
// authentication and does not hold `password`: they are not read.
func (d *doctor) envVars() {
	names := d.env.NeededEnvVars(d.lookup)
	for _, src := range d.project.Sources {
		names = append(names, src.NeededEnvVars(d.lookup)...)
	}
	for _, pipeline := range d.project.Pipelines {
		names = append(names, pipeline.EnvVars()...)
	}
	unset := "not set, or set to nothing"
	if d.envFile != "" {
		unset += ", in both the shell and the env file " + d.envFile
	}
	slices.Sort(names)
	for _, name := range slices.Compact(names) {
		if len(project.MissingEnvVars(d.lookup, []string{name})) > 0 {
			d.check(engine.CheckEnvVarSet, name, false, "%s", unset)
			continue
		}
		d.check(engine.CheckEnvVarSet, name, true, "set")
	}
}

// environment checks the environment's instance and everything read from
// it. Each is left out when what it depends on failed: the connection when
// a variable it needs is unset, and the rest when the connection failed.
func (d *doctor) environment() {
	if len(project.MissingEnvVars(d.lookup, d.env.NeededEnvVars(d.lookup))) > 0 {
		return
	}
	settings, problems := d.env.Resolve(d.lookup)
	if len(problems) > 0 {
		d.check(engine.CheckEnvironmentConnects, d.envName, false, "%s", problems[0].Message)
		return
	}
	config := instanceConfig(settings)
	instance, err := mssql.Connect(d.ctx, config)
	if err != nil {
		d.check(engine.CheckEnvironmentConnects, d.envName, false, "%v", err)
		return
	}
	defer instance.Close()
	as := "as " + settings.User
	if config.WindowsAuthentication() {
		// The account is the server's word for it, read after the login.
		account, err := mssql.Login(d.ctx, instance)
		if err != nil {
			d.check(engine.CheckEnvironmentConnects, d.envName, false, "connected to %s:%d with Windows authentication, and the account it logged in as could not be read: %v", settings.Host, settings.Port, err)
			return
		}
		as = "with Windows authentication as " + account
		// The checks below name the login, which under Windows
		// authentication is this account.
		settings.User = account
	}
	d.check(engine.CheckEnvironmentConnects, d.envName, true, "%s", noted(
		fmt.Sprintf("connected to %s:%d %s, database %s", settings.Host, settings.Port, as, settings.Database),
		config.NotFullyEncrypted()))

	// Each read waits for another session no longer than a run would.
	lockWait := time.Duration(settings.LockWaitSeconds) * time.Second
	records, metadata := state.WithLockWait(instance, lockWait), state.WithMetadataWait(instance, lockWait)
	stateMissing, stateReadable := d.stateSchema(records)
	// The right to create a schema is needed for a target's schema, or for
	// the state schema the first run creates in the default database.
	needsRight := func(database string) bool {
		return settings.CreateSchemas || stateMissing && strings.EqualFold(database, settings.Database)
	}
	existing := d.databases(metadata, settings, needsRight)
	d.createSchemaRight(metadata, settings, existing, needsRight)
	d.orphanLoadTables(metadata, settings, existing)
	if stateReadable {
		d.targetsWithoutPipeline(records, settings)
	}
}

// stateSchema checks the state schema: it fails when it is newer than the
// engine, or its version cannot be read. It returns whether no state schema
// was found, and whether one is there for this engine to read scoot's records
// from, which a newer one is not. SQL Server shows a login only what it has
// some right on, so one that was not found may be there and hidden.
func (d *doctor) stateSchema(records mssql.Executor) (missing, readable bool) {
	version, exists, err := state.ReadVersion(d.ctx, records)
	switch {
	case err != nil:
		d.check(engine.CheckStateSchema, d.envName, false, "the state schema's version could not be read: %v", err)
		return false, false
	case !exists:
		d.check(engine.CheckStateSchema, d.envName, true, "missing, or not visible to this login; the first run creates it if it is missing")
		return true, false
	case version > state.Version:
		d.check(engine.CheckStateSchema, d.envName, false, "%s", state.Newer(version).Message)
		return false, false
	case version < state.Version:
		d.check(engine.CheckStateSchema, d.envName, true, "at version %d, older than this engine's version %d; the next run migrates it", version, state.Version)
	default:
		d.check(engine.CheckStateSchema, d.envName, true, "current, at version %d", version)
	}
	return false, true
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
// database a pipeline's target names, and returns the ones that exist. The
// login's right to create a schema is asked only of those, so the message of
// any other that needs the right says that it was not asked.
func (d *doctor) databases(metadata mssql.Executor, settings project.ResolvedEnvironment, needsRight func(database string) bool) (existing []string) {
	names := []string{settings.Database}
	for _, target := range d.targets(settings) {
		if !slices.ContainsFunc(names, func(n string) bool { return strings.EqualFold(n, target.Database) }) {
			names = append(names, target.Database)
		}
	}
	slices.Sort(names[1:])
	for _, name := range names {
		notAsked := ""
		if needsRight(name) {
			notAsked = fmt.Sprintf(", so doctor did not ask whether the login %s may create a schema in it", settings.User)
		}
		rows, err := metadata.Query(d.ctx, "SELECT recovery_model_desc FROM sys.databases WHERE name = "+sqltext.NString(name))
		switch {
		case err != nil:
			d.check(engine.CheckDatabaseExists, name, false, "whether it exists could not be read%s: %v", notAsked, err)
		case len(rows) == 0:
			d.check(engine.CheckDatabaseExists, name, false, "does not exist on the instance%s; scoot never creates a database", notAsked)
		default:
			d.check(engine.CheckDatabaseExists, name, true, "exists; recovery model %s", mssql.String(rows[0][0]))
			existing = append(existing, name)
		}
	}
	return existing
}

// createSchemaRight checks that the login may create a schema in every
// existing database that needs it. With none to ask it is left out: a pass
// would say what doctor did not look at (#429).
func (d *doctor) createSchemaRight(metadata mssql.Executor, settings project.ResolvedEnvironment, existing []string, needsRight func(database string) bool) {
	var asked, lacking []string
	for _, name := range existing {
		if !needsRight(name) {
			continue
		}
		asked = append(asked, name)
		rows, err := metadata.Query(d.ctx, fmt.Sprintf("SELECT HAS_PERMS_BY_NAME(%s, 'DATABASE', 'CREATE SCHEMA') AS allowed", sqltext.NString(name)))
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
	if len(asked) > 0 {
		d.check(engine.CheckCreateSchemaRight, d.envName, true, "the login %s may create a schema in %s", settings.User, strings.Join(asked, ", "))
	}
}

// orphanLoadTables lists the load tables no pipeline of the project owns,
// and the key tables a sweep fills beside them, each with the statement that
// drops it, and says of which database they could not be listed. A table the
// login may not see is left out with no word. Scoot drops nothing itself.
func (d *doctor) orphanLoadTables(metadata mssql.Executor, settings project.ResolvedEnvironment, existing []string) {
	owned := map[string]bool{}
	for _, target := range d.targets(settings) {
		owned[definition.LoadTable(target).Key()] = true
		owned[definition.KeyTable(target).Key()] = true
	}
	for _, database := range existing {
		rows, err := loadTables(d.ctx, metadata, database)
		if err != nil {
			// Nothing a run needs, so no check fails: but a list that was
			// not read is not an empty one.
			d.warn(engine.DoctorLoadTablesUnread, database, nil,
				"its load tables could not be listed, so doctor does not know whether one is left that no pipeline of this project owns: %v", err)
			continue
		}
		for _, row := range rows {
			table := definition.Table{Database: database, Schema: mssql.String(row[0]), Name: mssql.String(row[1])}
			if owned[table.Key()] {
				continue
			}
			statement := definition.DropTable(table)
			what := "a load table no pipeline of this project owns"
			if definition.IsKeyTable(table.Name) {
				what = "a key table, which a sweep fills, that no pipeline of this project owns"
			}
			d.warn(engine.DoctorOrphanLoadTable, table.String(), &statement,
				"%s; when no run of another project is using it, it can be dropped", what)
		}
	}
}

// loadTableReads is how many times the list of a database's load tables is
// read at the most.
const loadTableReads = 4

// loadTables lists the load tables and key tables of a database that the
// login may see, each its schema and its name.
//
// The list is read again when it was a deadlock victim. Listing sys.tables
// locks the entries of every table of the database, in an order that is SQL
// Server's own and not that of a session changing one of them, as a run's
// swap does. The two can deadlock, and the list, which has written nothing,
// is the one SQL Server ends (#361). There is nothing to wait for in between:
// the next read waits for whatever the other session still holds.
func loadTables(ctx context.Context, metadata mssql.Executor, database string) (rows [][]any, err error) {
	for range loadTableReads {
		rows, err = metadata.Query(ctx, fmt.Sprintf(
			`SELECT s.name AS schema_name, t.name AS table_name FROM %[1]s.sys.tables AS t JOIN %[1]s.sys.schemas AS s ON s.schema_id = t.schema_id WHERE t.name LIKE N'scoot[_]load[_]%%' ORDER BY s.name, t.name`,
			sqltext.Bracket(database)))
		if !mssql.DeadlockVictim(err) {
			break
		}
	}
	return rows, err
}

// targetsWithoutPipeline lists the managed targets of the project that no
// pipeline writes to any more, and says when they could not be read.
func (d *doctor) targetsWithoutPipeline(records mssql.Executor, settings project.ResolvedEnvironment) {
	written := map[string]bool{}
	for _, target := range d.targets(settings) {
		written[target.Key()] = true
	}
	managed, err := state.Targets(d.ctx, records, d.project.File.Name)
	if err != nil {
		// As with the load tables: nothing a run needs, but records that
		// were not read are not records of nothing.
		d.warn(engine.DoctorTargetsUnread, d.envName, nil,
			"the project's managed targets could not be read, so doctor does not know whether one is left that no pipeline writes to, and reports no target_without_pipeline: %v", err)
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
// One is left out when a variable it needs is unset.
func (d *doctor) sources() {
	for _, src := range d.project.Sources {
		if len(project.MissingEnvVars(d.lookup, src.NeededEnvVars(d.lookup))) > 0 {
			continue
		}
		found, err := extract.Check(d.ctx, d.db, src, d.lookup)
		if err != nil {
			d.check(engine.CheckSourceConnects, src.Name, false, "%v", err)
			continue
		}
		d.check(engine.CheckSourceConnects, src.Name, true, "%s", noted(extract.Reached(src), found.Note))
		d.settledFor(src.Name, found.AgeUnknown)
	}
}

// settledFor warns of the pipelines that declare a settling time on a source
// whose listing does not say how old a file is, for the reason given: each of
// their runs is blocked.
func (d *doctor) settledFor(source, unknown string) {
	if unknown == "" {
		return
	}
	var declare []string
	for _, pipeline := range d.project.Pipelines {
		if pipeline.File.Source == source && pipeline.SettledFor() > 0 {
			declare = append(declare, pipeline.Name)
		}
	}
	if len(declare) == 0 {
		return
	}
	slices.Sort(declare)
	what := "the pipeline " + declare[0] + " declares settled_for on this source and cannot run"
	if len(declare) > 1 {
		what = "the pipelines " + strings.Join(declare, ", ") + " declare settled_for on this source and cannot run"
	}
	d.warn(engine.DoctorSettledForWithoutMLSD, source, nil, "%s: %s, so the age of a data file cannot be told (settling_time_unknown)", what, unknown)
}

// noted is a message with which setting is in force, where the connection is
// not sure to be encrypted.
func noted(message, note string) string {
	if note == "" {
		return message
	}
	return message + "; " + note
}

// shortPasswords warns of every secret's variable whose value is too short
// to redact. It gives the name, never the value.
func (d *doctor) shortPasswords() {
	for _, name := range d.project.SecretEnvVars() {
		if v, ok := d.lookup(name); ok && v != "" && len(v) < engine.MinRedactedLength {
			d.warn(engine.DoctorShortPassword, name, nil,
				"its value is shorter than %d characters, so it is not redacted from what scoot prints", engine.MinRedactedLength)
		}
	}
}
