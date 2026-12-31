package cli_test

// scoot init (GLOSSARY: Starter project; issue #518). The starter project is
// checked by the engine's own validate, not by a stand-in.

import (
	"bytes"
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/cli"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
)

// withLocalEngine runs a command line on the engine scoot itself runs on, in
// a shell that has set no variable.
func withLocalEngine(args ...string) result {
	var stdout, stderr bytes.Buffer
	app := cli.App{
		Stdout: &stdout, Stderr: &stderr, Versions: fixedVersions,
		Engine: func(opts engine.Options) engine.Engine { return local.New(opts) },
	}
	code := app.Run(context.Background(), args)
	return result{code, stdout.String(), stderr.String()}
}

// tree is everything under a directory: each file's text by its path, and a
// directory as its path with a slash after it.
func tree(t *testing.T, dir string) map[string]string {
	t.Helper()
	found := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || path == dir {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(rel)
		if d.IsDir() {
			found[name+"/"] = ""
			return nil
		}
		text, err := os.ReadFile(path)
		found[name] = string(text)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// wantTree fails where a directory holds anything but what is given.
func wantTree(t *testing.T, dir string, want map[string]string) {
	t.Helper()
	got := tree(t, dir)
	for name, text := range want {
		if have, ok := got[name]; !ok {
			t.Errorf("%s was not written", name)
		} else if have != text {
			t.Errorf("%s holds\n%q\nwant\n%q", name, have, text)
		}
	}
	for name, text := range got {
		if _, ok := want[name]; !ok {
			t.Errorf("%s is there, and should not be:\n%s", name, text)
		}
	}
}

// wantInit runs scoot init and fails where it did not do its job.
func wantInit(t *testing.T, args ...string) result {
	t.Helper()
	r := withLocalEngine(append([]string{"init"}, args...)...)
	if r.code != 0 || r.stderr != "" {
		t.Fatalf("scoot init %q: exit %d, want 0 and no stderr:\n%s%s", args, r.code, r.stdout, r.stderr)
	}
	return r
}

// The build of a test is stamped with no version, so the engine is dev.
const (
	starterProject = `# Every key of this file: https://github.com/druarnfield/scoot/blob/main/docs/reference/project-file.md
name: adventure_works
engine: dev
default_environment: dev
# To add an environment, write its name and its keys beside dev, and choose it with --environment.
environments:
  dev:
    host: localhost
    database: adventure_works
    user: {env: SCOOT_DEV_USER}
    password: {env: SCOOT_DEV_PASSWORD}
`
	starterProjectWindows = `# Every key of this file: https://github.com/druarnfield/scoot/blob/main/docs/reference/project-file.md
name: adventure_works
engine: dev
default_environment: dev
# To add an environment, write its name and its keys beside dev, and choose it with --environment.
environments:
  dev:
    host: localhost
    database: adventure_works
    authentication: windows
`
	starterIgnores = "scoot.env\ndev.env\n"
	starterEnvFile = "SCOOT_DEV_USER=\nSCOOT_DEV_PASSWORD=\n"
)

func TestTheStarterProjectIsValidAsWritten(t *testing.T) {
	for name, c := range map[string]struct {
		flags []string
		want  map[string]string
	}{
		"a password login": {nil, map[string]string{
			"scoot_project.yaml": starterProject, "sources/": "", "pipelines/": "", "queries/": "",
			".gitignore": starterIgnores, "scoot.env": starterEnvFile,
		}},
		"Windows authentication": {[]string{"--windows-auth"}, map[string]string{
			"scoot_project.yaml": starterProjectWindows, "sources/": "", "pipelines/": "", "queries/": "",
			".gitignore": starterIgnores,
		}},
	} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "made", "Adventure-Works")
			wantInit(t, append([]string{dir}, c.flags...)...)
			wantTree(t, dir, c.want)
			if r := withLocalEngine("validate", "--project-dir", dir); r.code != 0 {
				t.Errorf("validate: exit %d, want 0:\n%s%s", r.code, r.stdout, r.stderr)
			}
		})
	}
}

func TestInitWithNoDirectoryWritesIntoTheWorkingDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "adventure_works")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	wantInit(t)
	wantTree(t, dir, map[string]string{
		"scoot_project.yaml": starterProject, "sources/": "", "pipelines/": "", "queries/": "",
		".gitignore": starterIgnores, "scoot.env": starterEnvFile,
	})
}

func TestTheDirectoryOfInitMayStandAfterItsFlags(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "adventure_works")
	wantInit(t, "--windows-auth", dir)
	if got := tree(t, dir)["scoot_project.yaml"]; got != starterProjectWindows {
		t.Errorf("the project file holds\n%s", got)
	}
}

// startedAs are the lines of a project file that hold the project's name.
func startedAs(t *testing.T, dir string) string {
	t.Helper()
	var lines []string
	for _, line := range strings.Split(tree(t, dir)["scoot_project.yaml"], "\n") {
		if strings.HasPrefix(line, "name: ") || strings.HasPrefix(line, "    database: ") {
			lines = append(lines, strings.TrimSpace(line))
		}
	}
	return strings.Join(lines, ", ")
}

func TestAProjectIsNamedAfterItsDirectory(t *testing.T) {
	for directory, want := range map[string]string{
		"Sales DW (new)": "sales_dw__new_",
		"données":        "donn_es",
		// A name YAML reads as something else is quoted.
		"2026-10": `"2026_10"`,
		"2026":    `"2026"`,
		"null":    `"null"`,
		"True":    `"true"`,
		"_scoot":  "_scoot",
	} {
		t.Run(directory, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), directory)
			wantInit(t, dir)
			if got := startedAs(t, dir); got != "name: "+want+", database: "+want {
				t.Errorf("the project file holds %s, want the name %s", got, want)
			}
			if r := withLocalEngine("validate", "--project-dir", dir); r.code != 0 {
				t.Errorf("validate: exit %d, want 0:\n%s%s", r.code, r.stdout, r.stderr)
			}
		})
	}
}

func TestNameOverridesTheDirectorysNameAndIsTakenAsWritten(t *testing.T) {
	for name, want := range map[string]string{
		"finance_dw":             "finance_dw",
		"Finance DW":             `"Finance DW"`,
		"a: b # \"c\" \\":        `"a: b # \"c\" \\"`,
		"Büro":                   `"Büro"`,
		strings.Repeat("n", 128): strings.Repeat("n", 128),
	} {
		t.Run(name, func(t *testing.T) {
			// Nothing valid is left of this directory's own name.
			dir := filepath.Join(t.TempDir(), "---")
			wantInit(t, dir, "--name", name)
			if got := startedAs(t, dir); got != "name: "+want+", database: "+want {
				t.Errorf("the project file holds %s, want the name %s", got, want)
			}
			r := withLocalEngine("validate", "--project-dir", dir)
			if r.code != 0 {
				t.Errorf("validate: exit %d, want 0:\n%s%s", r.code, r.stdout, r.stderr)
			}
		})
	}
}

func TestInitRefusesANameNoProjectCanHaveAndWritesNothing(t *testing.T) {
	for what, c := range map[string]struct {
		directory string
		args      []string
		want      []string
	}{
		"nothing valid is left": {"---", nil, []string{`"---"`, "--name"}},
		"letters of no use":     {"数据", nil, []string{`"数据"`, "--name"}},
		"a long directory name": {strings.Repeat("d", 129), nil, []string{"at most 128 characters", "found 129", "--name"}},
		"a long --name":         {"ok", []string{"--name", strings.Repeat("😀", 65)}, []string{"at most 128 characters", "found 130", "--name"}},
	} {
		t.Run(what, func(t *testing.T) {
			under := t.TempDir()
			msg := wantOneErrorLine(t, withLocalEngine(append([]string{"init", filepath.Join(under, c.directory)}, c.args...)...))
			for _, want := range c.want {
				if !strings.Contains(msg, want) {
					t.Errorf("the message does not say %q: %s", want, msg)
				}
			}
			wantTree(t, under, nil)
		})
	}
}

func TestASecondInitIsRefusedAndChangesNoFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "adventure_works")
	wantInit(t, dir)
	putFile(t, filepath.Join(dir, ".gitignore"), "*.log\n")
	if err := os.Remove(filepath.Join(dir, "queries")); err != nil {
		t.Fatal(err)
	}
	before := tree(t, dir)
	for _, args := range [][]string{{dir}, {dir, "--windows-auth", "--name", "other", "--format", "json"}} {
		msg := wantOneErrorLine(t, withLocalEngine(append([]string{"init"}, args...)...))
		if !strings.HasPrefix(msg, "project_exists: ") || !strings.Contains(msg, dir) {
			t.Errorf("%q: the message is %q, want project_exists and the directory", args, msg)
		}
		wantTree(t, dir, before)
	}
}

func TestInitLeavesEveryOtherFileAsItIs(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "adventure_works")
	mine := map[string]string{
		"scoot.env": "SCOOT_DEV_USER=me\n", "README.md": "mine\n", "sources/": "", "sources/erp.yaml": "type: oracle\n",
	}
	if err := os.MkdirAll(filepath.Join(dir, "sources"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, text := range mine {
		if text != "" {
			putFile(t, filepath.Join(dir, name), text)
		}
	}
	r := wantInit(t, dir)
	mine["scoot_project.yaml"], mine[".gitignore"], mine["pipelines/"], mine["queries/"] = starterProject, starterIgnores, "", ""
	wantTree(t, dir, mine)
	if !strings.Contains(r.stdout, "\n  kept     scoot.env\n") {
		t.Errorf("stdout does not say that scoot.env was kept:\n%s", r.stdout)
	}
}

func TestAnExistingGitignoreGainsEachLineItLacksOnce(t *testing.T) {
	for what, c := range map[string]struct{ before, after string }{
		"neither":           {"*.log\n", "*.log\nscoot.env\ndev.env\n"},
		"no newline at end": {"*.log", "*.log\nscoot.env\ndev.env\n"},
		"one":               {"scoot.env\n*.log\n", "scoot.env\n*.log\ndev.env\n"},
		"both":              {"dev.env\nscoot.env", "dev.env\nscoot.env"},
		"Windows' newlines": {"*.log\r\nscoot.env\r\n", "*.log\r\nscoot.env\r\ndev.env\r\n"},
		"a comment":         {"# scoot.env\n", "# scoot.env\nscoot.env\ndev.env\n"},
		"empty":             {"", "scoot.env\ndev.env\n"},
		// Git drops the spaces at a line's end and the newline's carriage
		// return, and nothing else: with a tab the line names another file.
		"a space at the end": {"scoot.env  \ndev.env \r\n", "scoot.env  \ndev.env \r\n"},
		"a tab at the end":   {"scoot.env\t\ndev.env\n", "scoot.env\t\ndev.env\nscoot.env\n"},
		// A later line that starts with ! takes a file back in.
		"un-ignored by name":       {"scoot.env\ndev.env\n!scoot.env\n", "scoot.env\ndev.env\n!scoot.env\nscoot.env\n"},
		"un-ignored by a pattern":  {"scoot.env\ndev.env\n!*.env\n", "scoot.env\ndev.env\n!*.env\nscoot.env\ndev.env\n"},
		"un-ignored from the root": {"scoot.env\ndev.env\n!/dev.env\n", "scoot.env\ndev.env\n!/dev.env\ndev.env\n"},
		"un-ignored at any depth":  {"scoot.env\ndev.env\n!**/dev.env\n", "scoot.env\ndev.env\n!**/dev.env\ndev.env\n"},
		"un-ignored by a set":      {"scoot.env\ndev.env\n![!a-d]*.env\n", "scoot.env\ndev.env\n![!a-d]*.env\nscoot.env\n"},
		"un-ignored by a class":    {"scoot.env\ndev.env\n![[:alpha:]]*.env\n", "scoot.env\ndev.env\n![[:alpha:]]*.env\nscoot.env\ndev.env\n"},
		// Git heeds letter case or not by its settings, and init asks no git.
		"un-ignored in capitals":    {"scoot.env\ndev.env\n!SCOOT.ENV\n", "scoot.env\ndev.env\n!SCOOT.ENV\nscoot.env\n"},
		"ignored again after it":    {"!*.env\nscoot.env\ndev.env\n", "!*.env\nscoot.env\ndev.env\n"},
		"other files taken back in": {"scoot.env\ndev.env\n!keep.env\n!conf/*.env\n!*.env/\n", "scoot.env\ndev.env\n!keep.env\n!conf/*.env\n!*.env/\n"},
	} {
		t.Run(what, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "adventure_works")
			if err := os.Mkdir(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			putFile(t, filepath.Join(dir, ".gitignore"), c.before)
			r := wantInit(t, dir)
			if got := tree(t, dir)[".gitignore"]; got != c.after {
				t.Errorf(".gitignore holds %q, want %q", got, c.after)
			}
			word := "changed"
			if c.before == c.after {
				word = "kept"
			}
			if want := "  " + word + strings.Repeat(" ", 9-len(word)) + ".gitignore\n"; !strings.Contains(r.stdout, want) {
				t.Errorf("stdout does not say %q:\n%s", want, r.stdout)
			}
			wantGitIgnores(t, dir, "scoot.env", "dev.env")
		})
	}
}

// wantGitIgnores asks git itself, in a repository made of the directory,
// whether it ignores each file. It asks nothing where there is no git.
func wantGitIgnores(t *testing.T, dir string, files ...string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Log("there is no git here to ask")
		return
	}
	git := func(args ...string) (string, error) {
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "safe.directory=*"}, args...)...)
		// The machine's own settings may name an ignore file.
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "XDG_CONFIG_HOME="+t.TempDir())
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	if out, err := git("init", "--quiet"); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	for _, file := range files {
		if out, err := git("check-ignore", file); err != nil || strings.TrimSpace(out) != file {
			t.Errorf("git does not ignore %s (%v): %s", file, err, out)
		}
	}
}

func TestInitPrintsWhatItWroteAndTheNextCommands(t *testing.T) {
	under := t.TempDir()
	t.Chdir(under)
	r := wantInit(t, "adventure_works")
	want := `Started the project adventure_works in adventure_works:
  created  sources/
  created  pipelines/
  created  queries/
  created  .gitignore
  created  scoot.env
  created  scoot_project.yaml
Next:
  scoot validate --project-dir adventure_works
  fill in SCOOT_DEV_USER, SCOOT_DEV_PASSWORD in adventure_works/scoot.env
  scoot doctor --project-dir adventure_works
`
	if r.stdout != strings.ReplaceAll(want, "adventure_works/scoot.env", filepath.Join("adventure_works", "scoot.env")) {
		t.Errorf("stdout:\n%s\nwant:\n%s", r.stdout, want)
	}

	if err := os.Mkdir("My Project", 0o755); err != nil {
		t.Fatal(err)
	}
	if r := wantInit(t, "My Project", "--windows-auth"); !strings.HasSuffix(r.stdout, `
Next:
  scoot validate --project-dir "My Project"
  scoot doctor --project-dir "My Project"
`) {
		t.Errorf("under Windows authentication there is nothing to fill in, and a directory with a space is quoted:\n%s", r.stdout)
	}

	t.Chdir("adventure_works")
	if err := os.Remove("scoot_project.yaml"); err != nil {
		t.Fatal(err)
	}
	if r := wantInit(t); !strings.HasPrefix(r.stdout, "Started the project adventure_works in this directory:\n") ||
		!strings.HasSuffix(r.stdout, "\n  scoot validate\n  fill in SCOOT_DEV_USER, SCOOT_DEV_PASSWORD in scoot.env\n  scoot doctor\n") {
		t.Errorf("in the working directory no command names one:\n%s", r.stdout)
	}
}

func TestInitsJSONDocument(t *testing.T) {
	t.Chdir(t.TempDir())
	putFile(t, ".gitignore", "*.log\n")
	putFile(t, "scoot.env", "A=b\n")
	r := wantInit(t, "--name", "finance_dw", "--format", "json")
	var compact bytes.Buffer
	if err := json.Compact(&compact, []byte(r.stdout)); err != nil {
		t.Fatalf("stdout is no JSON document: %v\n%s", err, r.stdout)
	}
	want := `{"project":"finance_dw","project_dir":".","created":["sources/","pipelines/","queries/","scoot_project.yaml"],` +
		`"changed":[".gitignore"],"kept":["scoot.env"],"env_vars":["SCOOT_DEV_USER","SCOOT_DEV_PASSWORD"],` +
		`"next_commands":["scoot validate","scoot doctor"]}`
	if compact.String() != want {
		t.Errorf("the document is\n%s\nwant\n%s", compact.String(), want)
	}

	r = wantInit(t, "warehouse", "--windows-auth", "--format=json")
	for _, want := range []string{`"env_vars":[]`, `"changed":[]`, `"kept":[]`, `"project_dir":"warehouse"`, `"scoot doctor --project-dir warehouse"`} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("the document does not hold %s:\n%s", want, r.stdout)
		}
	}
}

func TestInitUsageErrorsExitTwoAndWriteNothing(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"one", "two"}, `init takes one argument, found "two" as well`},
		{[]string{"one", "--windows-auth", "two"}, `init takes one argument, found "two" as well`},
		{[]string{""}, "the argument of init must not be empty"},
		{[]string{"one", "--name"}, "--name needs a value"},
		{[]string{"one", "--name", ""}, "--name needs a value"},
		{[]string{"one", "--format", "yaml"}, `--format is text or json, found "yaml"`},
		{[]string{"one", "--log-level", "loud"}, "--log-level is debug"},
		{[]string{"one", "--env-file", "x"}, `init has no flag "--env-file"`},
		{[]string{"one", "--project-dir", "x"}, `init has no flag "--project-dir"`},
	} {
		msg := wantOneErrorLine(t, withLocalEngine(append([]string{"init"}, c.args...)...))
		if !strings.Contains(msg, c.want) || !strings.HasSuffix(msg, "; see scoot --help for usage") {
			t.Errorf("%q: the message is %q, want a usage error that says %q", c.args, msg, c.want)
		}
	}
	wantTree(t, dir, nil)
}

// The image runs as a user of its own, and stops at a scoot.env it cannot
// read: the file is as readable as any other (the owner's ruling on #518).
func TestTheStarterProjectsEnvFileHasOrdinaryPermissions(t *testing.T) {
	under := t.TempDir()
	ordinary := filepath.Join(under, "ordinary")
	if err := os.WriteFile(ordinary, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	want, err := os.Stat(ordinary)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(under, "adventure_works")
	wantInit(t, dir)
	got, err := os.Stat(filepath.Join(dir, "scoot.env"))
	if err != nil {
		t.Fatal(err)
	}
	if got.Mode() != want.Mode() {
		t.Errorf("scoot.env has the mode %v, want %v", got.Mode(), want.Mode())
	}
}

// The project file is written last, so an init that failed on the way can be
// run again.
func TestAnInitThatCannotWriteLeavesNoProjectFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "adventure_works")
	if err := os.MkdirAll(filepath.Join(dir, ".gitignore"), 0o755); err != nil {
		t.Fatal(err)
	}
	msg := wantOneErrorLine(t, withLocalEngine("init", dir))
	if !strings.Contains(msg, "the starter project could not be written") || !strings.Contains(msg, ".gitignore") {
		t.Errorf("the message is %q, want it to name what could not be written", msg)
	}
	if _, there := tree(t, dir)["scoot_project.yaml"]; there {
		t.Error("the project file was written, so a second init would be refused")
	}

	file := filepath.Join(t.TempDir(), "a_file")
	putFile(t, file, "mine\n")
	if msg := wantOneErrorLine(t, withLocalEngine("init", file)); !strings.Contains(msg, "a_file") {
		t.Errorf("the message is %q, want it to name the file that stands where the directory should", msg)
	}
}

func TestHelpListsInit(t *testing.T) {
	help := run(fixedVersions, "--help").stdout
	for _, want := range []string{"\n  scoot init [DIR] ", "\n  --name NAME ", "\n  --windows-auth "} {
		if !strings.Contains(help, want) {
			t.Errorf("the help does not say %q", want)
		}
	}
}
