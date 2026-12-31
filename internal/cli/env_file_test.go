package cli_test

// The env file (GLOSSARY: Env file; ADR 0006, amendment of 30 December 2026):
// scoot.env in the project directory, or the file --env-file names.

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/cli"
	"github.com/druarnfield/scoot/internal/engine"
)

// envFileProject is a directory with a project file and, where text is not
// empty, a scoot.env that holds it.
func envFileProject(t *testing.T, text string) string {
	t.Helper()
	dir := t.TempDir()
	putFile(t, filepath.Join(dir, "scoot_project.yaml"), "name: x\n")
	if text != "" {
		putFile(t, filepath.Join(dir, "scoot.env"), text)
	}
	return dir
}

func putFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// ranWith is what a command did and what it gave the engine.
type ranWith struct {
	result
	// opts are the engine's options, and made says an engine was made.
	opts engine.Options
	made bool
}

// variable is what the engine finds under a name.
func (r ranWith) variable(name string) string {
	if r.opts.LookupEnv == nil {
		return ""
	}
	v, _ := r.opts.LookupEnv(name)
	return v
}

// withEnvFile runs a command line in a shell that has set the variables.
func withEnvFile(shell map[string]string, args ...string) ranWith {
	var stdout, stderr bytes.Buffer
	var ran ranWith
	app := cli.App{
		Stdout: &stdout, Stderr: &stderr, Versions: fixedVersions,
		LookupEnv: func(name string) (string, bool) { v, ok := shell[name]; return v, ok },
		Engine: func(opts engine.Options) engine.Engine {
			ran.opts, ran.made = opts, true
			eng := succeededRun()
			eng.sink = opts.Sink
			return eng
		},
	}
	ran.code = app.Run(context.Background(), args)
	ran.stdout, ran.stderr = stdout.String(), stderr.String()
	return ran
}

// readers are the commands that read variables, each as far as its flags.
var readers = map[string][]string{
	"run": {"run"}, "plan": {"plan"}, "status": {"status"}, "doctor": {"doctor"},
	"files list": {"files", "list", "orders"}, "files forget": {"files", "forget", "orders", "--file", "a.csv"},
	"files accept": {"files", "accept", "orders", "--file", "a.csv"},
	"preview":      {"preview", "orders"}, "suggest": {"suggest", "orders"},
}

func TestEveryCommandThatReadsVariablesReadsTheProjectsEnvFile(t *testing.T) {
	dir := envFileProject(t, "WAREHOUSE_HOST=sql01\n")
	for name, args := range readers {
		t.Run(name, func(t *testing.T) {
			ran := withEnvFile(nil, append(slices.Clone(args), "--project-dir", dir)...)
			if got := ran.variable("WAREHOUSE_HOST"); got != "sql01" {
				t.Errorf("the engine finds WAREHOUSE_HOST = %q, want sql01 (exit %d: %s)", got, ran.code, ran.stderr)
			}
			want := "INFO - took 1 variable from the env file " + filepath.Join(dir, "scoot.env") + "\n"
			if strings.Count(ran.stderr, want) != 1 || strings.Count(ran.stderr, "env file") != 1 {
				t.Errorf("stderr = %q, want one line %q", ran.stderr, want)
			}
		})
	}
}

func TestTheShellsValueWinsOverTheEnvFileAndAnEmptyValueCountsAsUnset(t *testing.T) {
	dir := envFileProject(t, "BOTH=file\nSHELL_EMPTY=file\nFILE_EMPTY=\nTWICE=first\nTWICE=second\n")
	ran := withEnvFile(map[string]string{"BOTH": "shell", "SHELL_EMPTY": "", "SHELL_ONLY": "shell"}, "plan", "--project-dir", dir)
	for name, want := range map[string]string{
		"BOTH": "shell", "SHELL_EMPTY": "file", "SHELL_ONLY": "shell", "TWICE": "second",
	} {
		if got := ran.variable(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	if v, ok := ran.opts.LookupEnv("FILE_EMPTY"); ok {
		t.Errorf("FILE_EMPTY is set, to %q: an empty value counts as unset", v)
	}
	// SHELL_EMPTY and TWICE: the shell's own and the empty one were not taken.
	if !strings.Contains(ran.stderr, "took 2 variables from the env file ") {
		t.Errorf("stderr = %q, want it to count the 2 variables taken", ran.stderr)
	}
}

func TestAnEnvFileIsReadAsDockerReadsOne(t *testing.T) {
	dir := envFileProject(t, "\ufeffFIRST=1\r\n\n   \n# a comment = none\n  # an indented one\n  INDENTED=in\n"+
		"QUOTED=\"as it is\"\nREFERS=${FIRST}\nPADDED= both ends \nEQUALS=a=b#c\nLAST=no line break")
	ran := withEnvFile(nil, "plan", "--project-dir", dir)
	for name, want := range map[string]string{
		"FIRST": "1", "INDENTED": "in", "QUOTED": `"as it is"`, "REFERS": "${FIRST}", "PADDED": " both ends ", "EQUALS": "a=b#c", "LAST": "no line break",
	} {
		if got := ran.variable(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	if !strings.Contains(ran.stderr, "took 7 variables") {
		t.Errorf("exit %d, stderr = %q, want 7 variables taken", ran.code, ran.stderr)
	}
}

// The error gives the line's number and never what the line holds, which may
// be part of a secret.
func TestALineOfAnEnvFileThatCannotBeReadIsAnErrorWithItsNumber(t *testing.T) {
	for name, c := range map[string]struct{ line, want string }{
		"no equals sign":         {"hunter2secret", "has no ="},
		"export":                 {"export PASSWORD=hunter2secret", "a space in the name"},
		"a space before equals":  {"PASSWORD =hunter2secret", "a space in the name"},
		"a no-break space":       {"PASS\u00a0WORD=hunter2secret", "a space in the name"},
		"no name":                {"=hunter2secret", "no name before the ="},
		"bytes that are no text": {"PASSWORD=hunter2secret\xff", "not UTF-8"},
		"a zero byte":            {"PASSWORD=hunter2secret\x00", "a zero byte"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := envFileProject(t, "# one\nGOOD=1\n"+c.line+"\nAFTER=1\n")
			ran := withEnvFile(nil, "plan", "--project-dir", dir)
			msg := wantOneErrorLine(t, ran.result)
			if !strings.Contains(msg, filepath.Join(dir, "scoot.env")+":3: ") || !strings.Contains(msg, c.want) {
				t.Errorf("message = %q, want it to name line 3 of the file and say %q", msg, c.want)
			}
			if strings.Contains(msg, "hunter2") {
				t.Errorf("message = %q shows what the line holds", msg)
			}
			if ran.made {
				t.Error("the engine was asked all the same")
			}
		})
	}
}

func TestEnvFileNamesTheFileReadInPlaceOfTheProjectsOwn(t *testing.T) {
	dir := envFileProject(t, "HOST=from_the_project\nOTHER=1\n")
	named := filepath.Join(t.TempDir(), "dev.env")
	putFile(t, named, "HOST=from_the_named\n")
	for name, args := range readers {
		t.Run(name, func(t *testing.T) {
			ran := withEnvFile(nil, append(slices.Clone(args), "--project-dir", dir, "--env-file", named)...)
			if host, other := ran.variable("HOST"), ran.variable("OTHER"); host != "from_the_named" || other != "" {
				t.Errorf("HOST = %q and OTHER = %q, want the named file's alone (exit %d: %s)", host, other, ran.code, ran.stderr)
			}
			if !strings.Contains(ran.stderr, "took 1 variable from the env file "+named+"\n") {
				t.Errorf("stderr = %q, want it to name %s", ran.stderr, named)
			}
		})
	}
}

func TestANamedEnvFileThatIsNotThereIsAnError(t *testing.T) {
	dir := envFileProject(t, "HOST=from_the_project\n")
	missing := filepath.Join(dir, "gone.env")
	for name, args := range readers {
		t.Run(name, func(t *testing.T) {
			ran := withEnvFile(nil, append(slices.Clone(args), "--project-dir", dir, "--env-file="+missing)...)
			msg := wantOneErrorLine(t, ran.result)
			if !strings.Contains(msg, "--env-file") || !strings.Contains(msg, missing) || !strings.Contains(msg, "does not exist") {
				t.Errorf("message = %q, want it to say that the file --env-file names does not exist", msg)
			}
			if ran.made {
				t.Error("the engine was asked all the same")
			}
		})
	}
}

// Nothing is read, and nothing said, where the project has no scoot.env, and
// a scoot.env in a directory that is no project's is not one: doctor runs
// there with no project, and suggest with a file.
func TestNoEnvFileIsSilence(t *testing.T) {
	stray := t.TempDir()
	putFile(t, filepath.Join(stray, "scoot.env"), "HOST=stray\n")
	t.Chdir(stray)
	project := envFileProject(t, "")
	for name, args := range map[string][]string{
		"no scoot.env":              {"plan", "--project-dir", project},
		"doctor with no project":    {"doctor"},
		"suggest FILE, no project":  {"suggest", "sales.xlsx"},
		"a project dir without one": {"plan"},
	} {
		ran := withEnvFile(nil, args...)
		if ran.stderr != "" || !ran.made || ran.variable("HOST") != "" || ran.opts.EnvFile != "" {
			t.Errorf("%s: exit %d, stderr %q, HOST %q, env file %q; want no word of an env file and none read", name, ran.code, ran.stderr, ran.variable("HOST"), ran.opts.EnvFile)
		}
	}
}

func TestDoctorWithNoProjectReadsTheFileEnvFileNames(t *testing.T) {
	dir := t.TempDir()
	putFile(t, filepath.Join(dir, "dev.env"), "SCOOT_TEMP_DIR=/scratch\n")
	t.Chdir(dir)
	if ran := withEnvFile(nil, "doctor", "--env-file", "dev.env"); ran.variable("SCOOT_TEMP_DIR") != "/scratch" {
		t.Errorf("SCOOT_TEMP_DIR = %q (exit %d: %s), want the file's", ran.variable("SCOOT_TEMP_DIR"), ran.code, ran.stderr)
	}
}

// validate reads no variables, so it neither reads the file nor takes the
// flag: one that cannot be read does not stop it.
func TestValidateDoesNotReadTheEnvFile(t *testing.T) {
	dir := envFileProject(t, "no equals sign\n")
	if ran := withEnvFile(nil, "validate", "--project-dir", dir); strings.Contains(ran.stderr, "env file") || !ran.made {
		t.Errorf("exit %d, stderr %q: validate read the env file", ran.code, ran.stderr)
	}
	msg := wantOneErrorLine(t, withEnvFile(nil, "validate", "--env-file", "x").result)
	if !strings.Contains(msg, `validate has no flag "--env-file"`) {
		t.Errorf("message = %q, want validate to refuse the flag", msg)
	}
}

func TestAUsageErrorIsFoundBeforeTheEnvFileIsRead(t *testing.T) {
	dir := envFileProject(t, "no equals sign\n")
	for _, args := range [][]string{
		{"plan", "--format", "xml"}, {"status", "--limit", "3"}, {"files", "forget", "orders"},
		{"preview", "orders", "--records", "0"}, {"suggest", "orders", "--header", "x"}, {"doctor", "--format", "xml"},
	} {
		msg := wantOneErrorLine(t, withEnvFile(nil, append(args, "--project-dir", dir)...).result)
		if !strings.Contains(msg, "see scoot --help for usage") {
			t.Errorf("%v: message = %q, want the usage error", args, msg)
		}
	}
}

func TestTheEnvFileGivesScootsOwnVariables(t *testing.T) {
	dir := envFileProject(t, "SCOOT_LOG_FORMAT=json\nSCOOT_ENVIRONMENT=staging\n")
	ran := withEnvFile(nil, "plan", "--project-dir", dir)
	lines := jsonLines(t, ran.stderr)
	if len(lines) != 1 || lines[0]["level"] != "info" || lines[0]["event"] != "log" || !strings.Contains(lines[0]["msg"].(string), "took 2 variables") {
		t.Errorf("stderr = %q, want the one line as JSON", ran.stderr)
	}

	// The flags win over the variables, wherever those are set.
	if ran := withEnvFile(nil, "plan", "--project-dir", dir, "--log-format", "text"); !strings.Contains(ran.stderr, "INFO - took 2 variables") {
		t.Errorf("under --log-format text: stderr = %q", ran.stderr)
	}
	if ran := withEnvFile(nil, "plan", "--project-dir", dir, "--log-level", "warn"); ran.stderr != "" {
		t.Errorf("under --log-level warn: stderr = %q, want no INFO line", ran.stderr)
	}

	var got engine.RunRequest
	eng := succeededRun()
	eng.request = &got
	runCommand(eng, nil, "run", "--project-dir", dir)
	if got.Environment != "staging" {
		t.Errorf("environment = %q, want the file's SCOOT_ENVIRONMENT", got.Environment)
	}

	bad := envFileProject(t, "SCOOT_LOG_FORMAT=xml\n")
	if msg := wantOneErrorLine(t, withEnvFile(nil, "plan", "--project-dir", bad).result); !strings.Contains(msg, `SCOOT_LOG_FORMAT) is text or json, found "xml"`) {
		t.Errorf("message = %q", msg)
	}
}

func TestNoColorInTheEnvFileTakesTheColourOff(t *testing.T) {
	coloured, _ := logRun(succeededRun(), nil, true, "plan", "--project-dir", envFileProject(t, "OTHER=1\n"))
	plain, _ := logRun(succeededRun(), nil, true, "plan", "--project-dir", envFileProject(t, "NO_COLOR=1\n"))
	if !strings.Contains(coloured.stderr, "\x1b[") || strings.Contains(plain.stderr, "\x1b[") || plain.stderr == "" {
		t.Errorf("stderr = %q, and with NO_COLOR in the file %q; want colour in the first alone", coloured.stderr, plain.stderr)
	}
}

// The engine is told which file was read, for the message about a variable
// that is missing.
func TestTheEngineIsToldWhichEnvFileWasRead(t *testing.T) {
	dir := envFileProject(t, "A=1\n")
	if got, want := withEnvFile(nil, "plan", "--project-dir", dir).opts.EnvFile, filepath.Join(dir, "scoot.env"); got != want {
		t.Errorf("EnvFile = %q, want %q", got, want)
	}
}

func TestHelpNamesEnvFileForEveryCommandThatTakesIt(t *testing.T) {
	help := withEnvFile(nil, "--help").stdout
	forms, _, _ := strings.Cut(help, "  --project-dir DIR  the project directory")
	for _, form := range strings.Split(forms, "\n  scoot ")[1:] {
		command, _, _ := strings.Cut(form, " ")
		takes := command != "validate" && command != "init" && !strings.HasPrefix(command, "-")
		if strings.Contains(form, "[--env-file PATH]") != takes {
			t.Errorf("the help's form of %q names --env-file: %t, want %t", form, !takes, takes)
		}
	}
	for _, want := range []string{"\n  --env-file PATH    ", cli.EnvFileName, "the shell's value wins"} {
		if !strings.Contains(help, want) {
			t.Errorf("the help does not say %q", want)
		}
	}
}

// Only a scoot.env that is not there is silence: one that is there and
// cannot be read is an error, as a file that --env-file names is.
func TestAnEnvFileThatIsThereAndCannotBeReadIsAnError(t *testing.T) {
	dir := envFileProject(t, "")
	path := filepath.Join(dir, "scoot.env")
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"plan"}, {"plan", "--env-file", path}} {
		msg := wantOneErrorLine(t, withEnvFile(nil, append(args, "--project-dir", dir)...).result)
		if !strings.Contains(msg, "the env file could not be read") || !strings.Contains(msg, path) {
			t.Errorf("%v: message = %q, want it to name the env file that could not be read", args, msg)
		}
	}
}
