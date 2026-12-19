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
// home directory, or none when it is empty.
func onVM(t *testing.T, env string, command ...string) (string, error) {
	t.Helper()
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
	files, err := filepath.Glob("../.github/workflows/*.yml")
	if err != nil || len(files) == 0 {
		t.Fatalf("no workflows found: %v", err)
	}
	for _, file := range files {
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, never := range []string{"test-ssas", "ssas-vm", "SCOOT_TEST_SSAS_VM", "TestVM", "|VM"} {
			if strings.Contains(string(text), never) {
				t.Errorf("%s holds %q", file, never)
			}
		}
	}
}
