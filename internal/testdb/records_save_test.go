package testdb

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/sqltext"
)

// The variables that make TestSaveRecords save a release's records: the
// release's version, and the path of its published scoot.
const (
	envSaveRelease = "SCOOT_SAVE_RECORDS"
	envSaveBinary  = "SCOOT_SAVE_RECORDS_BINARY"
)

// savedLogin stands in the saved records for the login and the host name of
// whoever made them, which a run records.
const savedLogin = "loader@batch01"

// TestSaveRecords makes the saved records of a release: the release's own
// published scoot runs the project in testdata/records/<release>/project
// against a database of its own, and the database it leaves is written as a
// T-SQL script beside the project. `make save-records` downloads the release
// and runs it; docs/maintainers/releasing.md says when. In any other test run
// it skips itself.
//
// Nothing here is scoot's own code but the harness: today's engine has no
// part in what is saved.
func TestSaveRecords(t *testing.T) {
	release, bin := os.Getenv(envSaveRelease), os.Getenv(envSaveBinary)
	if release == "" {
		t.Skipf("saves a release's records: run `make save-records RELEASE=<version>`")
	}
	dir := filepath.Join(filepath.FromSlash(recordsDir), release)
	script := filepath.Join(dir, recordsScript)
	if _, err := os.Stat(script); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("%s is there already (%v): saved records are never edited or made again", script, err)
	}
	version, err := exec.Command(bin, "--version").Output()
	if err != nil {
		t.Fatalf("%s --version: %v", bin, err)
	}
	if first, _, _ := strings.Cut(string(version), "\n"); first != "scoot "+release {
		t.Fatalf("%s says it is %q, want scoot %s", bin, first, release)
	}
	program, err := os.ReadFile(bin)
	if err != nil {
		t.Fatal(err)
	}

	d := NewDatabase(t)
	scoot := scootAt{bin: bin, project: filepath.Join(dir, "project")}
	if isDir(filepath.Join(scoot.project, savedFiles)) {
		scoot.files = t.TempDir()
	}
	saveScenario(t, d, scoot)

	root := ""
	if scoot.files != "" {
		root = ", and " + filesPlaceholder + " for the root of\n-- the project's file source"
	}
	text := fmt.Sprintf(`-- What scoot %[1]s left in a database: its state schema, its targets and the
-- sources it read. Made by the published scoot %[1]s, by the scenario of
-- internal/testdb/records_save_test.go over the project beside this file.
-- Never edit it: SHA256SUMS holds its checksum.
--
-- %[2]s stands for the database's name%[4]s. The login and host in
-- _scoot.runs.invoked_by are made up.
--
-- SHA-256 of the scoot that ran: %[3]x

`, release, databasePlaceholder, sha256.Sum256(program), root) + dump(t, d, scoot.files)

	// What the script makes is what the release left.
	again := NewDatabase(t)
	again.restore(text, scoot.files)
	if got, want := dump(t, again, scoot.files), dump(t, d, scoot.files); got != want {
		t.Fatalf("the script does not make the database it was made from; it makes\n%s\nfrom\n%s", got, want)
	}
	if err := os.WriteFile(script, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	addChecksums(t, release)
	t.Logf("saved %s", script)
}

// scootAt is a published scoot and the project it runs. files is the root of
// the project's file source, a directory the scenario fills; it is empty
// where the project has none.
type scootAt struct{ bin, project, files string }

// command is a run of the project against a database, not started.
func (s scootAt) command(d *OwnDatabase, args ...string) (*exec.Cmd, *bytes.Buffer) {
	cmd := exec.Command(s.bin, append([]string{"run", "--project-dir", s.project}, args...)...)
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "SCOOT_") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	for name, value := range recordsEnv(d.name, s.files) {
		cmd.Env = append(cmd.Env, name+"="+value)
	}
	stderr := &bytes.Buffer{}
	cmd.Stderr = stderr
	return cmd, stderr
}

// saveScenario is what the saved records are the records of: two nights of a
// small shop's project, of which the second goes wrong. Every name in it is
// made up.
//
//  1. Every pipeline loads the first night's rows.
//  2. The second night's rows, under a run key: refunds fails, since its
//     source is missing, and shipments is left out.
//  3. A retry under the same key: payments is skipped and refunds fails again.
//  4. shipments, terminated once its load table is filled: interrupted.
//  5. shipments again, under the run key, killed at the same point: the run
//     stays running, with its load table.
//
// The sources hold only their latest night's rows, so a target loaded again
// from nothing would lack the first's.
//
// A release adds what it was the first to record, where its project has the
// pipeline, and the steps above are otherwise as they were. From 0.3.0:
//
//   - orders, a merge past a watermark, whose source keeps its rows. It
//     loads two orders in step 1 and, in step 2 under the run key, one that
//     changed and a new one.
//   - deliveries, an append over the data files of a local source, whose
//     folder gains a file a night: one in step 1 and one in step 2. The
//     files are those of the project's files directory, put under a root of
//     the scenario's own as their night comes.
//   - Between steps 3 and 4, a run of orders with --sweep under a key of
//     its own. Since step 2 the source has gained an order below the
//     watermark, moved the watermark column of another to below it, and
//     purged a third: the sweep loads the first two and counts the third.
//
// TestARunGoesOnFromTheRecordsOfEveryRelease (internal/engine/local) loads
// a third night's rows and knows these. A later release may add to the
// scenario; what that test checks of every release stays.
func saveScenario(t *testing.T, d *OwnDatabase, scoot scootAt) {
	const key = "nightly-2026-12-02"
	has := func(pipeline string) bool {
		_, err := os.Stat(filepath.Join(scoot.project, "pipelines", pipeline+".yaml"))
		return err == nil
	}
	merge, files := has("orders"), has("deliveries")
	// added is the outcome of the pipelines a later release added, as
	// recorded has them: by name they stand after customers.
	added := func(outcome string) string {
		out := ""
		if files {
			out += " deliveries=" + outcome
		}
		if merge {
			out += " orders=" + outcome
		}
		return out
	}
	// arrives puts a data file of the project under the file source's root,
	// with the modified time a restored one has.
	arrives := func(name string) {
		t.Helper()
		text, err := os.ReadFile(filepath.Join(scoot.project, savedFiles, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		into := filepath.Join(scoot.files, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(into), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(into, text, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(into, savedFilesModified, savedFilesModified); err != nil {
			t.Fatal(err)
		}
	}
	do := func(batches ...string) {
		t.Helper()
		for _, tsql := range batches {
			if _, err := d.Exec(context.Background(), tsql); err != nil {
				t.Fatalf("%s: %v", tsql, err)
			}
		}
	}
	run := func(exit int, args ...string) {
		t.Helper()
		cmd, stderr := scoot.command(d, args...)
		_ = cmd.Run()
		if got := cmd.ProcessState.ExitCode(); got != exit {
			t.Fatalf("scoot run %v: exit %d, want %d\n%s", args, got, exit, stderr)
		}
	}
	// recorded checks the latest run's row and those of its pipeline runs.
	recorded := func(want string) {
		t.Helper()
		rows, err := d.Query(context.Background(), `SELECT r.outcome, pr.pipeline, pr.outcome
FROM _scoot.runs r JOIN _scoot.pipeline_runs pr ON pr.run_id = r.run_id
WHERE r.run_id = (SELECT TOP 1 run_id FROM _scoot.runs ORDER BY started_at DESC) ORDER BY pr.pipeline`)
		if err != nil || len(rows) == 0 {
			t.Fatalf("the latest run: %v, %v", rows, err)
		}
		got := mssql.String(rows[0][0]) + ":"
		for _, row := range rows {
			got += " " + mssql.String(row[1]) + "=" + mssql.String(row[2])
		}
		if got != want {
			t.Fatalf("the latest run is recorded as\n%s, want\n%s", got, want)
		}
	}
	// left checks one value of what the runs so far left.
	left := func(what, tsql, want string) {
		t.Helper()
		rows, err := d.Query(context.Background(), tsql)
		if err != nil || len(rows) != 1 {
			t.Fatalf("%s: %v, %v", what, rows, err)
		}
		if got := mssql.String(rows[0][0]); got != want {
			t.Fatalf("%s: %s, want %s", what, got, want)
		}
	}

	do("CREATE SCHEMA shop",
		"CREATE TABLE shop.customers (customer_id int NOT NULL, name nvarchar(60) NOT NULL, country nchar(2) NOT NULL)",
		"CREATE TABLE shop.payments (payment_id bigint NOT NULL, amount decimal(10,2) NOT NULL, paid_at datetime2(0) NULL)",
		"CREATE TABLE shop.refunds (refund_id int NOT NULL, reason nvarchar(40) NULL)",
		"CREATE TABLE shop.shipments (shipment_id int NOT NULL, carrier nvarchar(20) NOT NULL)",
		"CREATE TABLE shop.stock_levels (stock_date date NOT NULL, item nvarchar(20) NOT NULL, on_hand int NOT NULL)",
		"INSERT INTO shop.customers VALUES (1, N'Zoë Marsh', N'NZ'), (2, N'Ben O''Hara', N'NZ')",
		"INSERT INTO shop.payments VALUES (1, 10.50, '2026-12-01T09:00:00'), (2, 20.00, NULL)",
		"INSERT INTO shop.refunds VALUES (1, N'damaged')",
		"INSERT INTO shop.shipments VALUES (1, N'north'), (2, N'south')",
		"INSERT INTO shop.stock_levels VALUES ('2026-11-30', N'lamp', 9), ('2026-12-01', N'lamp', 8)")
	if merge {
		do("CREATE TABLE shop.orders (order_id int NOT NULL, status nvarchar(20) NOT NULL, changed_at datetime2(3) NOT NULL)",
			"INSERT INTO shop.orders VALUES (1, N'new', '2026-12-01T08:00:00'), (2, N'new', '2026-12-01T09:30:00.250')")
	}
	if files {
		arrives("in/deliveries-2026-12-01.csv")
	}
	run(0)
	recorded("succeeded: customers=succeeded" + added("succeeded") + " payments=succeeded refunds=succeeded shipments=succeeded stock_levels=succeeded")

	// A new column is a definition change, and its collation is the target's
	// too.
	do("ALTER TABLE shop.customers ADD region varchar(20) COLLATE Latin1_General_100_CI_AI NULL",
		"UPDATE shop.customers SET region = 'Waikato' WHERE customer_id = 1",
		"INSERT INTO shop.customers VALUES (3, N'Ana Silva', N'AU', 'Tasmania')",
		"DELETE FROM shop.payments; INSERT INTO shop.payments VALUES (3, 30.25, '2026-12-02T10:30:00'), (4, 40.00, '2026-12-02T11:45:00')",
		"DELETE FROM shop.refunds; INSERT INTO shop.refunds VALUES (2, N'late'), (3, N'wrong item')",
		"DELETE FROM shop.shipments; INSERT INTO shop.shipments VALUES (3, N'north'), (4, N'east')",
		"DELETE FROM shop.stock_levels; INSERT INTO shop.stock_levels VALUES ('2026-12-01', N'lamp', 7), ('2026-12-01', N'desk', 4), ('2026-12-02', N'lamp', 5)",
		"EXEC sp_rename 'shop.refunds', 'refunds_away'")
	if merge {
		do("UPDATE shop.orders SET status = N'paid', changed_at = '2026-12-02T10:00:00' WHERE order_id = 2",
			"INSERT INTO shop.orders VALUES (3, N'new', '2026-12-02T11:15:00.500')")
	}
	if files {
		arrives("in/deliveries-2026-12-02.csv")
	}
	run(1, "--run-key", key, "--exclude", "shipments")
	recorded("failed: customers=succeeded" + added("succeeded") + " payments=succeeded refunds=failed stock_levels=succeeded")
	run(1, "--run-key", key, "--select", "payments", "refunds")
	recorded("failed: payments=skipped refunds=failed")
	do("EXEC sp_rename 'shop.refunds_away', 'refunds'")
	if files {
		left("the list of loaded files", `SELECT STRING_AGG(CONCAT(file_name COLLATE DATABASE_DEFAULT, N' ', rows_loaded), N', ') WITHIN GROUP (ORDER BY file_name) FROM _scoot.loaded_files`,
			"in/deliveries-2026-12-01.csv 2, in/deliveries-2026-12-02.csv 1")
	}

	if merge {
		// What no ordinary run reads: an order that arrives below the
		// watermark, one whose watermark column moves to below it, and one
		// the source purges.
		do("INSERT INTO shop.orders VALUES (4, N'new', '2026-12-01T12:00:00')",
			"UPDATE shop.orders SET status = N'cancelled', changed_at = '2026-12-01T20:00:00' WHERE order_id = 1",
			"DELETE FROM shop.orders WHERE order_id = 2")
		run(0, "--sweep", "--run-key", "sweep-2026-12-02", "--select", "orders")
		recorded("succeeded: orders=succeeded")
		left("the sweep", `SELECT TOP 1 CONCAT(sweep_missing, N' missing, ', sweep_different, N' different, ', sweep_not_at_source, N' no longer at the source, read from ', read_from, N' for ', read_reason)
FROM _scoot.pipeline_runs WHERE pipeline = N'orders' ORDER BY started_at DESC`,
			"1 missing, 1 different, 1 no longer at the source, read from 2026-12-02 11:15:00.500000 for record")
		left("mart.orders", "SELECT STRING_AGG(CONCAT(order_id, N':', status), N' ') WITHIN GROUP (ORDER BY order_id) FROM mart.orders",
			"1:cancelled 2:paid 3:new 4:new")
	}

	stopped(t, d, scoot, "mart.shipments", syscall.SIGTERM, "--select", "shipments")
	recorded("interrupted: shipments=interrupted")
	stopped(t, d, scoot, "mart.shipments", syscall.SIGKILL, "--run-key", key, "--select", "shipments")
	recorded("running: shipments=running")
}

// stopped runs scoot and signals it while it waits to change the target: its
// load table is filled, and nothing of the target has changed. Another
// session reads the target meanwhile, which is what it waits for.
func stopped(t *testing.T, d *OwnDatabase, scoot scootAt, target string, signal syscall.Signal, args ...string) {
	t.Helper()
	ctx := context.Background()
	reader, err := d.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Rollback()
	rows, err := reader.Query(ctx, "SELECT @@SPID, (SELECT COUNT(*) FROM "+target+" WITH (TABLOCK, HOLDLOCK))")
	if err != nil {
		t.Fatal(err)
	}
	waiting := fmt.Sprintf("SELECT COUNT(*) FROM sys.dm_exec_requests WHERE blocking_session_id = %d", mssql.Int(rows[0][0]))

	cmd, stderr := scoot.command(d, args...)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(exited)
	}()
	until := func(what, tsql string) {
		t.Helper()
		for deadline := time.Now().Add(time.Minute); ; time.Sleep(50 * time.Millisecond) {
			rows, err := d.Query(ctx, tsql)
			if err == nil && mssql.Int(rows[0][0]) == 1 {
				return
			}
			if err != nil || time.Now().After(deadline) {
				_ = cmd.Process.Kill()
				<-exited
				t.Fatalf("waiting until %s: %v\n%s", what, err, stderr)
			}
		}
	}
	until("the run waits for the target", waiting)
	if err := cmd.Process.Signal(signal); err != nil {
		t.Fatal(err)
	}
	<-exited
	reader.Rollback()
	// The server has let go of a killed run once its run lock is free.
	until("the run's lock is free", `SELECT APPLOCK_TEST(N'public', N'scoot:run:' + (SELECT TOP 1 run_id FROM _scoot.runs ORDER BY started_at DESC), N'Exclusive', N'Session')`)
}

// dump writes the database as the T-SQL script that makes it: its schemas,
// and each table with its keys, its defaults, its indexes and its rows. It fails on
// anything it cannot write, so a later release's records are never saved in
// part.
//
// files is the root of the project's file source, which the script names by
// a placeholder; it is empty where the project has none.
func dump(t *testing.T, d *OwnDatabase, files string) string {
	t.Helper()
	query := func(tsql string) [][]any {
		t.Helper()
		rows, err := d.Query(context.Background(), tsql)
		if err != nil {
			t.Fatalf("%s: %v", tsql, err)
		}
		return rows
	}
	for _, row := range query(`SELECT CONCAT(type_desc COLLATE DATABASE_DEFAULT, ' ', OBJECT_SCHEMA_NAME(object_id), '.', name) FROM sys.objects WHERE is_ms_shipped = 0 AND type NOT IN ('U', 'PK', 'UQ', 'D')
UNION ALL SELECT CONCAT('IDENTITY OR COMPUTED COLUMN ', OBJECT_NAME(object_id), '.', name) FROM sys.columns WHERE (is_identity = 1 OR is_computed = 1) AND OBJECTPROPERTY(object_id, 'IsUserTable') = 1
UNION ALL SELECT CONCAT(type_desc COLLATE DATABASE_DEFAULT, ' INDEX ', OBJECT_NAME(object_id), '.', name) FROM sys.indexes WHERE type > 2 AND OBJECTPROPERTY(object_id, 'IsUserTable') = 1`) {
		t.Fatalf("the script cannot hold a %s: teach dump to write it", mssql.String(row[0]))
	}

	var batches []string
	schema := ""
	for _, table := range query("SELECT s.name, t.name, t.object_id FROM sys.tables t JOIN sys.schemas s ON s.schema_id = t.schema_id ORDER BY s.name, t.name") {
		if s := mssql.String(table[0]); s != schema {
			schema = s
			if s != "dbo" {
				batches = append(batches, "CREATE SCHEMA "+sqltext.Bracket(s))
			}
		}
		name := sqltext.Bracket(mssql.String(table[0])) + "." + sqltext.Bracket(mssql.String(table[1]))
		id := mssql.Int(table[2])

		var lines, columns, values []string
		var bare []bool
		for _, c := range query(fmt.Sprintf(`SELECT c.name, TYPE_NAME(c.user_type_id), c.max_length, c.precision, c.scale, c.is_nullable,
	CASE WHEN c.collation_name <> CONVERT(sysname, DATABASEPROPERTYEX(DB_NAME(), 'Collation')) THEN c.collation_name END,
	dc.name, dc.definition
FROM sys.columns c LEFT JOIN sys.default_constraints dc ON dc.parent_object_id = c.object_id AND dc.parent_column_id = c.column_id
WHERE c.object_id = %d ORDER BY c.column_id`, id)) {
			column := sqltext.Bracket(mssql.String(c[0]))
			columns = append(columns, column)
			typ, value, number := written(t, name+"."+column, column, mssql.String(c[1]), mssql.Int(c[2]), mssql.Int(c[3]), mssql.Int(c[4]))
			values, bare = append(values, value), append(bare, number)
			if !mssql.Null(c[6]) {
				typ += " COLLATE " + mssql.String(c[6])
			}
			if !mssql.Bool(c[5]) {
				typ += " NOT"
			}
			typ += " NULL"
			// A default under its own name, as the server holds its text.
			if !mssql.Null(c[7]) {
				typ += " CONSTRAINT " + sqltext.Bracket(mssql.String(c[7])) + " DEFAULT " + mssql.String(c[8])
			}
			lines = append(lines, column+" "+typ)
		}

		var indexes []string
		for _, i := range query(fmt.Sprintf("SELECT index_id, name, type_desc, is_unique, is_primary_key, is_unique_constraint, filter_definition FROM sys.indexes WHERE object_id = %d AND type > 0 ORDER BY index_id", id)) {
			var keys, included []string
			for _, c := range query(fmt.Sprintf(`SELECT c.name, ic.is_descending_key, ic.is_included_column FROM sys.index_columns ic
JOIN sys.columns c ON c.object_id = ic.object_id AND c.column_id = ic.column_id
WHERE ic.object_id = %d AND ic.index_id = %d ORDER BY ic.key_ordinal, ic.index_column_id`, id, mssql.Int(i[0]))) {
				column := sqltext.Bracket(mssql.String(c[0]))
				switch {
				case mssql.Bool(c[2]):
					included = append(included, column)
				case mssql.Bool(c[1]):
					keys = append(keys, column+" DESC")
				default:
					keys = append(keys, column)
				}
			}
			index, kind, on := sqltext.Bracket(mssql.String(i[1])), mssql.String(i[2]), "("+strings.Join(keys, ", ")+")"
			switch {
			case mssql.Bool(i[4]):
				lines = append(lines, "CONSTRAINT "+index+" PRIMARY KEY "+kind+" "+on)
			case mssql.Bool(i[5]):
				lines = append(lines, "CONSTRAINT "+index+" UNIQUE "+kind+" "+on)
			default:
				if mssql.Bool(i[3]) {
					kind = "UNIQUE " + kind
				}
				if len(included) > 0 {
					on += " INCLUDE (" + strings.Join(included, ", ") + ")"
				}
				if !mssql.Null(i[6]) {
					on += " WHERE " + mssql.String(i[6])
				}
				indexes = append(indexes, "CREATE "+kind+" INDEX "+index+" ON "+name+" "+on)
			}
		}
		batches = append(batches, "CREATE TABLE "+name+" (\n\t"+strings.Join(lines, ",\n\t")+"\n)")
		batches = append(batches, indexes...)

		var rows []string
		for _, row := range query("SELECT " + strings.Join(values, ", ") + " FROM " + name + " ORDER BY " + strings.Join(columns, ", ")) {
			var literals []string
			for i, v := range row {
				switch {
				case mssql.Null(v):
					literals = append(literals, "NULL")
				case bare[i]:
					literals = append(literals, mssql.String(v))
				default:
					literals = append(literals, sqltext.NString(mssql.String(v)))
				}
			}
			rows = append(rows, "\t("+strings.Join(literals, ", ")+")")
		}
		if len(rows) > 0 {
			batches = append(batches, "INSERT INTO "+name+" ("+strings.Join(columns, ", ")+") VALUES\n"+strings.Join(rows, ",\n"))
		}
	}
	return madeUp(t, d, strings.Join(batches, batchEnd)+batchEnd, files)
}

// madeUp is a script with a placeholder or a made-up value for what differs
// between databases and between machines. It fails on a script that still
// holds something of this machine.
func madeUp(t *testing.T, d *OwnDatabase, text, files string) string {
	t.Helper()
	// The name of a test's database is found nowhere by chance.
	text = strings.ReplaceAll(text, d.name, databasePlaceholder)
	if files != "" {
		text = strings.ReplaceAll(text, inDocument(files), filesPlaceholder)
	}
	logins, err := d.Query(context.Background(), "SELECT DISTINCT invoked_by FROM _scoot.runs")
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range logins {
		text = strings.ReplaceAll(text, sqltext.NString(mssql.String(row[0])), sqltext.NString(savedLogin))
	}
	if host, err := os.Hostname(); err != nil || strings.Contains(strings.ToLower(text), strings.ToLower(host)) {
		t.Fatalf("the script holds this machine's name (%v)", err)
	}
	// Nor does a path of it stand in a record: a file source's root is the
	// one path a run records, and has its placeholder.
	home, _ := os.UserHomeDir()
	work, _ := os.Getwd()
	for _, dir := range []string{home, work, os.TempDir(), files} {
		if dir != "" && dir != "/" && strings.Contains(text, dir) {
			t.Fatalf("the script holds a path of this machine, under %s", dir)
		}
	}
	if strings.Contains(text, DatabasePrefix) || strings.ContainsFunc(text, func(r rune) bool { return r < ' ' && r != '\n' && r != '\t' }) {
		t.Fatal("the script holds the name of a test's database, or a control character")
	}
	return text
}

// What the state schema has held since v0.1.0 goes through the script whole: a
// default under its own name, a float to its last digit, and the root of a
// file source, which the script names by a placeholder and a restore gives
// the directory the test's own files are in.
func TestTheScriptHoldsADefaultAFloatAndTheRootOfAFileSource(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d, root := NewDatabase(t), t.TempDir()
	for _, tsql := range []string{
		"CREATE SCHEMA _scoot",
		"CREATE TABLE _scoot.runs (run_id int NOT NULL, invoked_by nvarchar(300) NOT NULL, sweep bit NOT NULL CONSTRAINT df_made_up_sweep DEFAULT 0)",
		"INSERT INTO _scoot.runs (run_id, invoked_by) VALUES (1, N'someone@somewhere')",
		"CREATE TABLE _scoot.late (pipeline nvarchar(64) NOT NULL, furthest_late float NULL)",
		"INSERT INTO _scoot.late VALUES (N'a', 86400.123), (N'b', 0.1), (N'c', NULL), (N'd', -1e-7 / 3), (N'e', 1.7976931348623157e308)",
		"CREATE TABLE _scoot.load_state (target nvarchar(400) NOT NULL, document nvarchar(max) NOT NULL)",
		`INSERT INTO _scoot.load_state VALUES (N'a', N'{"kind":"local","host":"","root":"` + inDocument(root) + `"}')`,
	} {
		if _, err := d.Exec(ctx, tsql); err != nil {
			t.Fatalf("%s: %v", tsql, err)
		}
	}
	text := dump(t, d, root)
	for _, want := range []string{
		"[sweep] bit NOT NULL CONSTRAINT [df_made_up_sweep] DEFAULT ((0))",
		"[furthest_late] float(53) NULL",
		`"root":"` + filesPlaceholder + `"`,
		sqltext.NString(savedLogin),
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the script lacks %s:\n%s", want, text)
		}
	}
	if strings.Contains(text, root) || strings.Contains(text, "someone@somewhere") {
		t.Errorf("the script holds the root or the login it was made with:\n%s", text)
	}

	again, moved := NewDatabase(t), t.TempDir()
	again.restore(text, moved)
	if got := dump(t, again, moved); got != text {
		t.Errorf("the script makes another database than it was made from; it makes\n%s\nfrom\n%s", got, text)
	}
	one := func(of *OwnDatabase, tsql string) string {
		t.Helper()
		rows, err := of.Query(ctx, tsql)
		if err != nil || len(rows) != 1 {
			t.Fatalf("%s: %v, %v", tsql, rows, err)
		}
		return mssql.String(rows[0][0])
	}
	// The default is the column's, under its name, and still fills a row.
	if _, err := again.Exec(ctx, "INSERT INTO _scoot.runs (run_id, invoked_by) VALUES (2, N'x')"); err != nil {
		t.Fatal(err)
	}
	if got := one(again, `SELECT CONCAT(dc.name, N' on ', c.name, N' gives ', (SELECT sweep FROM _scoot.runs WHERE run_id = 2))
FROM sys.default_constraints dc JOIN sys.columns c ON c.object_id = dc.parent_object_id AND c.column_id = dc.parent_column_id
WHERE dc.parent_object_id = OBJECT_ID(N'_scoot.runs')`); got != "df_made_up_sweep on sweep gives 0" {
		t.Errorf("the restored default: %s", got)
	}
	// Each float has the bytes it had.
	const floats = "SELECT STRING_AGG(CONCAT(pipeline, N'=', CONVERT(nvarchar(20), CONVERT(varbinary(8), furthest_late), 2)), N' ') WITHIN GROUP (ORDER BY pipeline) FROM _scoot.late"
	if got, want := one(again, floats), one(d, floats); got != want {
		t.Errorf("the restored floats are %s, want %s", got, want)
	}
	if got, want := one(again, "SELECT document FROM _scoot.load_state"), `{"kind":"local","host":"","root":"`+inDocument(moved)+`"}`; got != want {
		t.Errorf("the restored record names the root as %s, want %s", got, want)
	}
}

// written is a column's type as a table's definition has it, the expression
// that reads a value of it as text, and whether that text is a number, which
// needs no quotes. SQL Server takes the text back as the column's type.
func written(t *testing.T, where, column, typ string, length, precision, scale int64) (definition, value string, number bool) {
	t.Helper()
	// Style 126 is ISO 8601 for a date or a time, and nothing to the others.
	value = "CONVERT(nvarchar(max), " + column + ", 126)"
	switch typ {
	case "bit", "tinyint", "smallint", "int", "bigint":
		return typ, value, true
	case "decimal", "numeric":
		return fmt.Sprintf("%s(%d,%d)", typ, precision, scale), value, true
	case "float":
		// Style 3 writes every digit of a float, so that it reads back as
		// the same one.
		return fmt.Sprintf("%s(%d)", typ, precision), "CONVERT(nvarchar(30), " + column + ", 3)", true
	case "date":
		return typ, value, false
	case "datetime2":
		return fmt.Sprintf("%s(%d)", typ, scale), value, false
	case "nchar", "nvarchar", "char", "varchar":
		if length < 0 {
			return typ + "(max)", value, false
		}
		if typ[0] == 'n' {
			length /= 2
		}
		return fmt.Sprintf("%s(%d)", typ, length), value, false
	}
	t.Fatalf("the script cannot hold %s, a %s: teach dump to write it", where, typ)
	return "", "", false
}

// checksumsFile holds the checksum of every saved file, as sha256sum writes
// them.
const checksumsFile = "SHA256SUMS"

// addChecksums adds the checksums of a release's files to SHA256SUMS.
func addChecksums(t *testing.T, release string) {
	t.Helper()
	sums, err := checksums(os.DirFS(filepath.FromSlash(recordsDir)), release)
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(filepath.Join(filepath.FromSlash(recordsDir), checksumsFile), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(strings.Join(sums, "\n") + "\n"); err != nil {
		t.Fatal(err)
	}
}

// checksums is a line of SHA256SUMS for each file under a directory of the
// saved records, in the order of their names.
func checksums(records fs.FS, dir string) ([]string, error) {
	var sums []string
	err := fs.WalkDir(records, dir, func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || name == checksumsFile {
			return err
		}
		text, err := fs.ReadFile(records, name)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(text)
		sums = append(sums, hex.EncodeToString(sum[:])+"  "+name)
		return nil
	})
	return sums, err
}

// A saved file is never edited, added to a release or taken away: it is what
// a released engine left, and every later engine loads on from it. A new
// release adds a directory and its lines to SHA256SUMS (`make save-records`).
func TestSavedRecordsAreAsTheyWereSaved(t *testing.T) {
	t.Parallel()
	listed, err := savedRecords.ReadFile(path.Join(recordsDir, checksumsFile))
	if err != nil {
		t.Fatal(err)
	}
	records, err := fs.Sub(savedRecords, recordsDir)
	if err != nil {
		t.Fatal(err)
	}
	found, err := checksums(records, ".")
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Split(strings.TrimSuffix(string(listed), "\n"), "\n")
	for _, sum := range want {
		if !slices.Contains(found, sum) {
			t.Errorf("a saved file was edited or removed: no file has the checksum\n%s", sum)
		}
	}
	for _, sum := range found {
		if !slices.Contains(want, sum) {
			t.Errorf("a saved file was edited or added: %s does not list\n%s", checksumsFile, sum)
		}
	}
	if len(SavedReleases()) == 0 {
		t.Error("no release's records are saved")
	}
}
