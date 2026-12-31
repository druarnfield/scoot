package main_test

// scoot init through scoot.exe (issue #518): the starter project is the one
// Linux writes, and valid as written.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExeStartsAProjectThatIsValidAsWritten(t *testing.T) {
	exe(t)
	for name, c := range map[string]struct {
		flags   []string
		login   string
		envFile string
	}{
		"a password login":       {nil, "    user: {env: SCOOT_DEV_USER}\n    password: {env: SCOOT_DEV_PASSWORD}\n", "SCOOT_DEV_USER=\nSCOOT_DEV_PASSWORD=\n"},
		"Windows authentication": {[]string{"--windows-auth"}, "    authentication: windows\n", ""},
	} {
		t.Run(name, func(t *testing.T) {
			under := t.TempDir()
			if r := runExe(t, under, nil, append([]string{"init", "Sales DW"}, c.flags...)...); r.code != 0 || r.stderr != "" {
				t.Fatalf("init: exit %d, want 0 and no stderr:\n%s%s", r.code, r.stdout, r.stderr)
			}
			dir := filepath.Join(under, "Sales DW")
			project, err := os.ReadFile(filepath.Join(dir, "scoot_project.yaml"))
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{
				"\nname: sales_dw\nengine: " + imageVersion() + "\ndefault_environment: dev\n",
				"\nenvironments:\n  dev:\n    host: localhost\n    database: sales_dw\n" + c.login,
			} {
				if !strings.Contains(string(project), want) {
					t.Errorf("the project file does not hold %q:\n%s", want, project)
				}
			}
			ignores, err := os.ReadFile(filepath.Join(dir, ".gitignore"))
			if err != nil || string(ignores) != "scoot.env\ndev.env\n" {
				t.Errorf(".gitignore holds %q (%v)", ignores, err)
			}
			envFile, err := os.ReadFile(filepath.Join(dir, "scoot.env"))
			if string(envFile) != c.envFile || os.IsNotExist(err) != (c.envFile == "") {
				t.Errorf("scoot.env holds %q (%v), want %q", envFile, err, c.envFile)
			}

			if r := runExe(t, dir, nil, "validate"); r.code != 0 {
				t.Errorf("validate: exit %d, want 0:\n%s%s", r.code, r.stdout, r.stderr)
			}
			if message := wantExitTwo(t, runExe(t, dir, nil, "init")); !strings.Contains(message, "project_exists") {
				t.Errorf("a second init says %q, want project_exists", message)
			}
		})
	}
}
