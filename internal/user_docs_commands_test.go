package internal_test

// The commands reference (spec #458, section 5): a page for each command,
// docs/reference/scoot-<command>.md. A page opens with the table of the
// command's flags, and that table is held to the flags the CLI itself says
// the command takes: no line here names a flag, and the help text is not
// read.

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/cli"
	"github.com/druarnfield/scoot/internal/engine"
)

// commandPage is one command and what stands between its name and its flags
// on a command line.
type commandPage struct {
	command string
	// subcommands are the words that follow the command, each with flags of
	// its own; none where the command has no subcommand.
	subcommands []string
	// argument is true where the command's argument stands before its flags.
	argument bool
}

// commandPages are the commands the CLI has, each with a page.
var commandPages = []commandPage{
	{command: "init"},
	{command: "validate"},
	{command: "plan"},
	{command: "run"},
	{command: "status"},
	{command: "preview", argument: true},
	{command: "suggest", argument: true},
	{command: "files", subcommands: []string{"list", "forget", "accept"}, argument: true},
	{command: "doctor"},
}

func (c commandPage) path() string { return "docs/reference/scoot-" + c.command + ".md" }

// flagsTaken asks the CLI which flags the command takes, for each of its
// subcommands, or under "" where it has none.
func (c commandPage) flagsTaken(t *testing.T) map[string][]string {
	t.Helper()
	taken := map[string][]string{}
	subcommands := c.subcommands
	if len(subcommands) == 0 {
		subcommands = []string{""}
	}
	for _, sub := range subcommands {
		words := []string{c.command}
		if sub != "" {
			words = append(words, sub)
		}
		if c.argument {
			words = append(words, "a_pipeline")
		}
		flags, err := cli.Flags(words...)
		if err != nil {
			t.Fatalf("scoot %s: %v", strings.Join(words, " "), err)
		}
		if len(flags) == 0 {
			t.Fatalf("scoot %s: the CLI names no flag: a page held to none would pass", strings.Join(words, " "))
		}
		taken[sub] = flags
	}
	return taken
}

var codeSpan = regexp.MustCompile("`([^`]+)`")

// cellsOf are the cells of a table's row, or none where the line is no row.
func cellsOf(line string) []string {
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, "|") || !strings.HasSuffix(line, "|") {
		return nil
	}
	// A bar written \| stands in its cell.
	cells := strings.Split(strings.ReplaceAll(line[1:len(line)-1], `\|`, "\x00"), "|")
	for i := range cells {
		cells[i] = strings.TrimSpace(strings.ReplaceAll(cells[i], "\x00", "|"))
	}
	return cells
}

// openingTable is the lines of the table a page opens with: the page is its
// title, one paragraph of one line that starts with "For ", and the table.
// It is empty where the page opens with anything else.
func openingTable(text string) []string {
	lines := strings.Split(text, "\n")
	if len(lines) < 6 || !strings.HasPrefix(lines[0], "# ") || lines[1] != "" ||
		!strings.HasPrefix(lines[2], "For ") || lines[3] != "" {
		return nil
	}
	var table []string
	for _, line := range lines[4:] {
		if cellsOf(line) == nil {
			break
		}
		table = append(table, line)
	}
	return table
}

// pageFlags are the flags of a page's opening table: each row's first cell
// names a flag, and its other names, as code, and the flag is the first word
// of each. Where the command has subcommands the second cell names, as code,
// those that take the flag. The result is by subcommand, as flagsTaken's.
func pageFlags(text string, subcommands []string) map[string][]string {
	flags := map[string][]string{}
	for _, row := range openingTable(text) {
		cells := cellsOf(row)
		if len(cells) < 2 || !strings.HasPrefix(cells[0], "`-") {
			continue
		}
		takenBy := []string{""}
		if len(subcommands) > 0 {
			takenBy = nil
			for _, m := range codeSpan.FindAllStringSubmatch(cells[1], -1) {
				takenBy = append(takenBy, m[1])
			}
		}
		for _, m := range codeSpan.FindAllStringSubmatch(cells[0], -1) {
			name, _, _ := strings.Cut(m[1], " ")
			for _, sub := range takenBy {
				flags[sub] = append(flags[sub], name)
			}
		}
	}
	return flags
}

// commandPageProblems is what is wrong with a command's page, given the
// flags the command takes.
func commandPageProblems(page, text string, taken map[string][]string) []string {
	var problems []string
	if len(openingTable(text)) == 0 {
		return []string{page + ": the page does not open with its title, one line that starts with \"For \" and the table of its flags"}
	}
	var subcommands []string
	for sub := range taken {
		if sub != "" {
			subcommands = append(subcommands, sub)
		}
	}
	slices.Sort(subcommands)
	on := pageFlags(text, subcommands)
	for sub := range on {
		if _, known := taken[sub]; !known {
			problems = append(problems, fmt.Sprintf("%s: its table names `%s`, which is no subcommand of the command", page, sub))
		}
	}
	format := false
	for sub, flags := range taken {
		of := "the command"
		if sub != "" {
			of = "`" + sub + "`"
		}
		for _, flag := range flags {
			format = format || flag == "--format"
			if !slices.Contains(on[sub], flag) {
				problems = append(problems, fmt.Sprintf("%s: %s takes %s, and the page's table has no such row", page, of, flag))
			}
		}
		for _, flag := range on[sub] {
			if !slices.Contains(flags, flag) {
				problems = append(problems, fmt.Sprintf("%s: the page's table gives %s the flag %s, which it does not take", page, of, flag))
			}
			if n := len(slices.DeleteFunc(slices.Clone(on[sub]), func(f string) bool { return f != flag })); n > 1 {
				problems = append(problems, fmt.Sprintf("%s: the page's table gives %s the flag %s %d times", page, of, flag, n))
			}
		}
	}
	headings := docAnchors(text)
	if !headings["exit-codes"] {
		problems = append(problems, page+": the page has no heading \"Exit codes\"")
	}
	if format && !headings["the-json-document"] {
		problems = append(problems, page+": the command takes --format, and the page has no heading \"The JSON document\"")
	}
	slices.Sort(problems)
	return slices.Compact(problems)
}

func TestCommandPageRuleFindsAFlagThePageLacks(t *testing.T) {
	page := func(rows ...string) string {
		return "# scoot made-up\n\nFor the operator: every flag.\n\n| Flag | Meaning |\n|---|---|\n" +
			strings.Join(rows, "\n") + "\n\n## Exit codes\n\n## The JSON document\n"
	}
	taken := map[string][]string{"": {"--environment", "--format", "-e"}}
	for name, c := range map[string]struct {
		text  string
		taken map[string][]string
		want  []string
	}{
		"every flag": {page("| `--environment NAME`, `-e NAME` | One |", "| `--format text\\|json` | Two |"), taken, nil},
		"a flag the page lacks": {
			page("| `--environment NAME`, `-e NAME` | One |"), taken,
			[]string{"p: the command takes --format, and the page's table has no such row"},
		},
		"a flag named in prose only": {
			page("| `--environment NAME`, `-e NAME` | One |") + "\n`--format` is text or json.\n", taken,
			[]string{"p: the command takes --format, and the page's table has no such row"},
		},
		"a short name the page lacks": {
			page("| `--environment NAME` | One |", "| `--format text\\|json` | Two |"), taken,
			[]string{"p: the command takes -e, and the page's table has no such row"},
		},
		"a flag the command does not take": {
			page("| `--environment NAME`, `-e NAME` | One |", "| `--format text\\|json` | Two |", "| `--sweep` | Three |"), taken,
			[]string{"p: the page's table gives the command the flag --sweep, which it does not take"},
		},
		"a flag twice": {
			page("| `--environment NAME`, `-e NAME` | One |", "| `--format text\\|json` | Two |", "| `--format json` | Three |"), taken,
			[]string{"p: the page's table gives the command the flag --format 2 times"},
		},
		"prose before the table": {
			"# scoot made-up\n\nFor the operator: every flag.\n\nIt checks.\n\n| Flag | Meaning |\n|---|---|\n| `--format` | One |\n", taken,
			[]string{"p: the page does not open with its title, one line that starts with \"For \" and the table of its flags"},
		},
		"no exit codes and no document": {
			"# scoot made-up\n\nFor the operator: every flag.\n\n| Flag | Meaning |\n|---|---|\n| `--environment NAME`, `-e NAME` | One |\n| `--format text\\|json` | Two |\n", taken,
			[]string{
				"p: the command takes --format, and the page has no heading \"The JSON document\"",
				"p: the page has no heading \"Exit codes\"",
			},
		},
		"subcommands": {
			page("| `--file NAME...` | `list`, `forget` | One |", "| `--dry-run` | `forget` | Two |"),
			map[string][]string{"list": {"--file"}, "forget": {"--dry-run", "--file"}}, nil,
		},
		"a subcommand's flag the page gives to another": {
			page("| `--file NAME...` | `list`, `forget` | One |", "| `--dry-run` | `list` | Two |"),
			map[string][]string{"list": {"--file"}, "forget": {"--dry-run", "--file"}},
			[]string{
				"p: `forget` takes --dry-run, and the page's table has no such row",
				"p: the page's table gives `list` the flag --dry-run, which it does not take",
			},
		},
		"a subcommand there is not": {
			page("| `--file NAME...` | `list`, `forget`, `drop` | One |", "| `--dry-run` | `forget` | Two |"),
			map[string][]string{"list": {"--file"}, "forget": {"--dry-run", "--file"}},
			[]string{"p: its table names `drop`, which is no subcommand of the command"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			if got := commandPageProblems("p", c.text, c.taken); !slices.Equal(got, c.want) {
				t.Errorf("problems:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(c.want, "\n"))
			}
		})
	}
}

// The CLI answers for a command and refuses what is none: a list of flags
// that came back for anything would hold no page.
func TestTheCLISaysWhichFlagsACommandTakes(t *testing.T) {
	got, err := cli.Flags("validate")
	want := []string{"--format", "--log-format", "--log-level", "--project-dir"}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("the flags of validate are %v (%v), want %v", got, err, want)
	}
	for _, words := range [][]string{{}, {"frobnicate"}, {"files"}, {"files", "drop", "a_pipeline"}, {"files", "list"}, {"preview"}, {"--version"}, {"--help"}} {
		if got, err := cli.Flags(words...); err == nil {
			t.Errorf("the flags of %q are %v, want an error: it is no command that reached its flags", words, got)
		}
	}
}

func TestEveryCommandsPageHasEveryFlagTheCommandTakes(t *testing.T) {
	for _, c := range commandPages {
		taken := c.flagsTaken(t)
		text, err := os.ReadFile(filepath.Join("..", c.path()))
		if err != nil {
			t.Errorf("%s: scoot %s has no page: %v", c.path(), c.command, err)
			continue
		}
		for _, problem := range commandPageProblems(c.path(), string(text), taken) {
			t.Error(problem)
		}
	}
}

// A page named as a command's page is one of a command above.
func TestEveryPageNamedForACommandIsHeld(t *testing.T) {
	var held []string
	for _, c := range commandPages {
		held = append(held, c.path())
	}
	found := 0
	for _, page := range modePages(t) {
		if !strings.HasPrefix(page, "docs/reference/scoot-") {
			continue
		}
		found++
		if !slices.Contains(held, page) {
			t.Errorf("%s: no command of commandPages has this page, so no test holds its flags", page)
		}
	}
	if found != len(commandPages) {
		t.Errorf("found %d pages docs/reference/scoot-*.md, want %d", found, len(commandPages))
	}
}

// sectionOf is the lines of a page under a heading of the second level, up
// to the next such heading.
func sectionOf(text, heading string) []string {
	var section []string
	in := false
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "## ") {
			in = line == "## "+heading
			continue
		}
		if in {
			section = append(section, line)
		}
	}
	return section
}

// commandDocuments are the commands that print a JSON document, each with
// the engine's type of it: the type's json tags are the document's members
// (ADR 0007).
var commandDocuments = map[string]reflect.Type{
	"init":     reflect.TypeFor[engine.InitResult](),
	"validate": reflect.TypeFor[engine.ValidateResult](),
	"plan":     reflect.TypeFor[engine.PlanResult](),
	"status":   reflect.TypeFor[engine.StatusResult](),
	"preview":  reflect.TypeFor[engine.PreviewResult](),
	"suggest":  reflect.TypeFor[engine.SuggestResult](),
	"files":    reflect.TypeFor[engine.FilesListResult](),
	"doctor":   reflect.TypeFor[engine.DoctorResult](),
}

// jsonMembers are the json tags of a type: those of the type itself, and
// with them those of every type it holds.
func jsonMembers(typ reflect.Type) (own, all []string) {
	seen := map[reflect.Type]bool{}
	var walk func(t reflect.Type, top bool)
	walk = func(t reflect.Type, top bool) {
		for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice || t.Kind() == reflect.Array || t.Kind() == reflect.Map {
			t = t.Elem()
		}
		if t.Kind() != reflect.Struct || seen[t] {
			return
		}
		seen[t] = true
		for i := range t.NumField() {
			field := t.Field(i)
			name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
			if field.Anonymous && name == "" {
				walk(field.Type, top)
				continue
			}
			if name == "" || name == "-" {
				continue
			}
			if top {
				own = append(own, name)
			}
			all = append(all, name)
			walk(field.Type, false)
		}
	}
	walk(typ, true)
	return own, all
}

// documentProblems is what is wrong with the tables under a page's heading
// "The JSON document", given the members the document itself has and those
// of everything it holds: a row's first cell names members as code, and
// each is one; and every member of the document itself has a row.
func documentProblems(page, text string, own, all []string) []string {
	var problems, named []string
	for _, line := range sectionOf(text, "The JSON document") {
		cells := cellsOf(line)
		if len(cells) < 2 {
			continue
		}
		for _, m := range codeSpan.FindAllStringSubmatch(cells[0], -1) {
			named = append(named, m[1])
			if !slices.Contains(all, m[1]) {
				problems = append(problems, fmt.Sprintf("%s: the table of its JSON document has a row for `%s`, and the document has no such member", page, m[1]))
			}
		}
	}
	for _, member := range own {
		if !slices.Contains(named, member) {
			problems = append(problems, fmt.Sprintf("%s: the JSON document has the member `%s`, and the page's table has no row for it", page, member))
		}
	}
	return problems
}

func TestDocumentRuleFindsAMemberThatIsNone(t *testing.T) {
	type inner struct {
		Code string `json:"code"`
	}
	type document struct {
		Project string  `json:"project"`
		Rows    *int    `json:"target_rows,omitempty"`
		Blocks  []inner `json:"blocks"`
		Unnamed string
		Hidden  string `json:"-"`
	}
	own, all := jsonMembers(reflect.TypeFor[document]())
	if want := []string{"project", "target_rows", "blocks"}; !slices.Equal(own, want) {
		t.Fatalf("the members of the document are %v, want %v", own, want)
	}
	if want := []string{"project", "target_rows", "blocks", "code"}; !slices.Equal(all, want) {
		t.Fatalf("the members of the document and of what it holds are %v, want %v", all, want)
	}
	page := func(rows ...string) string {
		return "# scoot made-up\n\n## Exit codes\n\n| Code | When |\n|---|---|\n| `nothing` | Not read |\n\n## The JSON document\n\n| Member | Holds |\n|---|---|\n" +
			strings.Join(rows, "\n") + "\n\n## Another\n\n| `not_read` | Not read |\n"
	}
	for name, c := range map[string]struct {
		text string
		want []string
	}{
		"every member":                 {page("| `project`, `target_rows` | Two, or `null` |", "| `blocks` | Each with `anything` |", "| `code` | Its code |"), nil},
		"a member the document lacks":  {page("| `project`, `target_row` | Two |", "| `target_rows`, `blocks` | More |"), []string{"p: the table of its JSON document has a row for `target_row`, and the document has no such member"}},
		"a member the page lacks":      {page("| `project` | One |", "| `blocks` | More |"), []string{"p: the JSON document has the member `target_rows`, and the page's table has no row for it"}},
		"a member named in prose only": {page("| `project` | One |", "| `blocks` | More |") + "\n`target_rows` is a number.\n", []string{"p: the JSON document has the member `target_rows`, and the page's table has no row for it"}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := documentProblems("p", c.text, own, all); !slices.Equal(got, c.want) {
				t.Errorf("problems:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(c.want, "\n"))
			}
		})
	}
}

// The members a commands page names for its JSON document are members of the
// engine's type for it, and the page has a row for each member of the
// document itself.
func TestEveryCommandsPageNamesTheMembersOfItsDocument(t *testing.T) {
	for _, c := range commandPages {
		typ, prints := commandDocuments[c.command]
		headed := docAnchors(readDoc(t, c.path()))["the-json-document"]
		switch {
		case !prints && headed:
			t.Errorf("%s: the page has a heading \"The JSON document\", and commandDocuments has no type for the command", c.path())
			continue
		case !prints:
			continue
		}
		own, all := jsonMembers(typ)
		if len(own) < 3 {
			t.Fatalf("%s: %v has %d members: its json tags are no longer read", c.path(), typ, len(own))
		}
		for _, problem := range documentProblems(c.path(), readDoc(t, c.path()), own, all) {
			t.Error(problem)
		}
	}
}

// exitRow is the second cell of the row of a page's table of exit codes for
// one code, or "" where the table has no such row.
func exitRow(text, code string) string {
	for _, line := range sectionOf(text, "Exit codes") {
		if cells := cellsOf(line); len(cells) == 2 && cells[0] == code {
			return cells[1]
		}
	}
	return ""
}

// exitTwoNames are the codes that are particular to a command among those
// it exits 2 with, as its engine operation returns them: the row for 2 names
// them, and sends the reader to the page of codes for any other.
var exitTwoNames = map[string][]string{
	"init":     {"project_exists"},
	"validate": {"no_project"},
	"plan":     {"invalid_project", "no_project", "missing_env_var", "unknown_environment", "environment_unreachable", "selector_matches_nothing", "empty_selection", "reread_refused", "sweep_refused", "state_schema_newer", "state_schema_older"},
	"run":      {"invalid_project", "no_project", "missing_env_var", "unknown_environment", "environment_unreachable", "selector_matches_nothing", "empty_selection", "reread_refused", "sweep_refused", "state_schema_newer", "state_unwritable"},
	"status":   {"invalid_project", "no_project", "missing_env_var", "unknown_environment", "environment_unreachable", "unknown_run", "unknown_pipeline", "selector_matches_nothing", "empty_selection", "state_schema_newer", "state_schema_older"},
	"preview":  {"invalid_project", "no_project", "missing_env_var", "unknown_pipeline", "preview_refused"},
	"suggest":  {"invalid_project", "no_project", "missing_env_var", "unknown_pipeline", "suggest_refused"},
	"files":    {"invalid_project", "no_project", "missing_env_var", "unknown_environment", "environment_unreachable", "unknown_pipeline", "files_refused", "target_lock_held", "source_unreachable", "state_schema_newer", "state_schema_older", "state_unwritable"},
	"doctor":   {"invalid_project", "no_project", "unknown_environment"},
}

// exitTwoProblems is what is wrong with the row for exit code 2 of a
// command's page, given the codes it is to name.
func exitTwoProblems(page, text string, names []string) []string {
	row := exitRow(text, "2")
	if row == "" {
		return []string{page + ": its table of exit codes has no row for 2"}
	}
	var problems []string
	for _, code := range names {
		if !strings.Contains(row, "`"+code+"`") {
			problems = append(problems, fmt.Sprintf("%s: the row for exit code 2 does not name `%s`", page, code))
		}
	}
	if !strings.Contains(row, "any other error") || !strings.Contains(row, "](codes.md)") {
		problems = append(problems, page+": the row for exit code 2 does not end with any other error and a link to the page of codes, so it reads as the whole list")
	}
	return problems
}

func TestExitTwoRuleFindsARowThatReadsAsTheWholeList(t *testing.T) {
	page := func(row string) string {
		return "# scoot made-up\n\n## Exit codes\n\n| Code | When |\n|---|---|\n| 0 | Done |\n" + row + "\n\n## The JSON document\n\n| 2 | Not read |\n"
	}
	names := []string{"no_project", "unknown_run"}
	for name, c := range map[string]struct {
		text string
		want []string
	}{
		"each code and the link": {page("| 2 | Nothing was shown: no project (`no_project`), a run that is not recorded (`unknown_run`), or any other error: [the codes](codes.md) has each |"), nil},
		"a code is not named":    {page("| 2 | Nothing was shown: no project (`no_project`), or any other error: [the codes](codes.md) has each |"), []string{"p: the row for exit code 2 does not name `unknown_run`"}},
		"a closed list":          {page("| 2 | Nothing was shown: no project (`no_project`) or a run that is not recorded (`unknown_run`) |"), []string{"p: the row for exit code 2 does not end with any other error and a link to the page of codes, so it reads as the whole list"}},
		"no row":                 {page("| 1 | A problem |"), []string{"p: its table of exit codes has no row for 2"}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := exitTwoProblems("p", c.text, names); !slices.Equal(got, c.want) {
				t.Errorf("problems:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(c.want, "\n"))
			}
		})
	}
}

// The row for exit code 2 of each commands page names the codes particular
// to the command and is no closed list.
func TestEveryCommandsPageSendsExitTwoToThePageOfCodes(t *testing.T) {
	for _, c := range commandPages {
		names, ok := exitTwoNames[c.command]
		if !ok {
			t.Errorf("%s: exitTwoNames has no codes for the command", c.path())
			continue
		}
		for _, problem := range exitTwoProblems(c.path(), readDoc(t, c.path()), names) {
			t.Error(problem)
		}
	}
}

// A run that was stopped half way exits 2 with pipelines loaded before the
// stop: the page of scoot run does not say that nothing was run, and links
// the page that says what a run and a migration do when they meet.
func TestTheRunPageSaysARunStoppedHalfWayExitsTwo(t *testing.T) {
	text := readDoc(t, "docs/reference/scoot-run.md")
	row := exitRow(text, "2")
	if strings.Contains(row, "Nothing was run") {
		t.Errorf("the row for exit code 2 says \"Nothing was run\": a run stopped by state_schema_newer or state_unwritable exits 2 after earlier pipelines loaded")
	}
	if !strings.Contains(row, "was stopped before its end") {
		t.Errorf("the row for exit code 2 does not say that a run that was stopped before its end exits 2: %q", row)
	}
	// The page is renamed in the same pass: either name is the link.
	if !strings.Contains(row, "scoots-records.md#when-a-run-and-a-migration-meet") && !strings.Contains(row, "state-schema.md#when-a-run-and-a-migration-meet") {
		t.Errorf("the row for exit code 2 does not link \"When a run and a migration meet\"")
	}
	if row := exitRow(text, "1"); !strings.Contains(row, "ran to its end") {
		t.Errorf("the row for exit code 1 does not say the run ran to its end: %q", row)
	}
}
