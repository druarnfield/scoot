package internal_test

// How the tests reach the SSAS test VM (SSAS spec #123, "The live suite"):
// scripts/ssas-vm.sh runs a command with the VM's variables, and only the
// Makefile's targets, never CI, run it.

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// The made-up VM of these tests.
const (
	vmUser     = `MADEUPVM\reader`
	vmPassword = "Made-up-pw.1"
)

// listening is a port on loopback that accepts connections.
func listening(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	return ln.Addr().(*net.TCPAddr).Port
}

// connectionEnv is the text of a ~/ssas/connection.env whose Tabular server
// is on the port of 127.0.0.1.
func connectionEnv(port int) string {
	return fmt.Sprintf(`SSAS_HOST='127.0.0.1'
SSAS_USER='%s'
SSAS_PASSWORD='%s'
SSAS_TABULAR_PORT=%d
SSAS_TABULAR_DATABASE=tabdb
SSAS_MULTIDIMENSIONAL_INSTANCE=MDINST
SSAS_MULTIDIMENSIONAL_PORT=2384
SSAS_MULTIDIMENSIONAL_DATABASE=mddb
SSAS_LOOKUP_PORT=2382
`, vmUser, vmPassword, port)
}

// onVM runs a command through the script, with this connection.env in the
// home directory, or none when it is empty. The script is bash, and its tests
// stay on Linux: on Windows they are skipped.
func onVM(t *testing.T, env string, command ...string) (string, error) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("scripts/ssas-vm.sh is a bash script: its tests run on Linux")
	}
	home := t.TempDir()
	if env != "" {
		if err := os.Mkdir(filepath.Join(home, "ssas"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, "ssas", "connection.env"), []byte(env), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("../scripts/ssas-vm.sh", command...)
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "SSAS_") && !strings.HasPrefix(v, "SCOOT_TEST_SSAS_") && !strings.HasPrefix(v, "HOME=") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	cmd.Env = append(cmd.Env, "HOME="+home)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// The live suite finds the VM: each server mode is named one way, the
// Multidimensional one by its instance so that the lookup is used, and the
// VM's own cases are switched on. The VM's one account is an administrator
// of its servers.
func TestTheVMsVariablesReachTheLiveSuite(t *testing.T) {
	port := listening(t)
	out, err := onVM(t, connectionEnv(port), "bash", "-c", `
		[ "$SCOOT_TEST_SSAS_HOST" = 127.0.0.1 ] && echo host
		[ "$SCOOT_TEST_SSAS_USER" = "$SCOOT_TEST_SSAS_ADMIN_USER" ] && [ ${#SCOOT_TEST_SSAS_USER} = 15 ] && echo user
		[ "$SCOOT_TEST_SSAS_PASSWORD" = "$SCOOT_TEST_SSAS_ADMIN_PASSWORD" ] && [ ${#SCOOT_TEST_SSAS_PASSWORD} = 12 ] && echo password
		env | grep -E '^(SSAS_|SCOOT_TEST_SSAS_(TABULAR|MULTI|VM))' | sort`)
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	want := fmt.Sprintf(`host
user
password
SCOOT_TEST_SSAS_MULTIDIMENSIONAL_DATABASE=mddb
SCOOT_TEST_SSAS_MULTIDIMENSIONAL_INSTANCE=MDINST
SCOOT_TEST_SSAS_TABULAR_DATABASE=tabdb
SCOOT_TEST_SSAS_TABULAR_PORT=%d
SCOOT_TEST_SSAS_VM=1
`, port)
	if out != want {
		t.Errorf("the command saw:\n%s\nwant:\n%s", out, want)
	}
}

// What a command prints may be kept, so the VM's address, account and
// password are taken out of it, on either stream and however an error
// quotes them. The command's exit status is the script's.
func TestWhatIdentifiesTheVMIsTakenOutOfTheOutput(t *testing.T) {
	out, err := onVM(t, connectionEnv(listening(t)), "bash", "-c", `
		echo "dial tcp 127.0.0.1:2383: refused"
		echo "the login of $SCOOT_TEST_SSAS_USER" >&2
		echo "{User:\"MADEUPVM\\\\reader\"} madeupvm\\READER"
		printf 'password %s, no newline' "$SCOOT_TEST_SSAS_PASSWORD"
		exit 7`)
	if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 7 {
		t.Errorf("the script ended with %v, want the command's status 7", err)
	}
	want := `dial tcp <vm host>:2383: refused
the login of <vm account>
{User:"<vm account>"} <vm account>
password <vm password>, no newline
`
	if out != want {
		t.Errorf("the output is:\n%s\nwant:\n%s", out, want)
	}
}

// The account's name alone, without its domain, is taken out too: a server's
// message may name the user so.
func TestTheAccountsBareNameIsTakenOutOfTheOutput(t *testing.T) {
	out, err := onVM(t, connectionEnv(listening(t)), "echo", "the user reader, or READER, was refused; readers are not")
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if want := "the user <vm user>, or <vm user>, was refused; <vm user>s are not\n"; out != want {
		t.Errorf("the output is %q, want %q", out, want)
	}
	// A name too short to be told from ordinary words is left: taking it
	// out would spoil the output and hide little.
	short := strings.Replace(connectionEnv(listening(t)), `MADEUPVM\reader`, `MADEUPVM\go`, 1)
	out, err = onVM(t, short, "echo", "go test: ok, MADEUPVM\\go")
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if want := "go test: ok, <vm account>\n"; out != want {
		t.Errorf("the output is %q, want %q", out, want)
	}
}

// When the file names the VM by a DNS name, an error may print the address
// the name resolved to: every address of the name is taken out as the name
// is.
func TestTheAddressesOfANamedHostAreTakenOutOfTheOutput(t *testing.T) {
	if _, err := exec.LookPath("getent"); err != nil {
		t.Skip("no getent to resolve a name with")
	}
	env := strings.Replace(connectionEnv(listening(t)), "SSAS_HOST='127.0.0.1'", "SSAS_HOST='localhost'", 1)
	out, err := onVM(t, env, "echo", "dial tcp 127.0.0.1:2383: refused (LOCALHOST:2383)")
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if want := "dial tcp <vm host>:2383: refused (<vm host>:2383)\n"; out != want {
		t.Errorf("the output is %q, want %q", out, want)
	}
}

// A file the shell cannot read as written is not half used: whatever the
// shell says of it would hold part of a value, so none of that is printed
// and the command is not run.
func TestAConnectionFileThatIsBadlyQuotedShowsNothingOfItself(t *testing.T) {
	port := listening(t)
	for name, env := range map[string]string{
		"a value with a space and no quotes": strings.Replace(connectionEnv(port), "'"+vmPassword+"'", "Made-up pw-part.1", 1),
		"a quote that is not closed":         strings.Replace(connectionEnv(port), "'"+vmPassword+"'", "'Made-up-pw.1", 1),
		"a line that prints":                 connectionEnv(port) + "echo Made-up-pw.1\n",
	} {
		t.Run(name, func(t *testing.T) {
			out, err := onVM(t, env, "echo", "the command ran")
			if err == nil || strings.Contains(out, "the command ran") {
				t.Errorf("ended with %v and printed %q; want a failure before the command", err, out)
			}
			for _, never := range []string{"Made", "pw-part", "reader", "127.0.0.1", "command not found", "line "} {
				if strings.Contains(out, never) {
					t.Errorf("the output holds %q: %s", never, out)
				}
			}
			if !strings.Contains(out, "connection.env") {
				t.Errorf("the output does not name the file: %s", out)
			}
		})
	}
}

// The parity harness reads the file's own names, SSAS_HOST and the rest, so
// the script hands them on when asked to, and still takes the address,
// account and password out of what is printed. Its make target runs the
// harness that way and no other.
func TestTheParityHarnessRunsThroughTheScript(t *testing.T) {
	port := listening(t)
	out, err := onVM(t, connectionEnv(port), "--file-variables", "bash", "-c", `
		echo "$SSAS_HOST $SSAS_USER $SSAS_PASSWORD"
		echo "$SSAS_TABULAR_PORT $SSAS_TABULAR_DATABASE $SSAS_MULTIDIMENSIONAL_PORT $SSAS_MULTIDIMENSIONAL_DATABASE"
		echo "$SCOOT_TEST_SSAS_VM"`)
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if want := fmt.Sprintf("<vm host> <vm account> <vm password>\n%d tabdb 2384 mddb\n1\n", port); out != want {
		t.Errorf("the output is %q, want %q", out, want)
	}

	recipe, err := exec.Command("make", "-C", "..", "-n", "test-ssas-parity", "PARITY=-verdict").CombinedOutput()
	if err != nil {
		t.Fatalf("make -n test-ssas-parity: %v: %s", err, recipe)
	}
	for _, want := range []string{"cd _parity", "scripts/ssas-vm.sh --file-variables go run . -queries queries -verdict"} {
		if !strings.Contains(string(recipe), want) {
			t.Errorf("the recipe does not hold %q:\n%s", want, recipe)
		}
	}
}

// Without the file, with one that lacks a value, or with the VM stopped, the
// command is not run and the script says why, without the address.
func TestWithoutTheVMTheCommandIsNotRun(t *testing.T) {
	port := listening(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	gone := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	for name, c := range map[string]struct{ env, want string }{
		"no file":    {"", "connection.env"},
		"no value":   {strings.Replace(connectionEnv(port), "SSAS_PASSWORD", "OTHER", 1), "SSAS_PASSWORD"},
		"VM stopped": {connectionEnv(gone), "docs/agents/ssas-vm.md"},
	} {
		t.Run(name, func(t *testing.T) {
			out, err := onVM(t, c.env, "echo", "the command ran")
			if err == nil || strings.Contains(out, "the command ran") || !strings.Contains(out, c.want) {
				t.Errorf("ended with %v and printed %q; want a failure that names %s", err, out, c.want)
			}
			if strings.Contains(out, "127.0.0.1") || strings.Contains(out, vmPassword) {
				t.Errorf("the output holds the address or the password: %s", out)
			}
		})
	}
}

// The VM is reached from the dev machine only. No workflow runs its targets
// or its script, sets the variable its cases need, or names a case of its own.
func TestNoWorkflowUsesTheVM(t *testing.T) {
	makefile := readDoc(t, "Makefile")
	if len(targetsOfTheVM(makefile)) == 0 {
		t.Fatal("the Makefile has no target whose recipe holds $(SSAS_VM): this test refuses none")
	}
	files, err := filepath.Glob("../.github/workflows/*.yml")
	if err != nil || len(files) == 0 {
		t.Fatalf("no workflows found: %v", err)
	}
	for _, file := range files {
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, used := range usesOfTheVM(makefile, string(text)) {
			t.Errorf("%s holds %q", file, used)
		}
	}
}

// A target of the VM is known by its recipe and not by its name: one added
// later is refused with no list to add it to, and a target that only begins
// as one does is not.
func TestAWorkflowThatRunsAVMTargetIsRefused(t *testing.T) {
	makefile := `.PHONY: test-ssas test-ssas-floor measure-cube
SSAS_VM = scripts/ssas-vm.sh

## test-ssas: the live suite
test-ssas:
	$(SSAS_VM) go test ./internal/xmla

test-ssas-floor:
	scripts/ssas-runner/floor.sh

measure-cube: LIMIT = 30m
measure-cube parity: databases
	@echo measuring
	$(DATABASE_ENV) $(SSAS_VM) go run .
`
	for run, want := range map[string]string{
		"make test-ssas":                               "test-ssas",
		"make test-ssas PARITY=1":                      "test-ssas",
		"make check measure-cube":                      "measure-cube",
		`make "parity"`:                                "parity",
		"make test-ssas-floor MODE=tabular":            "",
		"make measure-cube-size":                       "",
		"make check":                                   "",
		"scripts/ssas-vm.sh go test":                   "ssas-vm",
		"SCOOT_TEST_SSAS_VM=1 go test":                 "SCOOT_TEST_SSAS_VM",
		"go test -run TestVM ./internal/ssas":          "TestVM",
		"go test -run 'Test(Live|VM)' ./internal/ssas": "|VM",
	} {
		workflow := "jobs:\n  live:\n    steps:\n      - run: " + run + "\n"
		if got := strings.Join(usesOfTheVM(makefile, workflow), " "); got != want {
			t.Errorf("%s: refused for %q, want %q", run, got, want)
		}
	}
}

// usesOfTheVM is what a workflow's text holds that reaches the VM: a target of
// the makefile whose recipe does, by its whole name, or the script, the
// variable or a case of the VM.
func usesOfTheVM(makefile, workflow string) (used []string) {
	for _, target := range targetsOfTheVM(makefile) {
		if regexp.MustCompile(`(^|[^\w-])` + regexp.QuoteMeta(target) + `($|[^\w-])`).MatchString(workflow) {
			used = append(used, target)
		}
	}
	for _, never := range []string{"ssas-vm", "SCOOT_TEST_SSAS_VM", "TestVM", "|VM"} {
		if strings.Contains(workflow, never) {
			used = append(used, never)
		}
	}
	return used
}

// ruleLine is the first line of a rule, and not an assignment.
var ruleLine = regexp.MustCompile(`^([^\t#:=]+):([^=]|$)`)

// targetsOfTheVM are the makefile's targets whose recipe holds $(SSAS_VM).
func targetsOfTheVM(makefile string) (targets []string) {
	var of []string
	for line := range strings.Lines(makefile) {
		line = strings.TrimRight(line, "\n")
		if rule := ruleLine.FindStringSubmatch(line); rule != nil {
			of = strings.Fields(rule[1])
		} else if strings.HasPrefix(line, "\t") && strings.Contains(line, "$(SSAS_VM)") {
			targets = append(targets, of...)
			of = nil // once is enough
		}
	}
	return targets
}
