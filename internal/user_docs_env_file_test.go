package internal_test

// The env file in the docs (ticket #507): the reference describes the file,
// each command that takes --env-file sends its reader there, and the install
// guide has one file serve the image and the binary.

import (
	"slices"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/cli"
)

const envFileSection = "variables.md#the-env-file"

func TestEveryCommandThatTakesEnvFileSendsItsReaderToTheEnvFile(t *testing.T) {
	for _, c := range commandPages {
		takes := false
		for _, flags := range c.flagsTaken(t) {
			takes = takes || slices.Contains(flags, "--env-file")
		}
		if want := c.command != "validate" && c.command != "init"; takes != want {
			t.Errorf("scoot %s takes --env-file: %t, want %t", c.command, takes, want)
		}
		text := readDoc(t, c.path())
		if !strings.Contains(text, envFileSection) {
			t.Errorf("%s does not link %s", c.path(), envFileSection)
		}
		if row := exitRow(text, "2"); takes && !strings.Contains(row, "env file that cannot be read") {
			t.Errorf("%s: the row for exit code 2 does not name an env file that cannot be read", c.path())
		}
	}
}

func TestThePageOfVariablesDescribesTheEnvFile(t *testing.T) {
	section := strings.Join(sectionOf(readDoc(t, variablesPage), "The env file"), "\n")
	for _, want := range []string{
		"`" + cli.EnvFileName + "`", "`--env-file PATH`", "The shell's value wins", "An empty value counts as unset",
		"a line that cannot be read", "is set in neither the shell nor the env file", "`validate`", "`private_key`", "`***`",
	} {
		if !strings.Contains(section, want) {
			t.Errorf("%s: the section on the env file does not say %q", variablesPage, want)
		}
	}
	if literal := strings.Join(sectionOf(readDoc(t, variablesPage), "A dev environment with its addresses written in"), "\n"); !strings.Contains(literal, "password: {env: ") || strings.Contains(literal, "host: {env: ") {
		t.Errorf("%s: want an environment with a literal host and a password by reference, got\n%s", variablesPage, literal)
	}
}

func TestTheInstallGuideHasOneEnvFileServeTheImageAndTheBinary(t *testing.T) {
	section := strings.Join(sectionOf(readDoc(t, installPage), "Keep your variables in one file on your own machine"), "\n")
	for _, want := range []string{"docker run --rm --env-file dev.env", "scoot doctor --env-file dev.env", "`" + cli.EnvFileName + "`", ".gitignore", "took "} {
		if !strings.Contains(section, want) {
			t.Errorf("%s: the section on the env file does not say %q", installPage, want)
		}
	}
}
