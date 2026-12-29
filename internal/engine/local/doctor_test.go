package local_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"maps"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/sqltext"
	"github.com/druarnfield/scoot/internal/state"
	"github.com/druarnfield/scoot/internal/testdb"
)

// doctor runs Doctor on an engine with the given variables.
func doctor(t *testing.T, vars map[string]string, req engine.DoctorRequest) (engine.DoctorResult, error) {
	t.Helper()
	return doctorOn(t, local.New(engine.Options{LookupEnv: env(vars)}), req)
}

func doctorOn(t *testing.T, eng engine.Engine, req engine.DoctorRequest) (engine.DoctorResult, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	return eng.Doctor(ctx, req)
}

// tempDirOnly is the variables of a container with a temp directory of the
// test's own, and nothing else.
func tempDirOnly(t *testing.T) map[string]string {
	t.Helper()
	return map[string]string{engine.EnvTempDir: filepath.Join(t.TempDir(), "spill")}
}

// checksOf is the result's checks as "check subject ok|FAILED", in order.
func checksOf(result engine.DoctorResult) []string {
	var out []string
	for _, c := range result.Checks {
		word := "ok"
		if !c.OK {
			word = "FAILED"
		}
		out = append(out, fmt.Sprintf("%s %s %s", c.Check, c.Subject, word))
	}
	return out
}

// check is the one check of a kind about a subject.
func check(t *testing.T, result engine.DoctorResult, code engine.CheckCode, subject string) engine.Check {
	t.Helper()
	for _, c := range result.Checks {
		if c.Check == code && c.Subject == subject {
			return c
		}
	}
	t.Fatalf("no %s check of %q in %v", code, subject, checksOf(result))
	return engine.Check{}
}

// absent fails when a check of the kind was reported.
func absent(t *testing.T, result engine.DoctorResult, code engine.CheckCode) {
	t.Helper()
	for _, c := range result.Checks {
		if c.Check == code {
			t.Errorf("the result has a %s check of %q (%s); want it left out", code, c.Subject, c.Message)
		}
	}
}

// warningsOf is the warnings with a code.
func warningsOf(result engine.DoctorResult, code engine.DoctorWarningCode) []engine.DoctorWarning {
	var out []engine.DoctorWarning
	for _, w := range result.Warnings {
		if w.Code == code {
			out = append(out, w)
		}
	}
	return out
}

func TestDoctorOutsideAProjectRunsOnlyTheChecksThatNeedNone(t *testing.T) {
	t.Parallel()
	vars := tempDirOnly(t)

	result, err := doctor(t, vars, engine.DoctorRequest{})
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		"engine_version engine ok",
		"temp_dir " + vars[engine.EnvTempDir] + " ok",
		"memory_limit engine ok",
	}
	if got := checksOf(result); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("checks:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if msg := check(t, result, engine.CheckEngineVersion, "engine").Message; !strings.Contains(msg, "engine dev") || !strings.Contains(msg, "DuckDB v2.0.1") {
		t.Errorf("engine_version says %q; want the engine and DuckDB versions", msg)
	}
	if msg := check(t, result, engine.CheckTempDir, vars[engine.EnvTempDir]).Message; !strings.Contains(msg, "free") {
		t.Errorf("temp_dir says %q; want its free space", msg)
	}
	if msg := check(t, result, engine.CheckMemoryLimit, "engine").Message; !strings.Contains(msg, "iB") {
		t.Errorf("memory_limit says %q; want the limit in effect", msg)
	} else if !strings.Contains(msg, "about 80% of the machine's memory, or of the limit of its container or cgroup") {
		t.Errorf("memory_limit says %q; want what the default is taken of", msg)
	}
	// The test binary is a dev build.
	dev := warningsOf(result, engine.DoctorDevBuild)
	if len(dev) != 1 || dev[0].Subject != "engine" || dev[0].Statement != nil {
		t.Errorf("dev_build warnings = %+v; want one about the engine with no statement", dev)
	}
	if want := (engine.DoctorSummary{Checks: 3, Failed: 0, Warnings: 1}); result.Summary != want {
		t.Errorf("summary = %+v, want %+v", result.Summary, want)
	}
	if _, err := os.Stat(vars[engine.EnvTempDir]); err != nil {
		t.Errorf("the temp directory was checked but is not there: %v", err)
	}
}

// doctorVars is the fixture's variables with a temp directory of the
// test's own.
func doctorVars(t *testing.T, f *testdb.Fixture) map[string]string {
	t.Helper()
	vars := f.Env()
	vars[engine.EnvTempDir] = filepath.Join(t.TempDir(), "spill")
	return vars
}

func TestDoctorChecksEveryVariableConnectionAndDatabaseOfAHealthyProject(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	source(f, "src")
	// The source `spare` is read by no pipeline: doctor checks it anyway.
	dir := writeProject(t, map[string]string{
		"scoot_project.yaml":    f.ProjectFile(),
		"sources/src.yaml":      f.SourceFile(),
		"sources/spare.yaml":    f.SourceFile(),
		"pipelines/orders.yaml": fullPipeline(f, "src", "orders"),
	})
	vars := doctorVars(t, f)

	result, err := doctor(t, vars, engine.DoctorRequest{ProjectDir: dir})
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		"engine_version engine ok",
		"temp_dir " + vars[engine.EnvTempDir] + " ok",
		"memory_limit engine ok",
		"env_var_set " + testdb.EnvMSSQLHost + " ok",
		"env_var_set " + testdb.EnvMSSQLPassword + " ok",
		"env_var_set " + testdb.EnvMSSQLPort + " ok",
		"env_var_set " + testdb.EnvMSSQLUser + " ok",
		"environment_connects test ok",
		"state_schema test ok",
		"database_exists " + testdb.Database() + " ok",
		"create_schema_right test ok",
		"source_connects spare ok",
		"source_connects src ok",
	}
	if got := checksOf(result); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("checks:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	recovery := mssql.String(one(t, f, "SELECT recovery_model_desc FROM sys.databases WHERE name = DB_NAME()"))
	if got, want := check(t, result, engine.CheckDatabaseExists, testdb.Database()).Message, "exists; recovery model "+recovery; got != want {
		t.Errorf("database_exists says %q, want %q", got, want)
	}
	if result.Summary.Checks != len(want) || result.Summary.Failed != 0 || result.Summary.Warnings != len(result.Warnings) {
		t.Errorf("summary = %+v with %d warnings; want %d checks, none failed", result.Summary, len(result.Warnings), len(want))
	}
	// Names only: no check says what a variable holds.
	doc, _ := json.Marshal(result)
	if strings.Contains(string(doc), vars[testdb.EnvMSSQLPassword]) {
		t.Errorf("the result holds the password's value:\n%s", doc)
	}
	for _, name := range []string{testdb.EnvMSSQLHost, testdb.EnvMSSQLUser} {
		if msg := check(t, result, engine.CheckEnvVarSet, name).Message; msg != "set" {
			t.Errorf("env_var_set of %s says %q; want only that it is set", name, msg)
		}
	}
}

func TestDoctorListsOrphanLoadTablesAndTargetsWithoutAPipelineAndDropsNothing(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	source(f, "src")
	files := map[string]string{
		"scoot_project.yaml":     f.ProjectFile(),
		"sources/src.yaml":       f.SourceFile(),
		"pipelines/kept.yaml":    fullPipeline(f, "src", "kept"),
		"pipelines/retired.yaml": fullPipeline(f, "src", "retired"),
	}
	dir := writeProject(t, files)
	if result, _, err := runIn(t, f, dir); err != nil || result.Outcome != engine.OutcomeSucceeded {
		t.Fatalf("the run: %+v, %v", result, err)
	}
	// The pipeline `retired` goes; a crashed run left the load table of
	// `kept` and one of a pipeline long gone.
	if err := os.Remove(filepath.Join(dir, "pipelines", "retired.yaml")); err != nil {
		t.Fatal(err)
	}
	f.Exec("CREATE TABLE " + f.Table("scoot_load_kept") + " (id int)")
	f.Exec("CREATE TABLE " + f.Table("scoot_load_long_gone") + " (id int)")
	// And a sweep that was killed left the key table of each (#321, section 6).
	keys := func(of string) string { return "[" + f.Schema + "].[scoot_load_" + of + "$keys]" }
	f.Exec("CREATE TABLE " + keys("kept") + " (id int)")
	f.Exec("CREATE TABLE " + keys("long_gone") + " (id int)")

	result, err := doctor(t, doctorVars(t, f), engine.DoctorRequest{ProjectDir: dir})
	if err != nil {
		t.Fatal(err)
	}

	// The test database is shared: other tests' load tables are orphans to
	// this project too, so only this test's schema is looked at.
	mine := strings.ToLower(testdb.Database() + "." + f.Schema + ".")
	var orphans []engine.DoctorWarning
	for _, w := range warningsOf(result, engine.DoctorOrphanLoadTable) {
		if strings.HasPrefix(strings.ToLower(w.Subject), mine) {
			orphans = append(orphans, w)
		}
	}
	gone := testdb.Database() + "." + f.Schema + ".scoot_load_long_gone"
	if len(orphans) != 2 || orphans[0].Subject != gone || orphans[1].Subject != gone+"$keys" {
		t.Fatalf("orphan_load_table warnings in this schema = %+v; want two, of %s and its key table; lists that could not be read: %+v",
			orphans, gone, warningsOf(result, engine.DoctorLoadTablesUnread))
	}
	if !strings.Contains(orphans[0].Message, "a load table no pipeline") || !strings.Contains(orphans[1].Message, "a key table, which a sweep fills, that no pipeline") {
		t.Errorf("the warnings say %q and %q", orphans[0].Message, orphans[1].Message)
	}
	if want := fmt.Sprintf("DROP TABLE IF EXISTS [%s].[%s].[scoot_load_long_gone$keys]", testdb.Database(), f.Schema); orphans[1].Statement == nil || *orphans[1].Statement != want {
		t.Errorf("statement = %v, want %q", orphans[1].Statement, want)
	}
	wantStatement := fmt.Sprintf("DROP TABLE IF EXISTS [%s].[%s].[scoot_load_long_gone]", testdb.Database(), f.Schema)
	if orphans[0].Statement == nil || *orphans[0].Statement != wantStatement {
		t.Errorf("statement = %v, want %q", orphans[0].Statement, wantStatement)
	}

	without := warningsOf(result, engine.DoctorTargetWithoutPipeline)
	retired := strings.ToLower(testdb.Database() + "." + f.Table("retired"))
	if len(without) != 1 || without[0].Subject != retired || without[0].Statement != nil {
		t.Errorf("target_without_pipeline warnings = %+v; want one, of %s, with no statement", without, retired)
	}
	if result.Summary.Failed != 0 || result.Summary.Warnings != len(result.Warnings) {
		t.Errorf("summary = %+v; warnings fail nothing", result.Summary)
	}
	// Scoot drops nothing itself.
	for _, table := range []string{"scoot_load_long_gone", "scoot_load_kept", "scoot_load_long_gone$keys", "scoot_load_kept$keys", "retired"} {
		if !exists(t, f, table) {
			t.Errorf("%s is gone after doctor", table)
		}
	}
}

// besideAChange runs doctor beside a session that has changed a load table no
// pipeline owns, dbo.scoot_load_long_gone, and not committed. Doctor's list of
// the load tables waits for that session, holding the entry of the table's
// name, for lockWait seconds at the most. during is given the session once the
// list waits, and since when.
func besideAChange(t *testing.T, lockWait int, during func(srv *testdb.OwnDatabase, other *testdb.Session, since string)) (*testdb.OwnDatabase, engine.DoctorResult) {
	t.Helper()
	ctx := context.Background()
	f := testdb.New(t)
	srv, dir := ownDatabase(t, f, map[string]string{
		"kept": "source: src\ntable: " + f.Table("src") + "\ntarget: dbo.kept\nstrategy: full\n",
	})
	setting(t, dir, fmt.Sprintf("lock_wait_seconds: %d", lockWait))
	execute(t, srv, "CREATE TABLE dbo.scoot_load_long_gone (id int)")
	other, err := srv.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Rollback()
	// In a deadlock it is not this session that gives way.
	if _, err := other.Exec(ctx, "SET DEADLOCK_PRIORITY HIGH; ALTER TABLE dbo.scoot_load_long_gone ADD more int NULL"); err != nil {
		t.Fatal(err)
	}

	type ended struct {
		result engine.DoctorResult
		err    error
	}
	done := make(chan ended, 1)
	vars := doctorVars(t, f)
	go func() {
		result, err := local.New(engine.Options{LookupEnv: env(vars)}).Doctor(ctx, engine.DoctorRequest{ProjectDir: dir})
		done <- ended{result, err}
	}()
	during(srv, other, listWaits(t, srv, ""))
	got := <-done
	if got.err != nil {
		t.Fatal(got.err)
	}
	return srv, got.result
}

// listWaits waits until a list of the load tables waits for a lock, other
// than the one that began at not, and gives when it began.
func listWaits(t *testing.T, srv *testdb.OwnDatabase, not string) string {
	t.Helper()
	for deadline := time.Now().Add(45 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		rows, err := srv.Query(context.Background(), `SELECT CONVERT(nvarchar(30), r.start_time, 126) FROM sys.dm_exec_requests r CROSS APPLY sys.dm_exec_sql_text(r.sql_handle) q
WHERE r.database_id = DB_ID() AND r.wait_type LIKE 'LCK%' AND r.session_id <> @@SPID AND q.text LIKE '%sys.tables AS t%'`)
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) == 1 && mssql.String(rows[0][0]) != not {
			return mssql.String(rows[0][0])
		}
	}
	t.Fatal("no list of the load tables waits for the other session")
	return ""
}

// Listing the tables of a database can deadlock with any session that changes
// one of them, as a run does, and the list is always the one to give way
// (#361). It is read again.
func TestDoctorReadsItsListOfLoadTablesAgainWhenItWasADeadlockVictim(t *testing.T) {
	t.Parallel()
	// SQL Server looks for deadlocks every 5 seconds. A list that waits no
	// longer than that can reach the end of its wait first, and is then no
	// deadlock victim.
	srv, result := besideAChange(t, 60, func(srv *testdb.OwnDatabase, other *testdb.Session, since string) {
		// The new name needs the entry the list holds, and the list waits for
		// what this session holds.
		if _, err := other.Exec(context.Background(), "EXEC sys.sp_rename N'dbo.scoot_load_long_gone', N'scoot_load_other'"); err != nil {
			t.Errorf("the other session was to win: %v", err)
		}
		listWaits(t, srv, since)
		other.Rollback()
	})
	gone := srv.Database() + ".dbo.scoot_load_long_gone"
	if orphans := warningsOf(result, engine.DoctorOrphanLoadTable); len(orphans) != 1 || orphans[0].Subject != gone {
		t.Errorf("orphan_load_table warnings = %+v, want one, of %s", orphans, gone)
	}
	if unread := warningsOf(result, engine.DoctorLoadTablesUnread); len(unread) != 0 {
		t.Errorf("doctor says of a list it read the second time: %+v", unread)
	}
}

// A list that could not be read is not an empty one: doctor says so. It
// stops nothing, so it is a warning.
func TestDoctorSaysThatItCouldNotListTheLoadTables(t *testing.T) {
	t.Parallel()
	srv, result := besideAChange(t, 5, func(srv *testdb.OwnDatabase, _ *testdb.Session, _ string) {
		// Until the list has waited for as long as doctor waits.
		for end := time.Now().Add(45 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			if mssql.Int(value(t, srv, `SELECT COUNT(*) FROM sys.dm_exec_requests r CROSS APPLY sys.dm_exec_sql_text(r.sql_handle) q
WHERE r.database_id = DB_ID() AND r.session_id <> @@SPID AND q.text LIKE '%sys.tables AS t%'`)) == 0 {
				return
			}
		}
		t.Error("the list still waits")
	})
	unread := warningsOf(result, engine.DoctorLoadTablesUnread)
	if len(unread) != 1 || unread[0].Subject != srv.Database() || unread[0].Statement != nil {
		t.Fatalf("load_tables_unread warnings = %+v, want one, of %s, with no statement; all: %+v", unread, srv.Database(), result.Warnings)
	}
	for _, says := range []string{"could not be listed", "after the 5 seconds scoot waits"} {
		if !strings.Contains(unread[0].Message, says) {
			t.Errorf("the warning does not say %q: %s", says, unread[0].Message)
		}
	}
	if result.Summary.Failed != 0 || result.Summary.Warnings != len(result.Warnings) {
		t.Errorf("summary = %+v; a warning fails nothing", result.Summary)
	}
}

func TestDoctorLeavesOutAConnectionCheckWhoseVariableIsUnset(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	source(f, "src")
	dir := writeProject(t, map[string]string{
		"scoot_project.yaml":    f.ProjectFile(),
		"sources/src.yaml":      f.SourceFile(),
		"sources/down.yaml":     portSource(f),
		"pipelines/orders.yaml": fullPipeline(f, "src", "orders"),
	})
	// DOWN_PORT is unset: only the source `down` needs it.
	result, err := doctor(t, doctorVars(t, f), engine.DoctorRequest{ProjectDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if c := check(t, result, engine.CheckEnvVarSet, "DOWN_PORT"); c.OK {
		t.Errorf("env_var_set of DOWN_PORT passed: %+v", c)
	}
	for _, c := range result.Checks {
		if c.Check == engine.CheckSourceConnects && c.Subject == "down" {
			t.Errorf("source_connects of down was reported (%s); want it left out", c.Message)
		}
	}
	if c := check(t, result, engine.CheckSourceConnects, "src"); !c.OK {
		t.Errorf("source_connects of src: %+v", c)
	}
	if c := check(t, result, engine.CheckEnvironmentConnects, "test"); !c.OK {
		t.Errorf("environment_connects: %+v", c)
	}
	if result.Summary.Failed != 1 || result.Summary.Checks != len(result.Checks) {
		t.Errorf("summary = %+v with %d checks; want the one fault as one failure", result.Summary, len(result.Checks))
	}

	// With a variable of the environment unset, nothing of the instance is
	// checked, and the sources that need it are left out too.
	vars := doctorVars(t, f)
	delete(vars, testdb.EnvMSSQLPassword)
	vars["DOWN_PORT"] = "1"
	result, err = doctor(t, vars, engine.DoctorRequest{ProjectDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range []engine.CheckCode{
		engine.CheckEnvironmentConnects, engine.CheckStateSchema, engine.CheckDatabaseExists,
		engine.CheckCreateSchemaRight, engine.CheckSourceConnects,
	} {
		absent(t, result, code)
	}
	if result.Summary.Failed != 1 {
		t.Errorf("summary = %+v; want the unset variable as the one failure", result.Summary)
	}
	if len(warningsOf(result, engine.DoctorOrphanLoadTable))+len(warningsOf(result, engine.DoctorTargetWithoutPipeline)) > 0 {
		t.Errorf("warnings read from the instance were given with no connection: %+v", result.Warnings)
	}
}

func TestDoctorRunsEveryOtherCheckWhenTheEnvironmentIsDown(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	source(f, "src")
	projectFile := strings.Replace(f.ProjectFile(), "port: {env: "+testdb.EnvMSSQLPort+"}", "port: {env: DOWN_PORT}", 1)
	dir := writeProject(t, map[string]string{
		"scoot_project.yaml":    projectFile,
		"sources/src.yaml":      f.SourceFile(),
		"sources/down.yaml":     portSource(f),
		"pipelines/orders.yaml": fullPipeline(f, "src", "orders"),
	})
	vars := doctorVars(t, f)
	vars["DOWN_PORT"] = "1"

	result, err := doctor(t, vars, engine.DoctorRequest{ProjectDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if c := check(t, result, engine.CheckEnvironmentConnects, "test"); c.OK || !strings.Contains(c.Message, "127.0.0.1") {
		t.Errorf("environment_connects = %+v; want a failure naming the host", c)
	}
	for _, code := range []engine.CheckCode{engine.CheckStateSchema, engine.CheckDatabaseExists, engine.CheckCreateSchemaRight} {
		absent(t, result, code)
	}
	if c := check(t, result, engine.CheckSourceConnects, "down"); c.OK {
		t.Errorf("source_connects of down passed: %+v", c)
	}
	if c := check(t, result, engine.CheckSourceConnects, "src"); !c.OK {
		t.Errorf("source_connects of src: %+v", c)
	}
	if result.Summary.Failed != 2 || result.Summary.Checks != len(result.Checks) {
		t.Errorf("summary = %+v with %d checks; want the two faults as two failures", result.Summary, len(result.Checks))
	}
}

// verifying is the fixture's text with the certificate verified: the test
// servers present SQL Server's self-signed fallback certificate.
func verifying(text string) string {
	return strings.Replace(text, "trust_server_certificate: true\n", "", 1)
}

func TestACertificateRefusalKeepsItsReasonAndAdvisesInTheProjectFilesKeys(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	source(f, "src")
	dir := writeProject(t, map[string]string{
		"scoot_project.yaml":    verifying(f.ProjectFile()),
		"sources/src.yaml":      f.SourceFile(),
		"sources/strict.yaml":   verifying(f.SourceFile()),
		"pipelines/orders.yaml": fullPipeline(f, "src", "orders"),
	})
	vars := doctorVars(t, f)
	// The environment and a source are both connected through the Go
	// driver: the reason is Go's, and the advice names only what can help a
	// certificate with no name.
	refusal := func(what, msg string) {
		t.Helper()
		for _, want := range []string{"x509:", "trust_server_certificate: true"} {
			if !strings.Contains(msg, want) {
				t.Errorf("%s says %q; want it to hold %q", what, msg, want)
			}
		}
		for _, not := range []string{"TrustServerCertificate", "HostNameInCertificate", "SSL_CERT_FILE"} {
			if strings.Contains(msg, not) {
				t.Errorf("%s says %q; want no advice in %s", what, msg, not)
			}
		}
	}

	result, err := doctor(t, vars, engine.DoctorRequest{ProjectDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	environment := check(t, result, engine.CheckEnvironmentConnects, "test")
	if environment.OK {
		t.Fatalf("environment_connects passed against a self-signed certificate: %+v", environment)
	}
	refusal("environment_connects", environment.Message)
	strict := check(t, result, engine.CheckSourceConnects, "strict")
	if strict.OK {
		t.Fatalf("source_connects passed against a self-signed certificate: %+v", strict)
	}
	refusal("source_connects", strict.Message)
	// A certificate refusal is the connection check's failure, not a check
	// of its own.
	if result.Summary.Failed != 2 {
		t.Errorf("summary = %+v; want the two refusals as the only failures:\n%s", result.Summary, strings.Join(checksOf(result), "\n"))
	}

	// A plan and a run that fail to connect use the same wording.
	eng := local.New(engine.Options{LookupEnv: env(vars)})
	_, err = eng.Plan(context.Background(), engine.PlanRequest{ProjectDir: dir})
	var engErr *engine.Error
	if !errors.As(err, &engErr) || engErr.Code != engine.CodeEnvironmentUnreachable {
		t.Fatalf("plan: %v; want environment_unreachable", err)
	}
	refusal("plan", engErr.Message)
	_, err = eng.Run(context.Background(), engine.RunRequest{ProjectDir: dir})
	if !errors.As(err, &engErr) || engErr.Code != engine.CodeEnvironmentUnreachable {
		t.Fatalf("run: %v; want environment_unreachable", err)
	}
	refusal("run", engErr.Message)
}

func TestDoctorWarnsOfAShortPasswordByNameOnly(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	source(f, "src")
	// A second environment's password is short; it is not the chosen one,
	// but its value would go unredacted all the same.
	projectFile := f.ProjectFile() + `  other:
    host: elsewhere
    database: dw
    user: loader
    password: {env: OTHER_PASSWORD}
`
	dir := writeProject(t, map[string]string{
		"scoot_project.yaml":    projectFile,
		"sources/src.yaml":      f.SourceFile(),
		"pipelines/orders.yaml": fullPipeline(f, "src", "orders"),
	})
	vars := doctorVars(t, f)
	vars["OTHER_PASSWORD"] = "zq7!x"

	result, err := doctor(t, vars, engine.DoctorRequest{ProjectDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	short := warningsOf(result, engine.DoctorShortPassword)
	if len(short) != 1 || short[0].Subject != "OTHER_PASSWORD" || short[0].Statement != nil {
		t.Fatalf("short_password warnings = %+v; want one, of OTHER_PASSWORD", short)
	}
	doc, _ := json.Marshal(result)
	if strings.Contains(string(doc), "zq7!x") {
		t.Errorf("the result holds the short password's value:\n%s", doc)
	}
	if result.Summary.Failed != 0 {
		t.Errorf("summary = %+v; a warning fails nothing", result.Summary)
	}
	// A variable of an environment that was not chosen is not required.
	for _, c := range result.Checks {
		if c.Check == engine.CheckEnvVarSet && c.Subject == "OTHER_PASSWORD" {
			t.Errorf("env_var_set checked a variable of another environment: %+v", c)
		}
	}
}

func TestDoctorPassesAMissingOrOlderStateSchemaAndFailsANewerOne(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	source(f, "src")
	srv, dir := ownDatabase(t, f, map[string]string{"orders": "source: src\ntable: " + f.Table("src") + "\ntarget: dbo.orders\nstrategy: full\n"})
	vars := doctorVars(t, f)
	stateSchema := func() engine.Check {
		t.Helper()
		result, err := doctor(t, vars, engine.DoctorRequest{ProjectDir: dir})
		if err != nil {
			t.Fatal(err)
		}
		return check(t, result, engine.CheckStateSchema, "test")
	}
	exec := func(tsql string) {
		t.Helper()
		if _, err := srv.Exec(context.Background(), tsql); err != nil {
			t.Fatal(err)
		}
	}

	if c := stateSchema(); !c.OK || !strings.Contains(c.Message, "the first run creates it") {
		t.Errorf("missing: %+v; want a pass saying the first run creates it", c)
	}
	if !mssql.Null(value(t, srv, "SELECT SCHEMA_ID(N'_scoot')")) {
		t.Error("doctor created the state schema")
	}

	exec("EXEC(N'CREATE SCHEMA _scoot')")
	exec("CREATE TABLE _scoot.schema_version (version int NOT NULL)")
	exec("INSERT INTO _scoot.schema_version VALUES (0)")
	if c := stateSchema(); !c.OK || !strings.Contains(c.Message, "the next run migrates it") {
		t.Errorf("older: %+v; want a pass saying the next run migrates it", c)
	}

	exec(fmt.Sprintf("UPDATE _scoot.schema_version SET version = %d", state.Version))
	if c := stateSchema(); !c.OK || !strings.Contains(c.Message, fmt.Sprintf("version %d", state.Version)) {
		t.Errorf("current: %+v; want a pass giving its version", c)
	}

	exec(fmt.Sprintf("UPDATE _scoot.schema_version SET version = %d", state.Version+1))
	if c := stateSchema(); c.OK || !strings.Contains(c.Message, fmt.Sprintf("version %d", state.Version+1)) {
		t.Errorf("newer: %+v; want a failure naming both versions", c)
	}
}

// A newer engine may have changed what any record means, so doctor reads none
// of them: it says the schema is newer and still makes its other checks.
func TestDoctorReadsNoRecordsFromANewerStateSchema(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	source(f, "src")
	pipeline := func(target string) string {
		return "source: src\ntable: " + f.Table("src") + "\ntarget: dbo." + target + "\nstrategy: full\n"
	}
	srv, dir := ownDatabase(t, f, map[string]string{"kept": pipeline("kept"), "retired": pipeline("retired")})
	if result, _, err := runIn(t, f, dir); err != nil || result.Outcome != engine.OutcomeSucceeded {
		t.Fatalf("the run: %+v, %v", result, err)
	}
	if err := os.Remove(filepath.Join(dir, "pipelines", "retired.yaml")); err != nil {
		t.Fatal(err)
	}
	vars := doctorVars(t, f)
	exec := func(tsql string) {
		t.Helper()
		if _, err := srv.Exec(context.Background(), tsql); err != nil {
			t.Fatal(err)
		}
	}
	examine := func() engine.DoctorResult {
		t.Helper()
		result, err := doctor(t, vars, engine.DoctorRequest{ProjectDir: dir})
		if err != nil {
			t.Fatal(err)
		}
		return result
	}

	current := examine()
	if got := warningsOf(current, engine.DoctorTargetWithoutPipeline); len(got) != 1 {
		t.Fatalf("at this engine's version: target_without_pipeline warnings = %+v; want one", got)
	}

	// The records can still be read here, and are not.
	exec(fmt.Sprintf("UPDATE _scoot.schema_version SET version = %d", state.Version+1))
	if got := warningsOf(examine(), engine.DoctorTargetWithoutPipeline); len(got) != 0 {
		t.Errorf("newer: target_without_pipeline warnings = %+v; want none", got)
	}

	// Nor can this engine's statements read these.
	exec("EXEC sp_rename N'_scoot.targets.pipeline', N'writer', N'COLUMN'")
	newer := examine()
	c := check(t, newer, engine.CheckStateSchema, "test")
	for _, version := range []int64{state.Version + 1, state.Version} {
		if c.OK || !strings.Contains(c.Message, fmt.Sprintf("version %d", version)) {
			t.Errorf("newer: %+v; want a failure naming version %d", c, version)
		}
	}
	// Every other check is made, and passes as it did.
	want := checksOf(current)
	for i := range want {
		want[i] = strings.Replace(want[i], "state_schema test ok", "state_schema test FAILED", 1)
	}
	if got := checksOf(newer); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("checks:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if newer.Summary.Failed != 1 || len(warningsOf(newer, engine.DoctorTargetWithoutPipeline)) != 0 {
		t.Errorf("summary = %+v, warnings = %+v; want one failure and no warning read from the records", newer.Summary, newer.Warnings)
	}
}

func TestDoctorChecksEachDatabaseATargetNamesOnce(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	source(f, "src")
	missing := "no_such_db_" + f.Schema
	pipeline := func(target string) string {
		return "source: src\ntable: " + f.Table("src") + "\ntarget: " + target + "\nstrategy: full\n"
	}
	dir := projectOf(t, f, map[string]string{
		"here":    pipeline(f.Table("here")),
		"there_a": pipeline(missing + ".dbo.a"),
		"there_b": pipeline(strings.ToUpper(missing) + ".dbo.b"),
		"system":  pipeline("tempdb.dbo.scoot_doctor_" + f.Schema),
	})

	result, err := doctor(t, doctorVars(t, f), engine.DoctorRequest{ProjectDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	var databases []string
	for _, c := range checksOf(result) {
		if strings.HasPrefix(c, "database_exists ") {
			databases = append(databases, c)
		}
	}
	want := []string{
		"database_exists " + testdb.Database() + " ok",
		"database_exists " + missing + " FAILED",
		"database_exists tempdb ok",
	}
	if strings.Join(databases, "\n") != strings.Join(want, "\n") {
		t.Errorf("database checks:\n%s\nwant:\n%s", strings.Join(databases, "\n"), strings.Join(want, "\n"))
	}
	if msg := check(t, result, engine.CheckDatabaseExists, "tempdb").Message; msg != "exists; recovery model SIMPLE" {
		t.Errorf("tempdb: %q", msg)
	}
	if result.Summary.Failed != 1 {
		t.Errorf("summary = %+v; want the missing database as the one failure", result.Summary)
	}
}

func TestDoctorFailsALoginThatMayNotCreateASchemaOnlyWhereItMust(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	source(f, "src")
	// A login of the test's own that may read and nothing more.
	login := "scoot_" + f.Schema
	password := "Pw-" + f.Schema + f.Project + "!9"
	f.Exec(fmt.Sprintf("CREATE LOGIN %s WITH PASSWORD = %s, CHECK_POLICY = OFF", sqltext.Bracket(login), sqltext.NString(password)))
	t.Cleanup(func() { f.Exec("DROP LOGIN " + sqltext.Bracket(login)) })
	f.Exec(fmt.Sprintf("CREATE USER %[1]s FOR LOGIN %[1]s", sqltext.Bracket(login)))
	t.Cleanup(func() { f.Exec("DROP USER " + sqltext.Bracket(login)) })
	f.Exec(fmt.Sprintf("ALTER ROLE db_datareader ADD MEMBER %s", sqltext.Bracket(login)))
	vars := doctorVars(t, f)
	vars[testdb.EnvMSSQLUser], vars[testdb.EnvMSSQLPassword] = login, password
	pipelines := map[string]string{"orders": fullPipeline(f, "src", "orders")}

	result, err := doctor(t, vars, engine.DoctorRequest{ProjectDir: projectOf(t, f, pipelines)})
	if err != nil {
		t.Fatal(err)
	}
	if c := check(t, result, engine.CheckEnvironmentConnects, "test"); !c.OK {
		t.Fatalf("environment_connects: %+v", c)
	}
	if c := check(t, result, engine.CheckCreateSchemaRight, "test"); c.OK || !strings.Contains(c.Message, login) {
		t.Errorf("create_schema_right = %+v; want a failure naming the login", c)
	}
	doc, _ := json.Marshal(result)
	if strings.Contains(string(doc), password) {
		t.Errorf("the result holds the password's value:\n%s", doc)
	}

	// With create_schemas false and a state schema there, the right is not
	// needed, so it is not checked. A run makes the state schema: this
	// binary's database is new, and no other test may have run in it yet.
	if _, _, err := runIn(t, f, projectOf(t, f, pipelines)); err != nil {
		t.Fatal(err)
	}
	result, err = doctor(t, vars, engine.DoctorRequest{ProjectDir: projectOf(t, f, pipelines, "create_schemas: false")})
	if err != nil {
		t.Fatal(err)
	}
	absent(t, result, engine.CheckCreateSchemaRight)
	if result.Summary.Failed != 0 {
		t.Errorf("summary = %+v:\n%s", result.Summary, strings.Join(checksOf(result), "\n"))
	}
}

func TestDoctorReportsAnEngineVersionMismatchAsAFailedCheckAndCarriesOn(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	source(f, "src")
	dir := projectOf(t, f, map[string]string{"orders": fullPipeline(f, "src", "orders")})
	opts := engine.Options{LookupEnv: env(doctorVars(t, f))}

	// The fixture's project is written for engine 0.0.0.
	result, err := doctorOn(t, local.NewVersion(opts, "1.2.3"), engine.DoctorRequest{ProjectDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	c := check(t, result, engine.CheckEngineVersion, "engine")
	if c.OK || !strings.Contains(c.Message, "0.0.0") || !strings.Contains(c.Message, "1.2.3") || !strings.Contains(c.Message, "DuckDB v2.0.1") {
		t.Errorf("engine_version = %+v; want a failure naming both versions and DuckDB's", c)
	}
	if want := "https://github.com/druarnfield/scoot/releases/tag/v0.0.0"; !strings.Contains(c.Message, want) {
		t.Errorf("engine_version = %+v; want it to say the project's release is at %s", c, want)
	}
	if c := check(t, result, engine.CheckSourceConnects, "src"); !c.OK {
		t.Errorf("source_connects: %+v", c)
	}
	if result.Summary.Failed != 1 {
		t.Errorf("summary = %+v", result.Summary)
	}
	if dev := warningsOf(result, engine.DoctorDevBuild); len(dev) != 0 {
		t.Errorf("a stamped build was given dev_build: %+v", dev)
	}

	result, err = doctorOn(t, local.NewVersion(opts, "0.0.0"), engine.DoctorRequest{ProjectDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if c := check(t, result, engine.CheckEngineVersion, "engine"); !c.OK {
		t.Errorf("engine_version = %+v; want a pass for the engine the project names", c)
	}
}

func TestDoctorChecksTheCABundleAVariableNames(t *testing.T) {
	t.Parallel()
	vars := tempDirOnly(t)
	dir := t.TempDir()
	write := func(name, text string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	bundle := write("site.pem", testCertificate(t)+testCertificate(t))
	bundleOf := func(file, directory string) []engine.Check {
		t.Helper()
		v := maps.Clone(vars)
		if file != "" {
			v[engine.EnvCAFile] = file
		}
		if directory != "" {
			v[engine.EnvCADir] = directory
		}
		result, err := doctor(t, v, engine.DoctorRequest{})
		if err != nil {
			t.Fatal(err)
		}
		var out []engine.Check
		for _, c := range result.Checks {
			if c.Check == engine.CheckCABundle {
				out = append(out, c)
			}
		}
		return out
	}

	if got := bundleOf("", ""); len(got) != 0 {
		t.Errorf("with neither variable set: %+v; want no ca_bundle check", got)
	}
	if got := bundleOf(bundle, ""); len(got) != 1 || !got[0].OK || got[0].Subject != bundle || !strings.Contains(got[0].Message, "2 certificates") {
		t.Errorf("a bundle of two: %+v", got)
	}
	gone := filepath.Join(dir, "gone.pem")
	if got := bundleOf(gone, ""); len(got) != 1 || got[0].OK || got[0].Subject != gone {
		t.Errorf("a file that is not there: %+v", got)
	}
	empty := write("empty.pem", "not a certificate\n")
	if got := bundleOf(empty, ""); len(got) != 1 || got[0].OK {
		t.Errorf("a file with no certificate: %+v", got)
	}
	// Root reads any file, and on Windows a mode takes no read permission
	// away, so there the case cannot be made.
	if os.Getuid() != 0 && runtime.GOOS != "windows" {
		secret := write("secret.pem", testCertificate(t))
		if err := os.Chmod(secret, 0); err != nil {
			t.Fatal(err)
		}
		if got := bundleOf(secret, ""); len(got) != 1 || got[0].OK {
			t.Errorf("a file the user cannot read: %+v", got)
		}
	}
	// Both variables set: each path is checked.
	got := bundleOf(bundle, dir)
	if len(got) != 2 || !got[0].OK || !got[1].OK || got[1].Subject != dir {
		t.Errorf("a file and a directory: %+v", got)
	}
	if got := bundleOf("", filepath.Join(dir, "nowhere")); len(got) != 1 || got[0].OK {
		t.Errorf("a directory that is not there: %+v", got)
	}
}

// testCertificate is a self-signed certificate in PEM form.
func testCertificate(t *testing.T) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Now(), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}

func TestDoctorReportsTheMemoryLimitAndFailsOneDuckDBRefuses(t *testing.T) {
	t.Parallel()
	vars := tempDirOnly(t)
	vars[engine.EnvMemoryLimit] = "2GiB"
	result, err := doctor(t, vars, engine.DoctorRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if c := check(t, result, engine.CheckMemoryLimit, "engine"); !c.OK || !strings.Contains(c.Message, "2.0 GiB") || !strings.Contains(c.Message, engine.EnvMemoryLimit) {
		t.Errorf("memory_limit = %+v; want the 2.0 GiB that %s set", c, engine.EnvMemoryLimit)
	}

	vars[engine.EnvMemoryLimit] = "plenty"
	result, err = doctor(t, vars, engine.DoctorRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if c := check(t, result, engine.CheckMemoryLimit, "engine"); c.OK || !strings.Contains(c.Message, engine.EnvMemoryLimit) {
		t.Errorf("memory_limit = %+v; want a failure naming %s", c, engine.EnvMemoryLimit)
	}
}

// The free space of the temp directory is read from the disk it is on, on
// each platform: the Windows job runs this on a real Windows disk.
func TestDoctorReadsTheFreeSpaceOfTheTempDirectory(t *testing.T) {
	t.Parallel()
	spill := filepath.Join(t.TempDir(), "spill")
	result, err := doctor(t, map[string]string{engine.EnvTempDir: spill}, engine.DoctorRequest{})
	if err != nil {
		t.Fatal(err)
	}
	c := check(t, result, engine.CheckTempDir, spill)
	if !c.OK || !regexp.MustCompile(`^writable; [0-9.]+ (KiB|MiB|GiB|TiB) free$`).MatchString(c.Message) {
		t.Errorf("temp_dir = %+v; want it writable and its free space read", c)
	}
	t.Logf("temp_dir %s: %s", spill, c.Message)
}

// With no SCOOT_TEMP_DIR DuckDB spills to a fixed directory on Linux, whatever
// TMPDIR says, and to `scoot` under the user's temp directory on Windows.
func TestTheDefaultTempDirectoryIsThePlatforms(t *testing.T) {
	users := t.TempDir()
	want := "/tmp/scoot"
	t.Setenv("TMPDIR", users)
	if runtime.GOOS == "windows" {
		t.Setenv("TMP", users)
		want = users + `\scoot`
	}
	result, err := doctor(t, nil, engine.DoctorRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if c := check(t, result, engine.CheckTempDir, want); !c.OK {
		t.Errorf("temp_dir = %+v; want it writable", c)
	}
}

func TestDoctorFailsATempDirectoryThatCannotBeWrittenTo(t *testing.T) {
	t.Parallel()
	vars := tempDirOnly(t)
	// A file stands where the directory should be.
	blocked := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocked, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	vars[engine.EnvTempDir] = filepath.Join(blocked, "spill")
	result, err := doctor(t, vars, engine.DoctorRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if c := check(t, result, engine.CheckTempDir, vars[engine.EnvTempDir]); c.OK {
		t.Errorf("temp_dir = %+v; want a failure", c)
	}
	if result.Summary.Failed != 1 || result.Summary.Checks != 3 {
		t.Errorf("summary = %+v; want every other check run", result.Summary)
	}
}

func TestDoctorChecksAnOracleSource(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	o := testdb.NewOracle(t)
	wrong := strings.Replace(o.SourceFile(), "password: {env: "+testdb.EnvOraclePassword+"}", "password: {env: WRONG_PASSWORD}", 1)
	dir, vars := oracleProject(t, f, o, nil, map[string]string{"locked_out": wrong})
	vars[engine.EnvTempDir] = filepath.Join(t.TempDir(), "spill")
	vars["WRONG_PASSWORD"] = "not-the-password"

	result, err := doctor(t, vars, engine.DoctorRequest{ProjectDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if c := check(t, result, engine.CheckSourceConnects, "ora"); !c.OK {
		t.Errorf("source_connects of ora: %+v", c)
	}
	if c := check(t, result, engine.CheckSourceConnects, "locked_out"); c.OK || !strings.Contains(c.Message, "ORA-01017") {
		t.Errorf("source_connects of locked_out = %+v; want Oracle's refusal", c)
	}
	doc, _ := json.Marshal(result)
	if strings.Contains(string(doc), "not-the-password") {
		t.Errorf("the result holds a password's value:\n%s", doc)
	}
}

func TestDoctorCannotExamineAProjectItCannotRead(t *testing.T) {
	t.Parallel()
	vars := tempDirOnly(t)
	var engErr *engine.Error

	_, err := doctor(t, vars, engine.DoctorRequest{ProjectDir: t.TempDir()})
	if !errors.As(err, &engErr) || engErr.Code != engine.CodeNoProject {
		t.Errorf("an empty directory: %v; want no_project", err)
	}
	dir := writeProject(t, map[string]string{"scoot_project.yaml": projectFile})
	_, err = doctor(t, vars, engine.DoctorRequest{ProjectDir: dir, Environment: "nowhere"})
	if !errors.As(err, &engErr) || engErr.Code != engine.CodeUnknownEnvironment {
		t.Errorf("an unknown environment: %v; want unknown_environment", err)
	}
	dir = writeProject(t, map[string]string{"scoot_project.yaml": "name: [\n"})
	_, err = doctor(t, vars, engine.DoctorRequest{ProjectDir: dir})
	if !errors.As(err, &engErr) || engErr.Code != engine.CodeInvalidProject || len(engErr.Problems) == 0 {
		t.Errorf("an invalid project: %v; want invalid_project with its problems", err)
	}
}

func TestEveryOperationRefusesAMemoryLimitDuckDBCannotRead(t *testing.T) {
	t.Parallel()
	vars := tempDirOnly(t)
	vars[engine.EnvMemoryLimit] = "plenty"
	_, err := local.Versions(context.Background(), engine.Options{LookupEnv: env(vars)})
	if err == nil || !strings.Contains(err.Error(), engine.EnvMemoryLimit) {
		t.Errorf("start-up with %s=plenty: %v; want an error naming the variable", engine.EnvMemoryLimit, err)
	}
	vars[engine.EnvMemoryLimit] = "1GiB"
	if _, err := local.Versions(context.Background(), engine.Options{LookupEnv: env(vars)}); err != nil {
		t.Errorf("start-up with a limit of 1GiB: %v", err)
	}
}
