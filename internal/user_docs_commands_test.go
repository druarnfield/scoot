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
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/cli"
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
