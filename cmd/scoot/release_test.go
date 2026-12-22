package main_test

// Release publishing (step 1 spec, section 16): the scripts the release
// workflow runs, driven against a throwaway local registry. Like the other
// image tests these need SCOOT_IMAGE and are run by `make test-image`.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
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

// script runs one of the repository's scripts with extra environment. The
// scripts are bash, and their tests stay on Linux: on Windows they are skipped.
func script(t *testing.T, env []string, name string, args ...string) result {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skipf("%s is a bash script: its tests run on Linux", name)
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	cmd := exec.Command(filepath.Join(root, "scripts", name), args...)
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatalf("%s: %v", name, err)
	}
	return result{cmd.ProcessState.ExitCode(), stdout.String(), stderr.String()}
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

// stampedImage builds the image under test's sources as another version, with
// any other docker build flags, and removes it when the test ends.
func stampedImage(t *testing.T, tag, version string, flags ...string) {
	t.Helper()
	t.Cleanup(func() { docker(t, "image", "rm", "--force", tag) })
	args := append([]string{"build", "--platform", "linux/amd64", "--build-arg", "VERSION=" + version,
		"--label", "org.opencontainers.image.version=" + version, "--tag", tag}, flags...)
	if r := docker(t, append(args, "../..")...); r.code != 0 {
		t.Fatalf("the build failed:\n%s", r.stderr)
	}
}

func TestImageReleasePublishesExactlyTheVersionAndOnlyOnce(t *testing.T) {
	image(t)
	const version = "9.9.9"
	built := fmt.Sprintf("scoot-test-release:%d", os.Getpid())
	stampedImage(t, built, version)
	repository, api := registry(t)
	ref := repository + ":" + version
	t.Cleanup(func() { docker(t, "image", "rm", "--force", ref) })

	r := script(t, nil, "release.sh", repository, version, built)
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

	// The published image, not a local one, is the version.
	docker(t, "image", "rm", "--force", ref)
	if pull := docker(t, "pull", "--quiet", ref); pull.code != 0 {
		t.Fatalf("pull failed:\n%s", pull.stderr)
	}
	got := scoot(t, ref, nil, "--version")
	if want := versionText(version); got.code != 0 || got.stdout != want {
		t.Fatalf("exit %d, stdout %q, stderr %q; want stdout %q", got.code, got.stdout, got.stderr, want)
	}

	// The same version released again from another image: nothing is pushed,
	// and the reference names the published image, which is what the release
	// takes the Linux binary from.
	other := built + "-other"
	stampedImage(t, other, version, "--label", "scoot.test=another")
	docker(t, "tag", other, ref)
	r = script(t, nil, "release.sh", repository, version, other)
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
	if label := inspect(t, ref).Config.Labels["scoot.test"]; label != "" {
		t.Errorf("after a second release %s is the image of the second build, not the published one", ref)
	}
}

func TestImageReleaseRefusesAnImageOfAnotherVersion(t *testing.T) {
	img := image(t)
	repository, api := registry(t)
	r := script(t, nil, "release.sh", repository, "9.9.7", img)
	if r.code == 0 || !strings.Contains(r.stderr, "9.9.7") {
		t.Errorf("exit %d, stderr %q; want a refusal naming the version", r.code, r.stderr)
	}
	if _, digest := published(t, api, "9.9.7"); digest != "" {
		t.Error("the image was published")
	}
}

// The oldest systems the Linux binary is promised to run on: glibc 2.34 and
// the libstdc++ of GCC 11, and Ubuntu's own (ADR 0013).
var oldestSystems = []string{"quay.io/centos/centos:stream9", "ubuntu:22.04"}

// The archive is made from the image, so the file these tests drive is the
// file a release publishes, and it starts where it must.
func TestImageBinaryIsTheOnePublishedAndStartsOnTheOldestSystems(t *testing.T) {
	img := image(t)
	windows, out := t.TempDir(), t.TempDir()
	for name, text := range map[string]string{"scoot.exe": "the windows program", "THIRD_PARTY_LICENCES.txt": "its licence texts"} {
		if err := os.WriteFile(filepath.Join(windows, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	version := imageVersion()
	if r := script(t, nil, "pack-release.sh", img, version, windows, out); r.code != 0 {
		t.Fatalf("pack-release.sh failed:\n%s%s", r.stdout, r.stderr)
	}
	if _, err := os.Stat(filepath.Join(out, "scoot-"+version+"-windows-amd64.zip")); err != nil {
		t.Error(err)
	}
	name := "scoot-" + version + "-linux-amd64"
	if text, err := exec.Command("tar", "-xzf", filepath.Join(out, name+".tar.gz"), "-C", out).CombinedOutput(); err != nil {
		t.Fatalf("tar: %v\n%s", err, text)
	}
	unpacked := filepath.Join(out, name)

	inImage := filepath.Join(t.TempDir(), "scoot")
	created := docker(t, "create", img)
	id := strings.TrimSpace(created.stdout)
	defer docker(t, "rm", id)
	if r := docker(t, "cp", id+":/usr/local/bin/scoot", inImage); r.code != 0 {
		t.Fatalf("docker cp: %s", r.stderr)
	}
	want, err := os.ReadFile(inImage)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(unpacked, "scoot")); err != nil || !bytes.Equal(got, want) {
		t.Errorf("the archive's scoot is not the image's (%v)", err)
	}
	licences, err := os.ReadFile(filepath.Join(unpacked, "THIRD_PARTY_LICENCES.txt"))
	if err != nil || !strings.Contains(string(licences), "go.duckdb.org/libduckdb/linux-amd64 ") {
		t.Errorf("the archive does not hold the image's licence texts (%v)", err)
	}

	for _, system := range oldestSystems {
		t.Run(system, func(t *testing.T) {
			t.Parallel()
			run := func(args ...string) result {
				return docker(t, append([]string{"run", "--rm", "--network", "none", "--workdir", "/tmp",
					"--volume", filepath.Join(unpacked, "scoot") + ":/scoot:ro", "--entrypoint", "/scoot", system}, args...)...)
			}
			if r := run("--version"); r.code != 0 || r.stdout != versionText(version) {
				t.Errorf("--version: exit %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
			}
			// doctor opens DuckDB and reads the machine.
			if r := run("doctor"); r.code != 0 {
				t.Errorf("doctor: exit %d\n%s%s", r.code, r.stdout, r.stderr)
			}
		})
	}
}

func TestReleaseRefusesAVersionThatIsNotSemver(t *testing.T) {
	for _, version := range []string{"latest", "v1.2.3", "1.2", "1.2.3.4", ""} {
		r := script(t, nil, "release.sh", "localhost:1/scoot", version, "scoot:none")
		if r.code == 0 || !strings.Contains(r.stderr, "not a semantic version") {
			t.Errorf("version %q: exit %d, stderr %q; want a refusal", version, r.code, r.stderr)
		}
	}
}
