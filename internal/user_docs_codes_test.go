package internal_test

// The page of codes (spec #458, section 5; ticket #477): one table with a row
// for every code the engine declares, each with what it means and a link to
// the way out. The codes are read from the engine's declarations as
// TestEveryCodeOfTheEngineIsInASpec reads them, so a code that is declared
// and has no row fails here. The command line declares an event of its own,
// which a reader meets in the same log, so its declarations are read too.

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// codesPage is the page of codes.
const codesPage = "docs/reference/codes.md"

// docCode is one code and the kind of thing it is, as the page's second
// column names the kind.
type docCode struct{ code, kind string }

// codeKinds are the kinds of code the page has, by the Go type that declares
// them. A code of a pipeline is a block or a failure by the name of its
// constant.
var codeKinds = map[string]string{
	"ErrorCode":            "error",
	"SkipCode":             "skip",
	"WarningCode":          "warning",
	"CheckCode":            "check",
	"DoctorWarningCode":    "doctor warning",
	"DefinitionChangeCode": "definition change",
	"ReadReason":           "read reason",
	"FileReason":           "file reason",
	"EventKind":            "event",
}

// declaredCode reads one declaration, with the pattern of
// TestEveryCodeOfTheEngineIsInASpec; outside the engine's package the type
// has the package's name before it.
var declaredCode = regexp.MustCompile(`(?m)^\s*(?:const\s+)?(\w+)\s+(?:engine\.)?(\w*(?:Code|Kind|Reason))\s*=\s*"([a-z_]+)"`)

// codesDeclaredIn are the codes that a Go source declares.
func codesDeclaredIn(source string) (codes []docCode, unknown []string) {
	for _, m := range declaredCode.FindAllStringSubmatch(source, -1) {
		name, typ, code := m[1], m[2], m[3]
		kind, ok := codeKinds[typ]
		switch {
		case typ == "PipelineErrorCode" && strings.HasPrefix(name, "Block"):
			kind = "block"
		case typ == "PipelineErrorCode" && strings.HasPrefix(name, "Fail"):
			kind = "failure"
		case !ok:
			unknown = append(unknown, name+" "+typ)
			continue
		}
		codes = append(codes, docCode{code, kind})
	}
	return codes, unknown
}

// engineCodes are the codes that internal/engine declares, and those of the
// command line in internal/cli.
func engineCodes(t *testing.T) []docCode {
	t.Helper()
	var files []string
	for _, pkg := range []string{"engine", "cli"} {
		found, err := filepath.Glob(filepath.Join(pkg, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, found...)
	}
	var all []docCode
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		codes, unknown := codesDeclaredIn(string(text))
		for _, u := range unknown {
			t.Errorf("internal/%s declares %s, and the page of codes has no kind for that type", filepath.ToSlash(file), u)
		}
		all = append(all, codes...)
	}
	return all
}

// codeRow is a row of the page's table.
var codeRow = regexp.MustCompile("^\\| `([a-z_]+)` \\| ([a-z ]+) \\| (.*) \\| (.*) \\|$")

// codesPageProblems is what is wrong with a page of codes, given the codes
// that are declared.
func codesPageProblems(text string, declared []docCode) []string {
	var problems []string
	lines := strings.Split(text, "\n")

	// The page opens with its table: a title, one sentence, the table.
	var opening []string
	for _, line := range lines {
		if strings.TrimSpace(line) != "" {
			opening = append(opening, line)
		}
		if len(opening) == 3 {
			break
		}
	}
	if len(opening) < 3 || !strings.HasPrefix(opening[0], "# ") || strings.HasPrefix(opening[1], "|") || !strings.HasPrefix(opening[2], "| Code | Kind | What it means | The way out |") {
		problems = append(problems, "the page does not open with its table: a title, one sentence, then `| Code | Kind | What it means | The way out |`")
	}

	rows := map[docCode]int{}
	var order []docCode
	for _, line := range lines {
		if !strings.HasPrefix(line, "| `") {
			continue
		}
		m := codeRow.FindStringSubmatch(line)
		if m == nil {
			problems = append(problems, "not a row of a code, a kind, a meaning and a way out: "+line)
			continue
		}
		row := docCode{m[1], m[2]}
		rows[row]++
		order = append(order, row)
		where := "`" + row.code + "` (" + row.kind + ")"
		if rows[row] > 1 {
			problems = append(problems, where+" has more than one row")
		}
		if !slices.Contains(declared, row) {
			problems = append(problems, where+" has a row, and the engine declares no such code")
		}
		if strings.TrimSpace(m[3]) == "" {
			problems = append(problems, where+" has no meaning")
		}
		if !regexp.MustCompile(`\]\([^)]+\)`).MatchString(m[4]) {
			problems = append(problems, where+" links no way out")
		}
	}
	for _, d := range declared {
		if rows[d] == 0 {
			problems = append(problems, "the engine declares `"+d.code+"` ("+d.kind+"), and the page has no row for it")
		}
	}
	if !slices.IsSortedFunc(order, func(a, b docCode) int { return strings.Compare(a.code, b.code) }) {
		problems = append(problems, "the rows are not in the order of their codes")
	}
	return problems
}

func TestCodesAreReadFromTheEnginesDeclarations(t *testing.T) {
	codes, unknown := codesDeclaredIn(`
const (
	CodeNoProject ErrorCode = "no_project"
	// A comment.
	BlockKeyChanged PipelineErrorCode = "key_changed"
	FailLoadFailed  PipelineErrorCode = "load_failed"
	ReadFirstRun   ReadReason = "first_run"
	EventLog       EventKind = "log"
	LevelDebug Level = "debug"
	OtherThing OtherCode = "other"
)

const EventSignalReceived engine.EventKind = "signal_received"
`)
	want := []docCode{{"no_project", "error"}, {"key_changed", "block"}, {"load_failed", "failure"}, {"first_run", "read reason"}, {"log", "event"}, {"signal_received", "event"}}
	if !slices.Equal(codes, want) {
		t.Errorf("read %v, want %v", codes, want)
	}
	if !slices.Equal(unknown, []string{"OtherThing OtherCode"}) {
		t.Errorf("the types with no kind are %v", unknown)
	}
}

func TestCodesRuleFindsWhatAPageOfCodesLacks(t *testing.T) {
	declared := []docCode{{"column_added", "definition change"}, {"column_added", "read reason"}, {"no_project", "error"}}
	head := "# Codes\n\nFor anyone with a code.\n\n| Code | Kind | What it means | The way out |\n|---|---|---|---|\n"
	added := "| `column_added` | definition change | A column is new. | [Strategies](strategies.md) |\n"
	read := "| `column_added` | read reason | Every row is read. | [A watermark](watermark.md) |\n"
	project := "| `no_project` | error | No project is here. | [The files](project-layout.md) |\n"
	for _, c := range []struct {
		name, text, problem string
	}{
		{"every code has its row", head + added + read + project, ""},
		{"a code of two kinds has one row only", head + added + project, "the engine declares `column_added` (read reason), and the page has no row for it"},
		{"a code is missing", head + added + read, "the engine declares `no_project` (error), and the page has no row for it"},
		{"a row is of no declared code", head + added + read + "| `gone` | error | It went. | [x](y.md) |\n" + project, "`gone` (error) has a row, and the engine declares no such code"},
		{"a row is there twice", head + added + read + project + project, "`no_project` (error) has more than one row"},
		{"a row links no way out", head + added + read + "| `no_project` | error | No project is here. | Write one. |\n", "`no_project` (error) links no way out"},
		{"a row lacks a cell", head + added + read + "| `no_project` | error | No project is here. |\n", "not a row of a code, a kind, a meaning and a way out: | `no_project` | error | No project is here. |"},
		{"the rows are out of order", head + project + added + read, "the rows are not in the order of their codes"},
		{"prose stands before the table", "# Codes\n\nFor anyone with a code.\n\nMore prose.\n\n| Code | Kind | What it means | The way out |\n|---|---|---|---|\n" + added + read + project, "the page does not open with its table: a title, one sentence, then `| Code | Kind | What it means | The way out |`"},
	} {
		got := codesPageProblems(c.text, declared)
		switch {
		case c.problem == "" && len(got) != 0:
			t.Errorf("%s: %v", c.name, got)
		case c.problem != "" && !slices.Contains(got, c.problem):
			t.Errorf("%s: got %v, want %q", c.name, got, c.problem)
		}
	}
}

// The page of codes has a row for every code the engine declares, and for no
// other.
func TestThePageOfCodesHasEveryCodeTheEngineDeclares(t *testing.T) {
	declared := engineCodes(t)
	if len(declared) < 130 {
		t.Fatalf("found %d codes in internal/engine and internal/cli: the pattern no longer reads them", len(declared))
	}
	if !slices.Contains(declared, docCode{"signal_received", "event"}) {
		t.Errorf("the event of internal/cli was not read: the pattern no longer reads a declaration outside the engine's package")
	}
	for _, problem := range codesPageProblems(readDoc(t, codesPage), declared) {
		t.Error(problem)
	}
}
