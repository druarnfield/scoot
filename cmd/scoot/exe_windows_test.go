package main_test

// scoot.exe on Windows (Go drivers spec #209, change 7): the built program run
// as a process against the SQL Server of SCOOT_TEST_MSSQL_*. The Windows job
// builds it, installs the server (scripts/windows-runner/setup.ps1) and names
// the program in SCOOT_EXE; without that these are skipped.

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	mssqldb "github.com/microsoft/go-mssqldb"
	"github.com/microsoft/go-mssqldb/msdsn"
	"golang.org/x/sys/windows"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

const (
	envExe = "SCOOT_EXE"
	// envCA names the PEM file of the private CA that signed the server's
	// certificate, which is for the host `localhost`.
	envCA = "SCOOT_TEST_MSSQL_CA"
	// envConsole makes this test binary a console of its own: see init.
	envConsole = "SCOOT_TEST_CONSOLE"
)

// exe is the path of scoot.exe. Where one is named the server must be too: a
// job that lost it would otherwise pass with every test skipped.
func exe(t *testing.T) string {
	t.Helper()
	path := os.Getenv(envExe)
	if path == "" {
		t.Skipf("%s is not set; the Windows job builds scoot.exe and sets it", envExe)
	}
	if _, have := testdb.MSSQL(""); !have {
		t.Fatalf("%s is set and %s is not", envExe, testdb.EnvMSSQLPassword)
	}
	return path
}

// exeEnv is the environment of a scoot process: this one's without its own
// SCOOT_ and SSL_CERT_ variables, and the given ones.
func exeEnv(vars map[string]string) []string {
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "SCOOT_") && !strings.HasPrefix(kv, "SSL_CERT_") {
			env = append(env, kv)
		}
	}
	for name, value := range vars {
		env = append(env, name+"="+value)
	}
	return env
}

// runExe runs scoot.exe in a project's directory.
func runExe(t *testing.T, dir string, vars map[string]string, args ...string) result {
	t.Helper()
	var stdout, stderr bytes.Buffer
	cmd := exec.Command(exe(t), args...)
	cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = dir, exeEnv(vars), &stdout, &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatalf("scoot.exe: %v", err)
	}
	return result{cmd.ProcessState.ExitCode(), stdout.String(), stderr.String()}
}

// with is the variables and more of them.
func with(vars map[string]string, name, value string) map[string]string {
	out := maps.Clone(vars)
	out[name] = value
	return out
}

// The job says in SCOOT_IMAGE_VERSION what it stamped the program with.
func TestExeReportsItsVersion(t *testing.T) {
	exe(t)
	r := runExe(t, t.TempDir(), nil, "--version")
	if want := versionText(imageVersion()); r.code != 0 || r.stdout != want {
		t.Errorf("exit %d, stdout %q, stderr %q; want stdout %q", r.code, r.stdout, r.stderr, want)
	}
}

// What SCOOT_MEMORY_LIMIT's default means on Windows, as docs/reference/variables.md
// says: about 78% of the installed memory, not 80%. The figures fit DuckDB
// taking 80% of the installed KiB counted as 1,000 bytes each: 12.5 GiB of 16.
func TestExeTakesAbout78PercentOfTheInstalledMemory(t *testing.T) {
	exe(t)
	var installed uint64 // in KiB
	if ok, _, err := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetPhysicallyInstalledSystemMemory").Call(uintptr(unsafe.Pointer(&installed))); ok == 0 {
		t.Fatal(err)
	}
	r := runExe(t, t.TempDir(), nil, "doctor", "--format", "json")
	for _, c := range doctorDocument(t, r).Checks {
		if c.Check != engine.CheckMemoryLimit {
			continue
		}
		t.Logf("%d KiB installed; doctor: %s", installed, c.Message)
		var limit float64
		if _, err := fmt.Sscanf(c.Message, "the DuckDB memory limit is %f GiB", &limit); err != nil {
			t.Fatalf("%q: %v", c.Message, err)
		}
		if share := limit * (1 << 20) / float64(installed); share < 0.77 || share > 0.79 {
			t.Errorf("the limit is %.3f of the installed memory, want about 0.78", share)
		}
		return
	}
	t.Errorf("doctor checked no memory limit:\n%s%s", r.stdout, r.stderr)
}

func TestExeRunsAPipelineFromSQLServerToSQLServer(t *testing.T) {
	exe(t)
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, name nvarchar(20) NULL, amount decimal(18,4) NULL, at datetime2(6) NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1, N'één', 12.3400, '2024-02-29T23:59:59.123456'), (2, NULL, NULL, NULL)")
	dir := imageProject(t, f, map[string]string{
		"orders": "source: src\ntable: " + f.Table("src") + "\ntarget: " + f.Table("orders") + "\nstrategy: append\n",
	})
	// No SCOOT_TEMP_DIR: DuckDB spills to `scoot` under the user's temp
	// directory.
	temp := t.TempDir()
	vars := with(f.Env(), "TMP", temp)

	r := runExe(t, dir, vars, "doctor", "--format", "json")
	if r.code != 0 {
		t.Fatalf("doctor: exit %d, want 0:\n%s%s", r.code, r.stdout, r.stderr)
	}
	want := "temp_dir " + filepath.Join(temp, "scoot") + " ok"
	if got := strings.Join(reported(doctorDocument(t, r)), "\n"); !strings.Contains(got, want) {
		t.Errorf("doctor's checks do not hold %q:\n%s", want, got)
	}

	if r := runExe(t, dir, vars, "plan"); r.code != 0 || !strings.Contains(r.stdout, "Plan: 1 would run, 0 blocked") {
		t.Fatalf("plan: exit %d, want 0:\n%s%s", r.code, r.stdout, r.stderr)
	}

	// The first run makes the target and the second adds to it.
	for run := 1; run <= 2; run++ {
		r := runExe(t, dir, vars, "run")
		if r.code != 0 {
			t.Fatalf("run %d: exit %d, want 0:\n%s", run, r.code, r.stderr)
		}
		lines := logLines(t, r)
		if closing := lines[len(lines)-1]; !strings.HasSuffix(closing[2], ": 1 succeeded") {
			t.Errorf("run %d: closing line: %v", run, closing)
		}
	}
	rows := f.Query("SELECT id, name, CONVERT(varchar(40), amount) AS amount, CONVERT(varchar(40), at, 126) AS at FROM " + f.Table("orders") + " ORDER BY id")
	var got []string
	for _, row := range rows {
		cells := []string{fmt.Sprint(mssql.Int(row[0]))}
		for _, cell := range row[1:] {
			if mssql.Null(cell) {
				cells = append(cells, "NULL")
			} else {
				cells = append(cells, mssql.String(cell))
			}
		}
		got = append(got, strings.Join(cells, " "))
	}
	first, second := "1 één 12.3400 2024-02-29T23:59:59.123456", "2 NULL NULL NULL"
	if want := []string{first, first, second, second}; strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("the target holds\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// loading is a run of 2,000,000 rows whose load has begun.
type loading struct {
	f   *testdb.Fixture
	dir string
	// cmd is the process started, and exited its end.
	cmd            *exec.Cmd
	exited         chan error
	stdout, stderr *bytes.Buffer
}

// startLoading loads 1,000 rows, then starts the run that a test ends, with
// the command that start makes for a project's directory and variables.
func startLoading(t *testing.T, start func(dir string, vars map[string]string) *exec.Cmd) *loading {
	t.Helper()
	f := testdb.New(t)
	l := &loading{f: f, dir: growingSource(t, f), exited: make(chan error, 1), stdout: &bytes.Buffer{}, stderr: &bytes.Buffer{}}
	if r := runExe(t, l.dir, f.Env(), "run"); r.code != 0 {
		t.Fatalf("the first run: exit %d\n%s", r.code, r.stderr)
	}
	f.Exec("UPDATE " + f.Table("scale") + " SET n = 2000")
	l.cmd = start(l.dir, f.Env())
	l.cmd.Stdout, l.cmd.Stderr = l.stdout, l.stderr
	if err := l.cmd.Start(); err != nil {
		t.Fatalf("start the run: %v", err)
	}
	go func() { l.exited <- l.cmd.Wait() }()
	t.Cleanup(func() { _ = l.cmd.Process.Kill() })
	untilItsLoadBegins(t, f, l.exited, l.stderr, func() { _ = l.cmd.Process.Kill() })
	return l
}

// ended waits for the run to end, and returns how it did and how long it took.
func (l *loading) ended(t *testing.T) (result, time.Duration) {
	t.Helper()
	from := time.Now()
	select {
	case <-l.exited:
	case <-time.After(time.Minute):
		t.Fatal("the run did not end within a minute")
	}
	return result{l.cmd.ProcessState.ExitCode(), l.stdout.String(), l.stderr.String()}, time.Since(from)
}

// nextRunIsWhole checks that the ended run left the target as it was, then
// runs again and returns what that run printed: nothing is held, 1,000 rows
// are added, and no load table is left.
func (l *loading) nextRunIsWhole(t *testing.T) result {
	t.Helper()
	if n := count(t, l.f, "big_dst"); n != 1000 {
		t.Errorf("the target holds %d rows, want the first run's 1,000", n)
	}
	l.f.Exec("UPDATE " + l.f.Table("scale") + " SET n = 1")
	next := runExe(t, l.dir, l.f.Env(), "run")
	if next.code != 0 {
		t.Fatalf("the next run: exit %d\n%s", next.code, next.stderr)
	}
	if n := count(t, l.f, "big_dst"); n != 2000 {
		t.Errorf("the target holds %d rows after the next run, want 2,000", n)
	}
	if !mssql.Null(l.f.Query("SELECT OBJECT_ID(N'" + l.f.Table("scoot_load_big_dst") + "')")[0][0]) {
		t.Error("a load table is left after the next run")
	}
	return next
}

func TestExeStopsCleanlyOnCtrlCAndExits130(t *testing.T) {
	path := exe(t)
	var keyboard io.WriteCloser
	l := startLoading(t, func(dir string, vars map[string]string) *exec.Cmd {
		cmd := consoleOf(t, path, "run")
		cmd.Dir, cmd.Env = dir, append(exeEnv(vars), envConsole+"=1")
		var err error
		if keyboard, err = cmd.StdinPipe(); err != nil {
			t.Fatal(err)
		}
		return cmd
	})
	if _, err := io.WriteString(keyboard, ctrlC+"\n"); err != nil {
		t.Fatal(err)
	}
	r, took := l.ended(t)
	if r.code != 130 {
		t.Errorf("exit %d, want 130:\n%s", r.code, r.stderr)
	}
	// The bound of a stop is stopBound; the console's own end needs a moment.
	if took > stopBound+time.Second {
		t.Errorf("the run ended %s after Ctrl+C, want within %s", took, stopBound)
	}
	lines := logLines(t, r)
	if !strings.Contains(r.stderr, "received SIGINT: stopping") {
		t.Errorf("no line names the signal:\n%s", r.stderr)
	}
	if closing := lines[len(lines)-1]; !strings.Contains(closing[2], " interrupted in ") || !strings.HasSuffix(closing[2], ": 0 succeeded, 1 interrupted") {
		t.Errorf("closing line: %v", closing)
	}
	if run, pipelineRun := lastRun(t, l.f); run != "interrupted" || pipelineRun != "interrupted" {
		t.Errorf("the run is recorded as %s and its pipeline run as %s, want both interrupted", run, pipelineRun)
	}
	l.nextRunIsWhole(t)
}

// Task Manager ends a process with TerminateProcess, and so does Go's Kill.
func TestExeKilledIsADeadRunTheNextRunMarksInterrupted(t *testing.T) {
	path := exe(t)
	l := startLoading(t, func(dir string, vars map[string]string) *exec.Cmd {
		cmd := exec.Command(path, "run")
		cmd.Dir, cmd.Env = dir, exeEnv(vars)
		return cmd
	})
	if err := l.cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	l.ended(t)
	if run, pipelineRun := lastRun(t, l.f); run != "running" || pipelineRun != "running" {
		t.Errorf("the killed run is recorded as %s and its pipeline run as %s, want both still running", run, pipelineRun)
	}
	next := l.nextRunIsWhole(t)
	if !strings.Contains(next.stderr, "marked 1 earlier run and 1 pipeline run as interrupted") {
		t.Errorf("the next run does not say it marked the dead run:\n%s", next.stderr)
	}
}

func TestExeSaysAConnectionWasRefused(t *testing.T) {
	exe(t)
	f := testdb.New(t)
	dir := imageProject(t, f, map[string]string{
		"orders": "source: src\ntable: " + f.Table("src") + "\ntarget: " + f.Table("orders") + "\nstrategy: full\n",
	})
	// A port nothing listens on: one that was free a moment ago.
	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := free.Addr().String()
	_, port, _ := net.SplitHostPort(address)
	free.Close()

	r := runExe(t, dir, with(with(f.Env(), testdb.EnvMSSQLHost, "127.0.0.1"), testdb.EnvMSSQLPort, port), "run")
	message := wantExitTwo(t, r)
	t.Logf("the message: %s", message)
	for _, part := range []string{"environment_unreachable", "could not connect to the SQL Server at " + address + ": ", "actively refused it"} {
		if !strings.Contains(message, part) {
			t.Errorf("the message does not say %q: %s", part, message)
		}
	}
}

// privateCA is the PEM file of the CA that signed the server's certificate.
func privateCA(t *testing.T) string {
	t.Helper()
	exe(t)
	path := os.Getenv(envCA)
	if path == "" {
		t.Fatalf("%s is not set: scripts/windows-runner/setup.ps1 sets it", envCA)
	}
	return path
}

// Where a private CA goes on Windows: its certificate store, or the file or
// directory that SSL_CERT_FILE or SSL_CERT_DIR names, which is read in place
// of the store (Go 1.27 and later).
func TestExeFindsAPrivateCAInTheStoreOrThroughTheVariables(t *testing.T) {
	ca := privateCA(t)
	f := testdb.New(t)
	dir := imageProject(t, f, nil, map[string]string{
		"scoot_project.yaml": strings.Replace(f.ProjectFile(), "trust_server_certificate: true", "trust_server_certificate: false", 1),
	})
	connects := func(vars map[string]string) (bool, string) {
		t.Helper()
		for _, c := range doctorDocument(t, runExe(t, dir, vars, "doctor", "--format", "json")).Checks {
			if c.Check == engine.CheckEnvironmentConnects {
				return c.OK, c.Message
			}
		}
		t.Fatal("doctor did not check the environment's connection")
		return false, ""
	}
	accepted := func(what string, vars map[string]string) {
		t.Helper()
		if ok, message := connects(vars); !ok {
			t.Errorf("%s: %s; want it to connect", what, message)
		}
	}
	refused := func(what string, vars map[string]string) {
		t.Helper()
		if ok, message := connects(vars); ok || !strings.Contains(message, "certificate signed by unknown authority") {
			t.Errorf("%s: ok %t, %s; want an unknown authority", what, ok, message)
		}
	}
	others := testdb.TCPSFixture("ca.pem")

	refused("the CA given nowhere", f.Env())
	accepted("SSL_CERT_FILE names the CA", with(f.Env(), "SSL_CERT_FILE", ca))
	accepted("SSL_CERT_DIR names the CA's directory", with(f.Env(), "SSL_CERT_DIR", filepath.Dir(ca)))

	store := func(args ...string) error {
		out, err := exec.Command("certutil", args...).CombinedOutput()
		if err != nil {
			return fmt.Errorf("certutil %s: %w\n%s", strings.Join(args, " "), err, out)
		}
		return nil
	}
	if err := store("-addstore", "-f", "Root", ca); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store("-delstore", "Root", "scoot test CA"); err != nil {
			t.Error(err)
		}
	})
	accepted("the CA is in the certificate store", f.Env())
	refused("the CA is in the store and SSL_CERT_FILE names another", with(f.Env(), "SSL_CERT_FILE", others))
}

// strictly makes a project file or a source file of the fixture's ask for
// `encrypt: strict`, checked against the CA file ca, in place of trusting the
// certificate, which strict refuses.
func strictly(t *testing.T, path, ca string) {
	t.Helper()
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	const trust = "trust_server_certificate: true\n"
	before, after, found := strings.Cut(string(text), trust)
	if !found {
		t.Fatalf("%s does not trust the certificate:\n%s", path, text)
	}
	indent := before[strings.LastIndex(before, "\n")+1:]
	strict := "encrypt: strict\n" + indent + "certificate: '" + ca + "'\n"
	if err := os.WriteFile(path, []byte(before+strict+after), 0o644); err != nil {
		t.Fatal(err)
	}
}

// A run under `encrypt: strict` (TDS 8), set on the environment and on the
// source, against SQL Server 2022 on Windows: SQL Server on Linux refuses it
// (ADR 0017). While the run goes on, every connection the server has from
// that scoot.exe is watched: each is TDS 8, and there are at least four, the
// run's lock, the pipeline run's control transaction, the source and a load.
func TestExeRunsAPipelineUnderStrictEncryption(t *testing.T) {
	ca := privateCA(t)
	path := exe(t)
	f := testdb.New(t)
	dir := growingSource(t, f)
	strictly(t, filepath.Join(dir, "scoot_project.yaml"), ca)
	strictly(t, filepath.Join(dir, "sources", "src.yaml"), ca)
	// 500,000 rows: a load of several connections, long enough to be watched.
	f.Exec("UPDATE " + f.Table("scale") + " SET n = 500")

	var stdout, stderr bytes.Buffer
	cmd := exec.Command(path, "run")
	cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = dir, exeEnv(f.Env()), &stdout, &stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start the run: %v", err)
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	t.Cleanup(func() { _ = cmd.Process.Kill() })

	// seen is each connection's encrypt_option and protocol version, by its
	// connection_id, which no later connection takes as a session id can.
	seen := map[string]string{}
	watch := fmt.Sprintf(`SELECT CONVERT(varchar(36), c.connection_id), c.encrypt_option, CONVERT(varchar(10), CONVERT(varbinary(4), c.protocol_version), 1)
FROM sys.dm_exec_sessions s JOIN sys.dm_exec_connections c ON c.session_id = s.session_id
WHERE s.program_name = N'scoot' AND s.host_process_id = %d`, cmd.Process.Pid)
	deadline := time.Now().Add(3 * time.Minute)
	for running := true; running; {
		select {
		case err := <-exited:
			var exit *exec.ExitError
			if err != nil && !errors.As(err, &exit) {
				t.Fatalf("scoot.exe: %v", err)
			}
			running = false
		default:
			if time.Now().After(deadline) {
				_ = cmd.Process.Kill()
				t.Fatalf("the run did not end within 3 minutes:\n%s", stderr.String())
			}
			for _, row := range f.Query(watch) {
				seen[mssql.String(row[0])] = mssql.String(row[1]) + " " + mssql.String(row[2])
			}
			time.Sleep(10 * time.Millisecond)
		}
	}

	r := result{cmd.ProcessState.ExitCode(), stdout.String(), stderr.String()}
	if r.code != 0 {
		t.Fatalf("run: exit %d, want 0:\n%s", r.code, r.stderr)
	}
	lines := logLines(t, r)
	if closing := lines[len(lines)-1]; !strings.HasSuffix(closing[2], ": 1 succeeded") {
		t.Errorf("closing line: %v", closing)
	}
	if n := count(t, f, "big_dst"); n != 500_000 {
		t.Errorf("the target holds %d rows, want 500,000", n)
	}
	if len(seen) < 4 {
		t.Errorf("the server had %d connections from the run, want its lock, the control transaction, the source and a load", len(seen))
	}
	for connection, how := range seen {
		if how != "TRUE 0x08000000" {
			t.Errorf("connection %s: encrypt_option and protocol version %s; want TRUE and TDS 8, 0x08000000", connection, how)
		}
	}
	t.Logf("%d connections of the run, each TDS 8", len(seen))
}

// The driver scoot carries, with the settings strict means, connecting to
// SQL Server 2022 on Windows: the session is TDS 8 whatever scoot makes of
// the project's keys.
func TestTheDriverConnectsUnderStrictEncryption(t *testing.T) {
	ca := privateCA(t)
	testdb.New(t)
	cfg, _ := testdb.MSSQL("master")
	tls, err := msdsn.SetupTLS(ca, "", false, cfg.Host, "")
	if err != nil {
		t.Fatal(err)
	}
	db := sql.OpenDB(mssqldb.NewConnectorConfig(msdsn.Config{
		Host: cfg.Host, Port: uint64(cfg.Port), Database: cfg.Database, User: cfg.User, Password: cfg.Password,
		Encryption: msdsn.EncryptionStrict, TLSConfig: tls, Protocols: []string{"tcp"},
		DialTimeout: 15 * time.Second, Encoding: msdsn.EncodeParameters{Timezone: time.UTC},
	}))
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	var encrypted, protocol string
	if err := db.QueryRowContext(ctx, "SELECT encrypt_option, CONVERT(varchar(10), CONVERT(varbinary(4), protocol_version), 1) FROM sys.dm_exec_connections WHERE session_id = @@SPID").
		Scan(&encrypted, &protocol); err != nil {
		t.Fatal(err)
	}
	if encrypted != "TRUE" || protocol != "0x08000000" {
		t.Errorf("encrypt_option %s, protocol version %s; want TRUE and TDS 8, 0x08000000", encrypted, protocol)
	}
}

// ctrlC is the line that presses Ctrl+C in a console of consoleOf.
const ctrlC = "ctrl+c"

// consoleOf is the command that runs a program in a console of its own, not
// yet started. Ctrl+C goes to every process of a console, so it cannot be
// pressed in the one the tests share with the job that runs them. Its
// environment needs envConsole; the exit code and the output are the
// program's.
func consoleOf(t *testing.T, program string, args ...string) *exec.Cmd {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(self, append([]string{program}, args...)...)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_CONSOLE}
	return cmd
}

// The far side of consoleOf. It is an init, so that neither the tests nor
// their TestMain, which reads the databases and handles Ctrl+C, start in it.
func init() {
	if os.Getenv(envConsole) == "" {
		return
	}
	code, err := console(os.Args[1], os.Args[2:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "the test's console: %v\n", err)
		code = 99
	}
	os.Exit(code)
}

// console runs a program in this process's console, presses Ctrl+C there for
// each line that says so on stdin, and returns the program's exit code.
func console(program string, args []string) (int, error) {
	// This process gets the Ctrl+C too, and outlives it.
	signal.Notify(make(chan os.Signal, 1), os.Interrupt)
	// A process can be started with Ctrl+C ignored, and its children then
	// start so too. A person's console is not like that.
	const heeded = 0
	if ok, _, err := windows.NewLazySystemDLL("kernel32.dll").NewProc("SetConsoleCtrlHandler").Call(0, heeded); ok == 0 {
		return 0, fmt.Errorf("SetConsoleCtrlHandler: %w", err)
	}
	cmd := exec.Command(program, args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, envConsole+"=") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	go func() {
		keys := bufio.NewScanner(os.Stdin)
		for keys.Scan() {
			if keys.Text() != ctrlC {
				continue
			}
			const everyProcess = 0
			if err := windows.GenerateConsoleCtrlEvent(windows.CTRL_C_EVENT, everyProcess); err != nil {
				fmt.Fprintf(os.Stderr, "the test's console: Ctrl+C: %v\n", err)
			}
		}
	}()
	var exit *exec.ExitError
	if err := cmd.Wait(); err != nil && !errors.As(err, &exit) {
		return 0, err
	}
	return cmd.ProcessState.ExitCode(), nil
}
