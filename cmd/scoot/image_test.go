package main_test

// The image's CLI seam: the built image's commands, run as a subprocess.
// `make test-image` builds the image and runs these; without SCOOT_IMAGE they
// are skipped.

import (
	"archive/tar"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The versions of the step 1 spec, section 1.
const (
	duckDBVersion = "v2.0.1"
	mssqlVersion  = "v0.3.0"
	oracleVersion = "0.9.1"
)

func image(t *testing.T) string {
	t.Helper()
	img := os.Getenv("SCOOT_IMAGE")
	if img == "" {
		t.Skip("SCOOT_IMAGE is not set; `make test-image` builds the image and sets it")
	}
	return img
}

// imageVersion is the engine version the image under test was stamped with.
func imageVersion() string {
	if v := os.Getenv("SCOOT_IMAGE_VERSION"); v != "" {
		return v
	}
	return "dev"
}

type result struct {
	code           int
	stdout, stderr string
}

func docker(t *testing.T, args ...string) result {
	t.Helper()
	var stdout, stderr bytes.Buffer
	cmd := exec.Command("docker", args...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatalf("docker %s: %v", strings.Join(args, " "), err)
	}
	return result{cmd.ProcessState.ExitCode(), stdout.String(), stderr.String()}
}

// scoot runs the image with no network, as the engine must never need one to
// start, and with any extra docker run flags before the image name.
func scoot(t *testing.T, img string, flags []string, args ...string) result {
	t.Helper()
	run := append([]string{"run", "--rm", "--network", "none"}, flags...)
	return docker(t, append(append(run, img), args...)...)
}

func versionText(engineVersion string) string {
	return fmt.Sprintf("scoot %s\nduckdb %s\nmssql %s\noracle_scanner %s\n", engineVersion, duckDBVersion, mssqlVersion, oracleVersion)
}

var errorLine = regexp.MustCompile(`^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ ERROR - (.+)\n$`)

// wantExitTwo checks exit 2, an empty stdout and exactly one ERROR line, and
// returns that line's message.
func wantExitTwo(t *testing.T, r result) string {
	t.Helper()
	if r.code != 2 {
		t.Errorf("exit code = %d, want 2", r.code)
	}
	if r.stdout != "" {
		t.Errorf("stdout = %q, want it empty", r.stdout)
	}
	m := errorLine.FindStringSubmatch(r.stderr)
	if m == nil {
		t.Fatalf("stderr = %q, want exactly one ERROR line", r.stderr)
	}
	return m[1]
}

func TestImageVersion(t *testing.T) {
	r := scoot(t, image(t), nil, "--version")
	if want := versionText(imageVersion()); r.code != 0 || r.stdout != want || r.stderr != "" {
		t.Fatalf("exit %d, stdout %q, stderr %q; want exit 0 and stdout %q", r.code, r.stdout, r.stderr, want)
	}
}

func TestImageUsageErrorExitsTwo(t *testing.T) {
	wantExitTwo(t, scoot(t, image(t), nil))
	wantExitTwo(t, scoot(t, image(t), nil, "--nonsense"))
}

type imageConfig struct {
	Architecture string
	Os           string
	Config       struct {
		User       string
		Entrypoint []string
		Cmd        []string
		WorkingDir string
		Env        []string
		Labels     map[string]string
	}
}

func inspect(t *testing.T, img string) imageConfig {
	t.Helper()
	r := docker(t, "image", "inspect", img)
	if r.code != 0 {
		t.Fatalf("docker image inspect %s: %s", img, r.stderr)
	}
	var cfgs []imageConfig
	if err := json.Unmarshal([]byte(r.stdout), &cfgs); err != nil || len(cfgs) != 1 {
		t.Fatalf("docker image inspect %s: %v", img, err)
	}
	return cfgs[0]
}

func TestImageConfiguration(t *testing.T) {
	cfg := inspect(t, image(t))
	if cfg.Os != "linux" || cfg.Architecture != "amd64" {
		t.Errorf("platform = %s/%s, want linux/amd64", cfg.Os, cfg.Architecture)
	}
	if len(cfg.Config.Entrypoint) != 1 || path.Base(cfg.Config.Entrypoint[0]) != "scoot" {
		t.Errorf("entrypoint = %q, want scoot", cfg.Config.Entrypoint)
	}
	if len(cfg.Config.Cmd) != 0 {
		t.Errorf("cmd = %q, want none", cfg.Config.Cmd)
	}
	if cfg.Config.WorkingDir != "/project" {
		t.Errorf("working directory = %q, want /project", cfg.Config.WorkingDir)
	}
	// distroless nonroot.
	if cfg.Config.User != "65532" && cfg.Config.User != "nonroot" && cfg.Config.User != "65532:65532" {
		t.Errorf("user = %q, want the nonroot user 65532", cfg.Config.User)
	}
}

func TestImageLabelsCarryTheVersions(t *testing.T) {
	labels := inspect(t, image(t)).Config.Labels
	for label, want := range map[string]string{
		"org.opencontainers.image.version":       imageVersion(),
		"scoot.duckdb.version":                   duckDBVersion,
		"scoot.extension.mssql.version":          mssqlVersion,
		"scoot.extension.oracle_scanner.version": oracleVersion,
	} {
		if got := labels[label]; got != want {
			t.Errorf("label %s = %q, want %q", label, got, want)
		}
	}
}

// files lists the image's file system: path to whether it is a regular file
// with content.
func files(t *testing.T, img string) map[string]int64 {
	t.Helper()
	r := docker(t, "create", img)
	if r.code != 0 {
		t.Fatalf("docker create: %s", r.stderr)
	}
	id := strings.TrimSpace(r.stdout)
	defer docker(t, "rm", id)

	cmd := exec.Command("docker", "export", id)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	found := map[string]int64{}
	tr := tar.NewReader(out)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		found["/"+strings.TrimPrefix(h.Name, "./")] = h.Size
	}
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	return found
}

func TestImageHasNoShellAndPresetsACABundle(t *testing.T) {
	img := image(t)
	fs := files(t, img)

	for name := range fs {
		switch path.Base(name) {
		case "sh", "bash", "dash", "ash", "busybox":
			t.Errorf("the image holds %s", name)
		}
	}
	if r := docker(t, "run", "--rm", "--network", "none", "--entrypoint", "/bin/sh", img, "-c", "true"); r.code == 0 {
		t.Error("/bin/sh ran in the image")
	}

	var bundle string
	for _, kv := range inspect(t, img).Config.Env {
		if v, ok := strings.CutPrefix(kv, "SSL_CERT_FILE="); ok {
			bundle = v
		}
	}
	if bundle == "" {
		t.Fatal("SSL_CERT_FILE is not preset")
	}
	if fs[bundle] == 0 {
		t.Errorf("SSL_CERT_FILE names %s, which is not a file with content in the image", bundle)
	}

	// The extension directory, at its fixed path.
	for _, name := range []string{"mssql", "oracle_scanner"} {
		file := "/opt/scoot/extensions/" + duckDBVersion + "/linux_amd64/" + name + ".duckdb_extension"
		if fs[file] == 0 {
			t.Errorf("the image has no %s", file)
		}
	}
}

// The image carries the licence texts of what is linked into scoot, generated
// as it is built (Go drivers spec #209, change R).
func TestImageCarriesTheLicenceTexts(t *testing.T) {
	img := image(t)
	r := docker(t, "create", img)
	if r.code != 0 {
		t.Fatalf("docker create: %s", r.stderr)
	}
	id := strings.TrimSpace(r.stdout)
	defer docker(t, "rm", id)

	file := filepath.Join(t.TempDir(), "licences.txt")
	if r := docker(t, "cp", id+":/opt/scoot/THIRD_PARTY_LICENCES.txt", file); r.code != 0 {
		t.Fatalf("docker cp: %s", r.stderr)
	}
	text, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Go standard library", "third_party/go-ora", "third_party/go-mssqldb",
		"github.com/duckdb/duckdb-go/v2 ", "go.duckdb.org/libduckdb/linux-amd64 ", "Stichting DuckDB Foundation",
	} {
		if !strings.Contains(string(text), want) {
			t.Errorf("the licence texts lack %q", want)
		}
	}
}

func TestImageStartUpWithAMissingExtensionFile(t *testing.T) {
	// An empty directory over the fixed path: the files are gone.
	r := scoot(t, image(t), []string{"--tmpfs", "/opt/scoot/extensions"}, "--version")
	msg := wantExitTwo(t, r)
	for _, want := range []string{"extension_unavailable", "mssql", "expected " + mssqlVersion, "found no file"} {
		if !strings.Contains(msg, want) {
			t.Errorf("message %q does not say %q", msg, want)
		}
	}
}

// copyRepo copies what an image build reads, and the scripts, to a temporary
// directory a test can edit. third_party holds the changed drivers, which
// the Dockerfile copies because go.mod names them by a replace (ADR 0019).
func copyRepo(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.TempDir()
	for _, file := range []string{"go.mod", "go.sum", "Dockerfile", ".dockerignore"} {
		data, err := os.ReadFile(filepath.Join(root, file))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(ctx, file), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, dir := range []string{"cmd", "internal", "scripts", "third_party"} {
		if err := os.CopyFS(filepath.Join(ctx, dir), os.DirFS(filepath.Join(root, dir))); err != nil {
			t.Fatal(err)
		}
	}
	return ctx
}

// buildVariant builds the image from a copy of the repository in which the
// lock has been rewritten, and returns its tag and the build's output.
func buildVariant(t *testing.T, name, version string, editLock func(string) string) (tag string, r result) {
	t.Helper()
	ctx := copyRepo(t)
	lock := filepath.Join(ctx, "internal", "engine", "extensions.lock")
	data, err := os.ReadFile(lock)
	if err != nil {
		t.Fatal(err)
	}
	edited := editLock(string(data))
	if edited == string(data) {
		t.Fatal("the lock edit changed nothing")
	}
	if err := os.WriteFile(lock, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}

	tag = fmt.Sprintf("scoot-test-%s:%d", name, os.Getpid())
	r = docker(t, "build", "--platform", "linux/amd64", "--build-arg", "VERSION="+version, "-t", tag, ctx)
	t.Cleanup(func() { docker(t, "image", "rm", "--force", tag) })
	return tag, r
}

func TestImageStartUpWithAnExtensionAtTheWrongVersion(t *testing.T) {
	image(t)
	// The lock expects a version other than the one the installed file
	// reports. Hashes are checked at build and versions at start-up, so this
	// image builds and then refuses to start.
	tag, r := buildVariant(t, "wrong-version", "dev", func(lock string) string {
		return strings.Replace(lock, mssqlVersion, "v9.9.9", 1)
	})
	if r.code != 0 {
		t.Fatalf("the build failed:\n%s", r.stderr)
	}
	msg := wantExitTwo(t, scoot(t, tag, nil, "--version"))
	for _, want := range []string{"extension_unavailable", "mssql", "expected v9.9.9", "found " + mssqlVersion} {
		if !strings.Contains(msg, want) {
			t.Errorf("message %q does not say %q", msg, want)
		}
	}
}

func TestImageBuildFailsOnAHashMismatch(t *testing.T) {
	image(t)
	const lockedHash = "4ac112ed09942c48623325042f94abb86079c6bc1f1457ecd305353a009cf704"
	wrong := strings.Repeat("0", 64)
	_, r := buildVariant(t, "wrong-hash", "dev", func(lock string) string {
		return strings.Replace(lock, lockedHash, wrong, 1)
	})
	if r.code == 0 {
		t.Fatal("the image built although an installed file's hash is not the lock's")
	}
	for _, want := range []string{"oracle_scanner", lockedHash, wrong} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("the build output does not say %q", want)
		}
	}
}

func TestImageEngineVersionIsStampedAtBuild(t *testing.T) {
	image(t)
	tag, r := buildVariant(t, "stamped", "7.8.9", func(lock string) string { return lock + "\n" })
	if r.code != 0 {
		t.Fatalf("the build failed:\n%s", r.stderr)
	}
	got := scoot(t, tag, nil, "--version")
	if want := versionText("7.8.9"); got.code != 0 || got.stdout != want {
		t.Fatalf("exit %d, stdout %q, stderr %q; want stdout %q", got.code, got.stdout, got.stderr, want)
	}

	// A stamped build compares the project's `engine` with its own version.
	same := mount(t, projectDir(t, map[string]string{"scoot_project.yaml": projectFile("7.8.9")}))
	if v := scoot(t, tag, same, "validate"); v.code != 0 {
		t.Errorf("a project for the same engine: exit %d, stdout %q, stderr %q; want exit 0", v.code, v.stdout, v.stderr)
	}
	other := mount(t, projectDir(t, map[string]string{"scoot_project.yaml": projectFile("7.8.8")}))
	got = scoot(t, tag, other, "validate")
	if got.code != 1 || !strings.HasPrefix(got.stdout, "scoot_project.yaml:2: engine: ") ||
		!strings.Contains(got.stdout, "7.8.8") || !strings.Contains(got.stdout, "7.8.9") {
		t.Errorf("a project for another engine: exit %d, stdout %q, stderr %q; want exit 1 and a problem on line 2 naming both versions", got.code, got.stdout, got.stderr)
	}
}

func projectFile(engineVersion string) string {
	return "name: finance_dw\nengine: " + engineVersion + `
default_environment: dev
environments:
  dev:
    host: {env: SCOOT_DEV_HOST}
    database: analytics_dev
    user: {env: SCOOT_DEV_USER}
    password: {env: SCOOT_DEV_PASSWORD}
`
}

// projectDir writes a project the image's user (65532) can read.
func projectDir(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range files {
		full := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// mount is the docker run flags that put a project at the image's working
// directory, read-only.
func mount(t *testing.T, dir string) []string {
	t.Helper()
	return []string{"--volume", dir + ":/project:ro"}
}

// validate needs no database and no variable: the container has no network
// and none of the project's variables is set.
func TestImageValidate(t *testing.T) {
	img := image(t)
	valid := map[string]string{
		"scoot_project.yaml":            projectFile(imageVersion()),
		"sources/erp.yaml":              "type: sqlserver\nhost: erp01\ndatabase: erp\nuser: reader\npassword: {env: ERP_PASSWORD}\n",
		"pipelines/sales/orders.yaml":   "source: erp\nquery_file: orders.sql\ntarget: stg.orders\nstrategy: full\n",
		"pipelines/sales/invoices.yaml": "source: erp\ntable: dbo.invoices\ntarget: stg.invoices\nstrategy: append\n",
		"queries/orders.sql":            "SELECT * FROM dbo.orders\n",
	}

	t.Run("a valid project exits 0", func(t *testing.T) {
		r := scoot(t, img, mount(t, projectDir(t, valid)), "validate")
		want := "The project is valid: 4 files checked.\n" +
			"Environment variables referenced: ERP_PASSWORD, SCOOT_DEV_HOST, SCOOT_DEV_PASSWORD, SCOOT_DEV_USER\n"
		if r.code != 0 || r.stdout != want || r.stderr != "" {
			t.Errorf("exit %d, stdout %q, stderr %q; want exit 0 and %q", r.code, r.stdout, r.stderr, want)
		}
	})

	t.Run("format json is the result", func(t *testing.T) {
		r := scoot(t, img, mount(t, projectDir(t, valid)), "validate", "--format", "json")
		want := `{"valid":true,` +
			`"files":["scoot_project.yaml","sources/erp.yaml","pipelines/sales/invoices.yaml","pipelines/sales/orders.yaml"],` +
			`"env_vars":["ERP_PASSWORD","SCOOT_DEV_HOST","SCOOT_DEV_PASSWORD","SCOOT_DEV_USER"],` +
			`"problems":[]}` + "\n"
		if r.code != 0 || r.stdout != want || r.stderr != "" {
			t.Errorf("exit %d, stderr %q, stdout:\n%s\nwant exit 0 and:\n%s", r.code, r.stderr, r.stdout, want)
		}
	})

	t.Run("problems exit 1, each on a line", func(t *testing.T) {
		broken := map[string]string{}
		for name, content := range valid {
			broken[name] = content
		}
		broken["pipelines/sales/orders.yaml"] = "source: erp\nquery_file: missing.sql\ntarget: orders\nstrategy: full\n"
		broken["sources/erp.yaml"] = strings.Replace(valid["sources/erp.yaml"], "{env: ERP_PASSWORD}", "literal-password", 1)

		// --project-dir, from another working directory.
		flags := []string{"--volume", projectDir(t, broken) + ":/elsewhere:ro"}
		r := scoot(t, img, flags, "validate", "--project-dir", "/elsewhere")
		lines := strings.Split(strings.TrimSuffix(r.stdout, "\n"), "\n")
		if r.code != 1 || r.stderr != "" || len(lines) != 5 ||
			!strings.HasPrefix(lines[0], "sources/erp.yaml:5: password: ") ||
			!strings.HasPrefix(lines[1], "pipelines/sales/orders.yaml:2: query_file: ") ||
			!strings.HasPrefix(lines[2], "pipelines/sales/orders.yaml:3: target: ") ||
			lines[3] != "3 problems in 4 files checked." ||
			!strings.HasPrefix(lines[4], "Environment variables referenced: ") {
			t.Errorf("exit %d, stderr %q, stdout:\n%s", r.code, r.stderr, r.stdout)
		}
		if strings.Contains(r.stdout, "literal-password") {
			t.Error("the output repeats the literal password")
		}
	})

	t.Run("an SSAS pipeline is checked offline", func(t *testing.T) {
		files := map[string]string{
			"scoot_project.yaml":   projectFile(imageVersion()),
			"sources/cube.yaml":    "type: ssas\nhost: ssas01\ninstance: FINANCE\ndatabase: Sales\nuser: CORP\\reader\npassword: {env: CUBE_PASSWORD}\n",
			"pipelines/sales.yaml": "source: cube\nquery_file: sales.dax\nchunks:\n  type: date\n  values: [2026-01-01, 2026-02-01]\ntarget: stg.sales\nstrategy: full\n",
			"queries/sales.dax":    "EVALUATE FILTER(Sales, Sales[Month] = <<chunk>>)\n",
		}
		r := scoot(t, img, mount(t, projectDir(t, files)), "validate")
		if r.code != 0 || !strings.HasPrefix(r.stdout, "The project is valid: 3 files checked.\n") || r.stderr != "" {
			t.Errorf("valid: exit %d, stdout %q, stderr %q; want exit 0", r.code, r.stdout, r.stderr)
		}

		files["sources/cube.yaml"] += "port: 2383\n"
		files["pipelines/sales.yaml"] = "source: cube\nlanguage: mdx\nquery_file: sales.dax\nchunks:\n  type: date\n  values: [2026-01-01, 2026-01-01]\ntarget: stg.sales\nstrategy: full\n"
		r = scoot(t, img, mount(t, projectDir(t, files)), "validate")
		lines := strings.Split(r.stdout, "\n")
		if r.code != 1 || r.stderr != "" || len(lines) < 4 ||
			!strings.HasPrefix(lines[0], "sources/cube.yaml:3: instance: ") ||
			!strings.HasPrefix(lines[1], "pipelines/sales.yaml:2: language: ") ||
			!strings.HasPrefix(lines[2], "pipelines/sales.yaml:6: chunks: values: ") ||
			lines[3] != "3 problems in 3 files checked." {
			t.Errorf("problems: exit %d, stderr %q, stdout:\n%s", r.code, r.stderr, r.stdout)
		}
	})

	t.Run("no project exits 2", func(t *testing.T) {
		for _, args := range [][]string{{"validate"}, {"validate", "--format", "json"}} {
			msg := wantExitTwo(t, scoot(t, img, mount(t, projectDir(t, nil)), args...))
			if !strings.HasPrefix(msg, "no_project: ") {
				t.Errorf("%v: message = %q, want the code no_project", args, msg)
			}
		}
	})
}
