package cli_test

// The env file and the process scoot runs as: these tests start the test
// binary again as scoot itself, with a shell's variables of its own.

import (
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/cli"
)

// envRunMain set to 1 makes the test binary scoot.
const envRunMain = "SCOOT_TEST_RUN_MAIN"

func TestMain(m *testing.M) {
	if os.Getenv(envRunMain) == "1" {
		os.Exit(cli.Main())
	}
	os.Exit(m.Run())
}

// scoot runs scoot as a process of its own, with neither CA variable set.
func scoot(t *testing.T, args ...string) result {
	t.Helper()
	cmd := exec.Command(os.Args[0], args...)
	for _, set := range os.Environ() {
		if !strings.HasPrefix(set, "SSL_CERT_") && !strings.HasPrefix(set, "SCOOT_") {
			cmd.Env = append(cmd.Env, set)
		}
	}
	cmd.Env = append(cmd.Env, envRunMain+"=1")
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	return result{cmd.ProcessState.ExitCode(), stdout.String(), stderr.String()}
}

// processProject is a project whose pipeline orders reads the source, with
// the text as its scoot.env.
func processProject(t *testing.T, source, envFile string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range map[string]string{
		"scoot_project.yaml": "name: demo\nengine: 0.0.0\ndefault_environment: dev\nenvironments:\n  dev:\n    host: localhost\n" +
			"    database: Demo\n    user: loader\n    password: {env: WAREHOUSE_PASSWORD}\n",
		"sources/share.yaml":    source,
		"pipelines/orders.yaml": "source: share\ntarget: dbo.orders\nstrategy: full\nfiles: \"*.parquet\"\nformat: parquet\n",
		"scoot.env":             envFile,
	} {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		putFile(t, path, text)
	}
	return dir
}

// Go's TLS reads SSL_CERT_FILE from the process and not through scoot's
// lookup, so a CA the env file names is trusted only where the file's
// variables reach the process too. doctor's ca_bundle check would pass
// either way.
func TestACABundleTheEnvFileNamesIsTrusted(t *testing.T) {
	store := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><ListBucketResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/"><Name>b</Name><KeyCount>0</KeyCount><IsTruncated>false</IsTruncated></ListBucketResult>`))
	}))
	defer store.Close()
	ca := filepath.Join(t.TempDir(), "ca.pem")
	putFile(t, ca, string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: store.Certificate().Raw})))
	source := "type: s3\nbucket: b\nregion: us-east-1\nendpoint: " + store.URL + "\npath_style: true\naccess_key_id: id\nsecret_access_key: {env: STORE_SECRET}\n"

	without := scoot(t, "preview", "orders", "--project-dir", processProject(t, source, "STORE_SECRET=hunter2secret\n"))
	if !strings.Contains(without.stderr, "certificate") {
		t.Fatalf("without the CA: exit %d, stderr %q; want the certificate refused, or this test proves nothing", without.code, without.stderr)
	}
	with := scoot(t, "preview", "orders", "--project-dir", processProject(t, source, "STORE_SECRET=hunter2secret\nSSL_CERT_FILE="+ca+"\n"))
	if strings.Contains(with.stderr, "certificate") || !strings.Contains(with.stderr, "no data file") {
		t.Errorf("with the CA: exit %d, stderr %q; want the bucket listed and no data file in it", with.code, with.stderr)
	}
}

func TestASecretFromTheEnvFileIsRedacted(t *testing.T) {
	share := t.TempDir()
	putFile(t, filepath.Join(share, "a.parquet"), "not one")
	dir := processProject(t, "type: local\nroot: {env: SHARE}\n", "WAREHOUSE_PASSWORD=hunter2secret\nSHARE="+share+"\n")
	r := scoot(t, "preview", "orders", "--project-dir", dir, "--file", "hunter2secret.parquet")
	if r.code != 2 || strings.Contains(r.stdout+r.stderr, "hunter2") || !strings.Contains(r.stderr, "***.parquet") {
		t.Errorf("exit %d, stdout %q, stderr %q; want the file's name with *** for the secret", r.code, r.stdout, r.stderr)
	}
}
