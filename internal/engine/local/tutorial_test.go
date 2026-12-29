package local_test

// The tutorial (spec #458, section 3; issue #479): its project, the files in
// docs/tutorials/first-csv-file, is driven in-process against the container
// SQL Server by the commands its page gives, in the page's order. The test
// holds the rows in the target and the output the page shows.
//
// The commands go through the command line's own App, with the engine
// behind it, since what the page shows is what a command prints.

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/cli"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

const (
	tutorialPage    = "../../../docs/tutorials/load-your-first-csv-file.md"
	tutorialProject = "../../../docs/tutorials/first-csv-file"
	// tutorialDatabase is the database the page has its reader make.
	tutorialDatabase = "adventure_works"
)

// tutorialCommand is a command the page gives scoot, and the output the page
// shows below it.
type tutorialCommand struct {
	args  []string
	shown string
}

var fence = regexp.MustCompile("(?s)```([a-z]*)\n(.*?)```")

// tutorialCommands are the commands a page gives scoot, in its order: each
// line of a block of shell that starts with the word scoot. What the page
// shows of a command is the block of text that follows its own block.
func tutorialCommands(page string) []tutorialCommand {
	var commands []tutorialCommand
	awaiting := false
	for _, m := range fence.FindAllStringSubmatch(page, -1) {
		switch lang, body := m[1], m[2]; {
		case lang == "sh":
			awaiting = false
			for _, line := range strings.Split(body, "\n") {
				if args, is := strings.CutPrefix(line, "scoot "); is {
					commands = append(commands, tutorialCommand{args: strings.Fields(args)})
					awaiting = true
				}
			}
		case lang == "text" && awaiting:
			commands[len(commands)-1].shown = body
			awaiting = false
		}
	}
	return commands
}

var (
	logTime    = regexp.MustCompile(`\d{4}-\d\d-\d\d[T ]\d\d:\d\d:\d\dZ?`)
	runIDShown = regexp.MustCompile(`[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}`)
	took       = regexp.MustCompile(`\d+(\.\d+)? (ms|s)\b`)
	spaces     = regexp.MustCompile(` +`)
)

// settled is a command's output with what differs from one run to the next
// made the same: a time, the id of a run and how long a thing took. The
// spaces that pad a column are made one, since a column is as wide as its
// widest value, and the name of the database is one of them.
func settled(output string) string {
	output = logTime.ReplaceAllString(output, "<time>")
	output = runIDShown.ReplaceAllString(output, "<run>")
	output = took.ReplaceAllString(output, "<took>")
	var lines []string
	for _, line := range strings.Split(strings.TrimRight(output, "\n"), "\n") {
		lines = append(lines, strings.TrimRight(spaces.ReplaceAllString(line, " "), " "))
	}
	return strings.Join(lines, "\n")
}

func TestTutorialCommandsAreReadFromThePage(t *testing.T) {
	page := "# A page\n\n```sh\ndocker run -d server\n```\n\n```text\nan id\n```\n\n```sh\nmkdir a\nscoot --version\n```\n\n```text\nscoot 1.2.3\n```\n\n" +
		"```yaml\n# sources/a.yaml\ntype: local\n```\n\n```sh\nscoot preview orders --records 1\n```\n\nYou see:\n\n```text\nPreview of orders\n```\n\n" +
		"```sh\nscoot run\n```\n\n```sh\ndocker rm server\n```\n\n```text\nserver\n```\n"
	got := tutorialCommands(page)
	want := []tutorialCommand{
		{[]string{"--version"}, "scoot 1.2.3\n"},
		{[]string{"preview", "orders", "--records", "1"}, "Preview of orders\n"},
		{[]string{"run"}, ""},
	}
	if len(got) != len(want) {
		t.Fatalf("%d commands, want %d: %v", len(got), len(want), got)
	}
	for i := range want {
		if !slices.Equal(got[i].args, want[i].args) || got[i].shown != want[i].shown {
			t.Errorf("command %d is %v showing %q, want %v showing %q", i+1, got[i].args, got[i].shown, want[i].args, want[i].shown)
		}
	}
	a := "2026-12-29T05:19:44Z INFO - run 01a2c03d-734b-739d-9080-e66ebeb70508 succeeded in 2.0 s: 1 succeeded\norders  succeeded  2026-12-29 05:19:46  1.3 s     0   \n"
	b := "2027-01-02T11:00:01Z INFO - run 01a2c03d-81d8-7cd1-be4b-fae0a57af73f succeeded in 461 ms: 1 succeeded\norders succeeded 2027-01-02 11:00:01 12 ms 0\n"
	if settled(a) != settled(b) {
		t.Errorf("two runs of one command differ once settled:\n%s\n%s", settled(a), settled(b))
	}
	if c := strings.Replace(b, "1 succeeded", "1 failed", 1); settled(a) == settled(c) {
		t.Error("an output with another outcome is the same once settled")
	}
	if c := strings.Replace(b, " 0\n", " 500\n", 1); settled(a) == settled(c) {
		t.Error("an output with another count of rows is the same once settled")
	}
}

// replaceLine puts a line of a project's file in the place of another, which
// the file must have once.
func replaceLine(t *testing.T, dir, file, old, with string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(file))
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(data), old+"\n"); n != 1 {
		t.Fatalf("%s has the line %q %d times, want once", file, old, n)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(data), old+"\n", with+"\n", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestTutorialProjectLoadsItsDataFileOnceAsItsPageShows(t *testing.T) {
	// A database of the test's own: the page's plan is of a database scoot
	// has never loaded into, and its project and target have fixed names.
	db := testdb.NewDatabase(t)
	server, _ := testdb.MSSQL("")

	// The project is the repo's files, copied. Three things are the
	// reader's own machine and are put right for this one: where the SQL
	// Server is, the database's name, and the folder the image mounts.
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(tutorialProject)); err != nil {
		t.Fatal(err)
	}
	replaceLine(t, dir, "scoot_project.yaml", "    host: localhost", "    host: "+server.Host+"\n    port: "+strconv.Itoa(server.Port))
	replaceLine(t, dir, "scoot_project.yaml", "    database: "+tutorialDatabase, "    database: "+db.Database())
	replaceLine(t, dir, "scoot_project.yaml", "    user: sa", "    user: "+server.User)
	replaceLine(t, dir, "sources/adventure_works.yaml", "root: /project/data", "root: "+filepath.ToSlash(filepath.Join(dir, "data")))
	vars := map[string]string{"TUTORIAL_SQL_PASSWORD": server.Password}

	scoot := func(args ...string) (code int, stdout, stderr string) {
		var out, errs bytes.Buffer
		app := cli.App{
			Stdout: &out, Stderr: &errs, LookupEnv: env(vars), Versions: local.Versions,
			Engine: func(opts engine.Options) engine.Engine { return local.New(opts) },
		}
		code = app.Run(context.Background(), append(args, "--project-dir", dir))
		return code, out.String(), errs.String()
	}
	orders := func() string {
		rows, err := db.Query(context.Background(), `SELECT CONCAT(COUNT(*), N' orders, total due ', SUM(total_due), N', first ',
	MIN(CONCAT(sales_order_id, N' ', CONVERT(nvarchar(10), order_date, 23), N' ', sales_order_number, N' ', customer_id, N' ', total_due)))
FROM sales.orders`)
		if err != nil {
			t.Fatal(err)
		}
		return mssql.String(rows[0][0])
	}

	// The commands are the page's own, and the page gives the ones the
	// ticket names, in this order. --version is of the image, which this
	// test does not run.
	commands := tutorialCommands(readFile(t, tutorialPage))
	var given []string
	for _, c := range commands {
		given = append(given, strings.Join(c.args, " "))
	}
	want := []string{"--version", "validate", "preview sales_orders --records 1", "plan", "run", "run", "status"}
	if !slices.Equal(given, want) {
		t.Fatalf("the page gives scoot the commands %q, want %q", given, want)
	}

	const loaded = "500 orders, total due 4774695.0497, first 43659 2022-05-30 SO43659 29825 23153.2339"
	runs := 0
	for _, c := range commands[1:] {
		name := strings.Join(c.args, " ")
		code, stdout, stderr := scoot(c.args...)
		if code != 0 {
			t.Fatalf("scoot %s exited %d:\n%s%s", name, code, stdout, stderr)
		}
		// run writes log lines to stderr and nothing to stdout, and every
		// other command of the page its result to stdout.
		printed := stdout
		if c.args[0] == "run" {
			printed = stderr
			runs++
			if stdout != "" {
				t.Errorf("scoot run printed to stdout: %q", stdout)
			}
		}
		printed = strings.ReplaceAll(printed, db.Database(), tutorialDatabase)
		if c.shown == "" {
			t.Errorf("the page shows no output below scoot %s", name)
		} else if got, shown := settled(printed), settled(c.shown); got != shown {
			t.Errorf("scoot %s printed:\n%s\n\nand the page shows:\n%s", name, got, shown)
		}
		// The first run loads the file's 500 orders, and the second loads
		// nothing: the target holds them once.
		if c.args[0] == "run" {
			if got := orders(); got != loaded {
				t.Errorf("after run %d the target holds %s, want %s", runs, got, loaded)
			}
			if again := runs == 2; again != strings.Contains(printed, "no new data file") {
				t.Errorf("run %d printed:\n%s", runs, printed)
			}
		}
	}
	if got := fmt.Sprint(mustQuery(t, db, "SELECT COUNT(*) FROM _scoot.loaded_files")); got != "[[1]]" {
		t.Errorf("scoot's list of loaded files has %s rows, want the one data file", got)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func mustQuery(t *testing.T, db *testdb.OwnDatabase, tsql string) [][]any {
	t.Helper()
	rows, err := db.Query(context.Background(), tsql)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}
