package main_test

// Release publishing (step 1 spec, section 16): the scripts the release
// workflow runs, driven against a throwaway local registry. Like the other
// image tests these need SCOOT_IMAGE and are run by `make test-image`.

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// script runs one of the repository's scripts with extra environment.
func script(t *testing.T, env []string, name string, args ...string) result {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	return scriptIn(t, root, env, name, args...)
}

// scriptIn runs a script of the copy of the repository at root. The scripts
// are bash, and their tests stay on Linux: on Windows they are skipped.
func scriptIn(t *testing.T, root string, env []string, name string, args ...string) result {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skipf("%s is a bash script: its tests run on Linux", name)
	}
	var stdout, stderr bytes.Buffer
	cmd := exec.Command(filepath.Join(root, "scripts", name), args...)
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatalf("%s: %v", name, err)
	}
	return result{cmd.ProcessState.ExitCode(), stdout.String(), stderr.String()}
}

// archive writes the extension archive of the image under test.
func archive(t *testing.T) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "scoot-extensions.tar.gz")
	if r := script(t, nil, "extension-archive.sh", image(t), file); r.code != 0 {
		t.Fatalf("extension-archive.sh failed:\n%s", r.stderr)
	}
	return file
}

func TestImageRebuildRestoresTheExtensionsFromTheArchive(t *testing.T) {
	file := archive(t)
	tag := "scoot-test-restored:" + strings.ReplaceAll(t.Name(), "/", "-")
	t.Cleanup(func() { docker(t, "image", "rm", "--force", tag) })

	r := script(t, []string{"SCOOT_EXTENSION_ARCHIVE=" + file}, "build-image.sh", tag, "4.5.6")
	if r.code != 0 {
		t.Fatalf("the build failed:\n%s", r.stderr)
	}
	// The restoring stage has no network, so a build that reaches here did
	// not install from the community repository.
	if !strings.Contains(r.stderr+r.stdout, "restored the extensions from the archive") {
		t.Errorf("the build does not say it restored from the archive")
	}
	got := scoot(t, tag, nil, "--version")
	if want := versionText("4.5.6"); got.code != 0 || got.stdout != want {
		t.Fatalf("exit %d, stdout %q, stderr %q; want stdout %q", got.code, got.stdout, got.stderr, want)
	}
}

// tamper rewrites an archive with one byte added to the named file.
func tamper(t *testing.T, file, name string) string {
	t.Helper()
	in, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	unzipped, err := gzip.NewReader(in)
	if err != nil {
		t.Fatal(err)
	}
	out, err := os.Create(filepath.Join(t.TempDir(), "tampered.tar.gz"))
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	zipped, _ := gzip.NewWriterLevel(out, gzip.BestSpeed)
	from, to := tar.NewReader(unzipped), tar.NewWriter(zipped)
	found := false
	for {
		h, err := from.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		var extra []byte
		if filepath.Base(h.Name) == name {
			found, extra = true, []byte{0}
			h.Size++
		}
		if err := to.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if _, err := io.Copy(to, from); err != nil {
			t.Fatal(err)
		}
		if _, err := to.Write(extra); err != nil {
			t.Fatal(err)
		}
	}
	if !found {
		t.Fatalf("the archive holds no %s", name)
	}
	if err := errors.Join(to.Close(), zipped.Close()); err != nil {
		t.Fatal(err)
	}
	return out.Name()
}

func TestImageRebuildChecksTheArchiveAgainstTheLock(t *testing.T) {
	const lockedHash = "4ac112ed09942c48623325042f94abb86079c6bc1f1457ecd305353a009cf704"
	file := tamper(t, archive(t), "oracle_scanner.duckdb_extension")
	tag := "scoot-test-tampered:" + strings.ReplaceAll(t.Name(), "/", "-")
	t.Cleanup(func() { docker(t, "image", "rm", "--force", tag) })

	r := script(t, []string{"SCOOT_EXTENSION_ARCHIVE=" + file}, "build-image.sh", tag, "4.5.6")
	if r.code == 0 {
		t.Fatal("the image built from an archive whose file is not the one the lock names")
	}
	for _, want := range []string{"oracle_scanner", "the lock expects " + lockedHash} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("the build output does not say %q", want)
		}
	}
}

// registry starts a throwaway registry and returns the repository to publish
// scoot to and the URL of its API.
func registry(t *testing.T) (repository, api string) {
	t.Helper()
	r := docker(t, "run", "--detach", "--rm", "--publish", "127.0.0.1::5000", "registry:2")
	if r.code != 0 {
		t.Fatalf("could not start a registry:\n%s", r.stderr)
	}
	id := strings.TrimSpace(r.stdout)
	t.Cleanup(func() { docker(t, "rm", "--force", "--volumes", id) })
	port := docker(t, "port", id, "5000/tcp")
	_, number, ok := strings.Cut(strings.TrimSpace(port.stdout), ":")
	if port.code != 0 || !ok {
		t.Fatalf("docker port: %q %q", port.stdout, port.stderr)
	}
	// The container is started, not yet listening: wait until it answers.
	ready := false
	for deadline := time.Now().Add(30 * time.Second); !ready && time.Now().Before(deadline); {
		if resp, err := http.Get("http://127.0.0.1:" + number + "/v2/"); err == nil {
			resp.Body.Close()
			ready = true
		} else {
			time.Sleep(200 * time.Millisecond)
		}
	}
	if !ready {
		t.Fatalf("the registry on port %s did not answer within 30 seconds", number)
	}
	return "localhost:" + number + "/scoot", "http://127.0.0.1:" + number + "/v2/scoot"
}

// published is what the registry holds: every tag, and the digest of one.
func published(t *testing.T, api, tag string) (tags []string, digest string) {
	t.Helper()
	resp, err := http.Get(api + "/tags/list")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var list struct{ Tags []string }
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest(http.MethodHead, api+"/manifests/"+tag, nil)
	req.Header.Set("Accept", "application/vnd.oci.image.manifest.v1+json, application/vnd.oci.image.index.v1+json, application/vnd.docker.distribution.manifest.v2+json, application/vnd.docker.distribution.manifest.list.v2+json")
	head, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	head.Body.Close()
	return list.Tags, head.Header.Get("Docker-Content-Digest")
}

func TestImageReleasePublishesExactlyTheVersionAndOnlyOnce(t *testing.T) {
	image(t)
	const version = "9.9.9"
	repository, api := registry(t)
	ref := repository + ":" + version
	t.Cleanup(func() { docker(t, "image", "rm", "--force", ref) })
	out := filepath.Join(t.TempDir(), "extensions.tar.gz")

	r := script(t, nil, "release.sh", repository, version, out)
	if r.code != 0 {
		t.Fatalf("release.sh failed:\n%s", r.stderr)
	}
	tags, first := published(t, api, version)
	if !slices.Equal(tags, []string{version}) {
		t.Errorf("the registry holds the tags %q, want only %q", tags, version)
	}
	if first == "" {
		t.Fatalf("the registry has no %s", ref)
	}
	if info, err := os.Stat(out); err != nil || info.Size() == 0 {
		t.Errorf("no extension archive was written: %v", err)
	}

	// The published image, not a local one, is the version.
	docker(t, "image", "rm", "--force", ref)
	if pull := docker(t, "pull", "--quiet", ref); pull.code != 0 {
		t.Fatalf("pull failed:\n%s", pull.stderr)
	}
	got := scoot(t, ref, nil, "--version")
	if want := versionText(version); got.code != 0 || got.stdout != want {
		t.Fatalf("exit %d, stdout %q, stderr %q; want stdout %q", got.code, got.stdout, got.stderr, want)
	}

	// The same version released again from different sources: nothing is
	// pushed, and the archive still comes out, taken from what was published.
	changed := copyRepo(t)
	main := filepath.Join(changed, "cmd", "scoot", "main.go")
	src, err := os.ReadFile(main)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(main, append(src, "\n// a later edit\n"...), 0o644); err != nil {
		t.Fatal(err)
	}
	again := filepath.Join(t.TempDir(), "extensions.tar.gz")
	r = scriptIn(t, changed, nil, "release.sh", repository, version, again)
	if r.code != 0 {
		t.Fatalf("the second release.sh failed:\n%s", r.stderr)
	}
	if !strings.Contains(r.stdout+r.stderr, "already published") {
		t.Errorf("the second release does not say the version is already published")
	}
	tags, second := published(t, api, version)
	if !slices.Equal(tags, []string{version}) || second != first {
		t.Errorf("after a second release the registry holds %q at %s, want only %q still at %s", tags, second, version, first)
	}
	if info, err := os.Stat(again); err != nil || info.Size() == 0 {
		t.Errorf("the second release wrote no extension archive: %v", err)
	}
}

func TestReleaseRefusesAVersionThatIsNotSemver(t *testing.T) {
	for _, version := range []string{"latest", "v1.2.3", "1.2", "1.2.3.4", ""} {
		r := script(t, nil, "release.sh", "localhost:1/scoot", version, filepath.Join(t.TempDir(), "x.tar.gz"))
		if r.code == 0 || !strings.Contains(r.stderr, "not a semantic version") {
			t.Errorf("version %q: exit %d, stderr %q; want a refusal", version, r.code, r.stderr)
		}
	}
}
