package internal_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

// The differential test from Linux (the SSAS reader spec #581, Testing
// Decisions, "From Linux"; ticket #596): the tests are built for Linux on
// Linux, and run under WSL 2 on the runner that has the server, by
// scripts/ssas-runner/differential-linux.sh, beside the same tests run from
// Windows.

// differentialTests are the tests the job runs from both sides.
var differentialTests = []string{
	"TestLiveTheTwoReadersHandOnTheSameValues",
	"TestLiveTheComparisonFailsWithTheRulingsSwitchedOff",
	"TestLiveALargeResultIsTheSameReadAsTextAndAsBinaryXML",
}

// goTestLog is what go test -v says of the three tests in a server mode
// where every one passes, with each duration given as took.
func goTestLog(took string) string {
	var b strings.Builder
	for _, name := range differentialTests {
		b.WriteString("=== RUN   " + name + "\n=== RUN   " + name + "/tabular\n")
		if name == differentialTests[0] {
			b.WriteString("=== RUN   " + name + "/tabular/dax-types\n    differential_test.go:328: both read 1 row\n")
			b.WriteString("=== RUN   " + name + "/tabular/catalogs-declared-float\n    differential_test.go:328: both read 1 row; POPULARITY, which may move: float 77.33333587646484 (bits 4053555560000000) and float 77.33333587646484 (bits 4053555560000000); WEIGHTEDPOPULARITY, which may move: null and null\n")
			b.WriteString("=== NAME  " + name + "/tabular\n    differential_test.go:346: 67 statements, 5 of them skipped for stage 5 (#598); 300201 cells compared; by declared type and the kind handed on:\n          xsd:long as int: 12\n")
		}
		if name == differentialTests[1] {
			b.WriteString("=== RUN   " + name + "/tabular/catalogs-declared-float\n    differential_off_test.go:175: with the rulings switched off:\n          row 1, column \"POPULARITY\": the text read handed on float 77.3333359 (bits 405355556019454B), which is not a 4-byte real widened\n")
			b.WriteString("=== NAME  " + name + "/tabular\n    differential_off_test.go:179: with the rulings switched off 8 statements differ\n")
		}
		b.WriteString("=== RUN   " + name + "/multidimensional\n    live_test.go:29: no multidimensional server\n")
		b.WriteString("--- PASS: " + name + " (" + took + ")\n    --- PASS: " + name + "/tabular (" + took + ")\n")
		if name == differentialTests[0] {
			b.WriteString("        --- PASS: " + name + "/tabular/dax-types (" + took + ")\n")
		}
		b.WriteString("    --- SKIP: " + name + "/multidimensional (0.00s)\n")
	}
	b.WriteString("PASS\n")
	return b.String()
}

// differentialRun is one run of differential-linux.sh for Tabular, with
// programs that stand for go and wsl.
type differentialRun struct {
	// windows and linux are what the tests say from each side, and
	// linuxExit the exit code of the Linux side.
	windows, linux string
	linuxExit      string
	// host is the address wsl.ps1 found, or empty, and failed why it found none.
	host, failed string
}

// run gives what the script said, the job's summary, what each stand-in was
// started with, and the script's error.
func (r differentialRun) run(t *testing.T) (said, summary, started string, err error) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("bash on a Windows PATH may be WSL's own")
	}
	root := t.TempDir()
	write := func(file, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, file)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, file), []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	log := filepath.Join(root, "started")
	write("scripts/ssas-runner/differential-linux.sh", readDoc(t, "scripts/ssas-runner/differential-linux.sh"))
	write("internal/xmla/placeholder", "")
	write(".cache/ssas-differential/linux/xmla.test", "")
	write("windows.canned", r.windows)
	write("linux.canned", r.linux)
	write("bin/go", "#!/bin/sh\necho \"go $* host=$SCOOT_TEST_SSAS_HOST cgo=$CGO_ENABLED\" >>"+log+"\ncat "+filepath.Join(root, "windows.canned")+"\n")
	write("bin/wsl", "#!/bin/sh\necho \"wsl $* host=$SCOOT_TEST_SSAS_HOST wslenv=$WSLENV\" >>"+log+`
case "$*" in
*uname*) echo "Linux 6.6.87.2-microsoft-standard-WSL2" ;;
*-test.run*) cat `+filepath.Join(root, "linux.canned")+`; exit "$LINUX_EXIT" ;;
esac
`)
	if r.linuxExit == "" {
		r.linuxExit = "0"
	}
	cmd := exec.Command("bash", filepath.Join(root, "scripts/ssas-runner/differential-linux.sh"), "tabular")
	cmd.Env = append(os.Environ(), "PATH="+filepath.Join(root, "bin")+":"+os.Getenv("PATH"), "LINUX_EXIT="+r.linuxExit,
		"GITHUB_STEP_SUMMARY="+filepath.Join(root, "summary"), "SCOOT_TEST_SSAS_HOST=localhost",
		"SCOOT_TEST_SSAS_WSL_HOST="+r.host, "SCOOT_TEST_SSAS_WSL_FAILED="+r.failed)
	out, err := cmd.CombinedOutput()
	t.Logf("differential-linux.sh said:\n%s", out)
	sum, _ := os.ReadFile(filepath.Join(root, "summary"))
	what, _ := os.ReadFile(log)
	return string(out), string(sum), string(what), err
}

// A runner where WSL 2 did not come up has not run the test from Linux: the
// job fails, and says so with the reason, and starts no test.
func TestARunnerWithoutWSLDoesNotPassAsIfTheTestHadRunFromLinux(t *testing.T) {
	why := "wsl --update ended with exit code -1: Forbidden (403)."
	said, summary, started, err := differentialRun{failed: why}.run(t)
	if err == nil {
		t.Error("the job passes")
	}
	for where, text := range map[string]string{"the log": said, "the summary": summary} {
		if !strings.Contains(text, "was not run from Linux") || !strings.Contains(text, why) {
			t.Errorf("%s does not say that the test was not run from Linux, and why:\n%s", where, text)
		}
	}
	if started != "" {
		t.Errorf("it started\n%s", started)
	}
}

// The tests are run from Windows, at localhost, and from Linux, at the
// address wsl.ps1 found, with the reader's account handed over and no
// administrator's; where all pass on both sides and say the same, the job
// passes and its summary says what was compared.
func TestTheDifferentialTestIsRunFromWindowsAndFromLinuxAndPassesWhereBothSayTheSame(t *testing.T) {
	said, summary, started, err := differentialRun{windows: goTestLog("0.03s") + "ok  \tgithub.com/druarnfield/scoot/internal/xmla\t5.1s\n", linux: goTestLog("0.11s"), host: "172.24.48.1"}.run(t)
	if err != nil {
		t.Errorf("the job fails: %v", err)
	}
	var fromWindows, fromLinux string
	for _, line := range strings.Split(started, "\n") {
		switch {
		case strings.HasPrefix(line, "go test"):
			fromWindows = line
		case strings.Contains(line, "/xmla.test "):
			fromLinux = line
		}
	}
	pattern := "^(" + strings.Join(differentialTests, "|") + ")$"
	for _, want := range []string{"-count=1", "-v", pattern, "./internal/xmla", "host=localhost", "cgo=0"} {
		if !strings.Contains(fromWindows, want) {
			t.Errorf("from Windows it started %q, without %q", fromWindows, want)
		}
	}
	for _, want := range []string{"--distribution scoot", "-test.count=1", "-test.v", pattern, "host=172.24.48.1",
		"SCOOT_TEST_SSAS_HOST", "SCOOT_TEST_SSAS_USER", "SCOOT_TEST_SSAS_PASSWORD", "SCOOT_TEST_SSAS_REQUIRE",
		"SCOOT_TEST_SSAS_TABULAR_PORT", "SCOOT_TEST_SSAS_TABULAR_DATABASE", "SCOOT_TEST_SSAS_MULTIDIMENSIONAL_INSTANCE", "SCOOT_TEST_SSAS_MULTIDIMENSIONAL_DATABASE"} {
		if !strings.Contains(fromLinux, want) {
			t.Errorf("from Linux it started %q, without %q", fromLinux, want)
		}
	}
	if strings.Contains(fromLinux, "ADMIN") {
		t.Errorf("Linux is handed the administrator: %q", fromLinux)
	}
	for _, want := range append([]string{"Linux 6.6.87.2-microsoft-standard-WSL2", "67 statements, 5 of them skipped for stage 5 (#598); 300201 cells compared", "say the same"}, differentialTests...) {
		if !strings.Contains(summary, want) {
			t.Errorf("the summary does not hold %q:\n%s", want, summary)
		}
	}
	if !strings.Contains(said, "=== RUN   "+differentialTests[0]+"/tabular/dax-types") {
		t.Error("the job's log does not hold what the tests said from Linux")
	}
}

// What fails the job: a statement that fails from Linux, which the summary
// names; tests that did not run, since a verdict with no case is not a pass;
// a side that says something the other does not.
func TestTheJobFailsOnAStatementOnNoTestAndOnADifferenceBetweenTheSides(t *testing.T) {
	pass := goTestLog("0.03s")
	statement := differentialTests[0] + "/tabular/dax-types"
	failed := strings.NewReplacer(
		"        --- PASS: "+statement, "        --- FAIL: "+statement,
		"    --- PASS: "+differentialTests[0]+"/tabular", "    --- FAIL: "+differentialTests[0]+"/tabular",
		"--- PASS: "+differentialTests[0]+" ", "--- FAIL: "+differentialTests[0]+" ",
		"both read 1 row", "row 1, column \"[v]\": the text read handed on int 1 and the binary read int 2",
		"\nPASS\n", "\nFAIL\n").Replace(pass)
	for what, c := range map[string]struct {
		run  differentialRun
		want []string
	}{
		"a statement fails from Linux": {differentialRun{windows: pass, linux: failed, linuxExit: "1"}, []string{"--- FAIL: " + statement, "the binary read int 2"}},
		"no test ran":                  {differentialRun{windows: pass, linux: "testing: warning: no tests to run\nPASS\n"}, []string{differentialTests[0], "did not pass"}},
		"the mode's server was skipped": {differentialRun{windows: pass, linux: strings.ReplaceAll(pass, "--- PASS: "+differentialTests[2]+"/tabular", "--- SKIP: "+differentialTests[2]+"/tabular")},
			[]string{differentialTests[2], "did not pass"}},
		"the tests end with an error though each passed": {differentialRun{windows: pass, linux: pass, linuxExit: "2"}, []string{"exit code 2"}},
		"Linux read another value":                       {differentialRun{windows: pass, linux: strings.Replace(pass, "xsd:long as int: 12", "xsd:long as int: 13", 1)}, []string{"do not say the same", "xsd:long as int: 13"}},
		"the tests fail from Windows":                    {differentialRun{windows: failed, linux: pass}, []string{"from Windows"}},
		"Linux read another number of rows beside a figure that moves": {differentialRun{windows: pass, linux: strings.Replace(pass, "both read 1 row; POPULARITY", "both read 2 rows; POPULARITY", 1)},
			[]string{"do not say the same", "both read 2 rows"}},
		"with the rulings off another number of statements differs": {differentialRun{windows: pass, linux: strings.Replace(pass, "8 statements differ", "7 statements differ", 1)},
			[]string{"do not say the same", "7 statements differ"}},
	} {
		c.run.host = "172.24.48.1"
		_, summary, _, err := c.run.run(t)
		if err == nil {
			t.Errorf("%s: the job passes", what)
		}
		for _, want := range c.want {
			if !strings.Contains(summary, want) {
				t.Errorf("%s: the summary does not hold %q:\n%s", what, want, summary)
			}
		}
	}
}

// The job is in the workflow of the live suite, so it runs where the live
// suite runs: the tests are built for Linux on Linux, and a job for each
// server mode installs the server, sets up WSL 2 and runs the script. A setup
// of WSL that fails does not end the job before the script has said so.
func TestTheDifferentialTestFromLinuxIsAJobWhereTheLiveSuiteRuns(t *testing.T) {
	type step struct {
		Name            string            `yaml:"name"`
		If              string            `yaml:"if"`
		Uses            string            `yaml:"uses"`
		Run             string            `yaml:"run"`
		Shell           string            `yaml:"shell"`
		ContinueOnError bool              `yaml:"continue-on-error"`
		TimeoutMinutes  int               `yaml:"timeout-minutes"`
		With            map[string]string `yaml:"with"`
	}
	var wf struct {
		Jobs map[string]struct {
			RunsOn         string `yaml:"runs-on"`
			Needs          string `yaml:"needs"`
			TimeoutMinutes int    `yaml:"timeout-minutes"`
			Strategy       struct {
				FailFast bool `yaml:"fail-fast"`
				Matrix   struct {
					Mode []string `yaml:"mode"`
				} `yaml:"matrix"`
			} `yaml:"strategy"`
			Steps []step `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal([]byte(readDoc(t, ".github/workflows/ssas.yml")), &wf); err != nil {
		t.Fatal(err)
	}
	find := func(job, run string) (step, int) {
		t.Helper()
		for i, s := range wf.Jobs[job].Steps {
			if strings.Contains(s.Run, run) {
				return s, i
			}
		}
		t.Fatalf("the job %s does not run %s", job, run)
		return step{}, 0
	}

	if on := wf.Jobs["linux-tests"].RunsOn; on != "ubuntu-24.04" {
		t.Errorf("the tests are built for Linux on %q, want ubuntu-24.04", on)
	}
	build, _ := find("linux-tests", "go test -c")
	if !strings.Contains(build.Run, "./internal/xmla") || !strings.Contains(build.Run, "CGO_ENABLED=0") {
		t.Errorf("the build is %q, want the tests of ./internal/xmla without cgo, as the live suite runs them", build.Run)
	}

	job := wf.Jobs["from-linux"]
	if job.RunsOn != "windows-2022" || job.Needs != "linux-tests" || job.TimeoutMinutes == 0 {
		t.Errorf("the job runs on %q, needs %q and has a limit of %d minutes", job.RunsOn, job.Needs, job.TimeoutMinutes)
	}
	if got := strings.Join(job.Strategy.Matrix.Mode, " "); got != "tabular multidimensional" || job.Strategy.FailFast {
		t.Errorf("the job's modes are %q, fail-fast %v: want both, and one mode's failure not to stop the other", got, job.Strategy.FailFast)
	}
	_, install := find("from-linux", "./scripts/ssas-runner/setup.ps1 -Mode ${{ matrix.mode }}")
	setup, wsl := find("from-linux", "./scripts/ssas-runner/wsl.ps1")
	run, script := find("from-linux", "scripts/ssas-runner/differential-linux.sh ${{ matrix.mode }}")
	if !(install < wsl && wsl < script) {
		t.Errorf("the steps are in the order install %d, WSL %d, the tests %d", install, wsl, script)
	}
	if !setup.ContinueOnError || setup.TimeoutMinutes == 0 {
		t.Errorf("a setup of WSL that fails ends the job before the script says the test was not run from Linux, or one that hangs is not ended: %+v", setup)
	}
	if run.ContinueOnError || run.Shell != "bash" {
		t.Errorf("the tests' step: %+v", run)
	}
	var kept bool
	for _, s := range job.Steps[script+1:] {
		if strings.HasPrefix(s.Uses, "actions/upload-artifact@") && s.If == "always()" && strings.Contains(s.With["path"], ".cache/ssas-differential/") {
			kept = true
		}
	}
	if !kept {
		t.Error("what the tests said from each side is not kept when the job fails")
	}

	// The release given by hand reaches this job's server too.
	if install, _ := find("from-linux", "setup.ps1"); !strings.Contains(install.Run, "-Release ${{ inputs.release || '2022' }}") {
		t.Errorf("the server is installed by %q, without the release", install.Run)
	}
}

// The maintainers' page says how the test is run from Linux and what fails
// the job.
func TestTheTestingPageSaysHowTheDifferentialTestIsRunFromLinux(t *testing.T) {
	page := readDoc(t, "docs/maintainers/testing.md")
	_, section, found := strings.Cut(page, "\n### The differential test from Linux\n")
	if !found {
		t.Fatal("the page has no section on the differential test from Linux")
	}
	section, _, _ = strings.Cut(section, "\n### ")
	for _, want := range append([]string{"WSL 2", "`scripts/ssas-runner/differential-linux.sh`", "`scripts/ssas-runner/wsl.ps1`", "`SCOOT_TEST_SSAS_WSL_HOST`",
		"was not run from Linux", "SQL Server Browser", "1,000,000 rows"}, differentialTests...) {
		if !strings.Contains(section, want) {
			t.Errorf("the section does not hold %q", want)
		}
	}
}

// Two passes over one server may rightly differ in two things, and the
// comparison of the sides leaves out those alone: the figure of a column the
// differential test names as one that may move, which the server keeps about
// the database's use and each connection raises; and lines that are go's own
// and not the tests', such as a module's download and the package's verdict.
func TestAFigureThatMovesAndGosOwnLinesAreNotADifferenceBetweenTheSides(t *testing.T) {
	linux := goTestLog("0.11s")
	windows := "go: downloading github.com/klauspost/compress v1.21.0\n" +
		strings.Replace(goTestLog("0.03s"), "POPULARITY, which may move: float 77.33333587646484 (bits 4053555560000000) and float 77.33333587646484 (bits 4053555560000000)",
			"POPULARITY, which may move: float 338.3333435058594 (bits 4075255560000000) and null", 1) +
		"ok  \tgithub.com/druarnfield/scoot/internal/xmla\t5.1s\n"
	windows = strings.Replace(windows, "float 77.3333359 (bits 405355556019454B), which is not", "float 338.333344 (bits 407525556084A516), which is not", 1)
	if !strings.Contains(windows, "338.333344") {
		t.Fatal("the figure with the rulings off is the same on both sides")
	}
	_, summary, _, err := differentialRun{windows: windows, linux: linux, host: "172.24.48.1"}.run(t)
	if err != nil || !strings.Contains(summary, "say the same") {
		t.Errorf("the job fails (%v), or its summary does not say that the sides say the same:\n%s", err, summary)
	}
}
