package internal_test

// The page of variables (spec #458, section 5): its opening table has a row
// for every environment variable that scoot itself reads. They are read from
// the declarations of internal/engine and internal/cli, where each is a
// constant whose name starts with Env.

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const variablesPage = "docs/reference/variables.md"

// declaredVariable is the declaration of a variable scoot reads.
var declaredVariable = regexp.MustCompile(`(?m)^\s*(?:const\s+)?Env\w+\s*=\s*"([A-Z_]+)"`)

// variablesDeclared are the variables that the engine and the command line
// declare, but those of a build that only tests make (a file with a build
// constraint) and those of test files.
func variablesDeclared(t *testing.T) []string {
	t.Helper()
	var variables []string
	for _, pkg := range []string{"engine", "cli"} {
		files, err := filepath.Glob(filepath.Join(pkg, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			text, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if strings.HasSuffix(file, "_test.go") || strings.HasPrefix(string(text), "//go:build") {
				continue
			}
			for _, m := range declaredVariable.FindAllStringSubmatch(string(text), -1) {
				variables = append(variables, m[1])
			}
		}
	}
	slices.Sort(variables)
	return variables
}

// variablesPageProblems is each declared variable that the first cell of no
// row of the page's opening table names as code.
func variablesPageProblems(text string, declared []string) []string {
	var named, problems []string
	for _, row := range openingTable(text) {
		if cells := cellsOf(row); len(cells) > 1 {
			for _, m := range codeSpan.FindAllStringSubmatch(cells[0], -1) {
				named = append(named, m[1])
			}
		}
	}
	if len(named) == 0 {
		return []string{"the page does not open with its title, one line that starts with \"For \" and the table of the variables"}
	}
	for _, variable := range declared {
		if !slices.Contains(named, variable) {
			problems = append(problems, "scoot reads `"+variable+"`, and the page's table has no row for it")
		}
	}
	for _, variable := range named {
		if !slices.Contains(declared, variable) {
			problems = append(problems, "the page's table has a row for `"+variable+"`, which scoot does not declare")
		}
	}
	return problems
}

func TestVariablesRuleFindsAVariableThePageLacks(t *testing.T) {
	head := "# The variables\n\nFor the operator: the variables.\n\n| Variable | Described |\n|---|---|\n"
	declared := []string{"NO_COLOR", "SCOOT_TEMP_DIR"}
	for _, c := range []struct {
		name, text string
		want       []string
	}{
		{"every variable", head + "| `SCOOT_TEMP_DIR`, `NO_COLOR` | Both |\n", nil},
		{"a variable the page lacks", head + "| `SCOOT_TEMP_DIR` | One |\n", []string{"scoot reads `NO_COLOR`, and the page's table has no row for it"}},
		{"a variable named in prose only", head + "| `SCOOT_TEMP_DIR` | One |\n\n`NO_COLOR` turns colour off.\n", []string{"scoot reads `NO_COLOR`, and the page's table has no row for it"}},
		{"a variable scoot does not read", head + "| `SCOOT_TEMP_DIR`, `NO_COLOR` | Both |\n| `SCOOT_GONE` | Gone |\n", []string{"the page's table has a row for `SCOOT_GONE`, which scoot does not declare"}},
		{"no table", "# The variables\n\nFor the operator.\n\nProse.\n", []string{"the page does not open with its title, one line that starts with \"For \" and the table of the variables"}},
	} {
		if got := variablesPageProblems(c.text, declared); !slices.Equal(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestThePageOfVariablesHasEveryVariableScootReads(t *testing.T) {
	declared := variablesDeclared(t)
	for _, known := range []string{"SCOOT_ENVIRONMENT", "SCOOT_TEMP_DIR", "SSL_CERT_FILE"} {
		if !slices.Contains(declared, known) {
			t.Fatalf("the declarations read are %v, without %s: the pattern no longer reads them", declared, known)
		}
	}
	for _, problem := range variablesPageProblems(readDoc(t, variablesPage), declared) {
		t.Error(problem)
	}
}
