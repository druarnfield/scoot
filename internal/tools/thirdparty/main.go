// Command thirdparty is the rebuild check of the changed drivers held in
// third_party/ (ADR 0019). For every directory there it downloads the
// upstream module its manifest names from the Go proxy, applies the
// numbered patches beside it in order, and fails on any difference from the
// directory as committed.
//
// The layout, for a directory third_party/<name>/:
//
//	third_party/<name>/           upstream's module with scoot's changes applied
//	third_party/<name>.manifest   the upstream module, version and h1: hash
//	third_party/<name>.patches/   one change a file: 0001-<what>.patch, ...
//
// Adding a driver is adding those three; the check finds it.
//
// Usage:
//
//	thirdparty check <repo root>
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

func main() {
	if len(os.Args) != 3 || os.Args[1] != "check" {
		fmt.Fprintln(os.Stderr, "usage: thirdparty check <repo root>")
		os.Exit(2)
	}
	problems, err := check(os.Args[2], download)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for _, p := range problems {
		fmt.Fprintln(os.Stderr, p)
	}
	if len(problems) > 0 {
		os.Exit(1)
	}
}

// A fetcher gives the directory a module version is extracted to, read
// only, and the h1: hash of its zip.
type fetcher func(module, version string) (dir, sum string, err error)

// download fetches a module version through the go command, from GOPROXY
// and checked against the checksum database as any download is.
func download(module, version string) (string, string, error) {
	cmd := exec.Command("go", "mod", "download", "-json", module+"@"+version)
	// Outside any module, so scoot's go.mod and its replace play no part.
	cmd.Dir = os.TempDir()
	cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod", "GO111MODULE=on", "GOWORK=off")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	var info struct{ Dir, Sum, Error string }
	if jerr := json.Unmarshal(out, &info); jerr == nil && info.Error != "" {
		return "", "", fmt.Errorf("downloading %s@%s: %s", module, version, info.Error)
	}
	if err != nil {
		return "", "", fmt.Errorf("downloading %s@%s: %v: %s", module, version, err, strings.TrimSpace(stderr.String()))
	}
	if info.Dir == "" || info.Sum == "" {
		return "", "", fmt.Errorf("downloading %s@%s: go mod download gave no directory or hash", module, version)
	}
	return info.Dir, info.Sum, nil
}

// manifest is what a directory is rebuilt from.
type manifest struct {
	module, version, sum string
}

var patchName = regexp.MustCompile(`^(\d{4})-[a-z0-9-]+\.patch$`)

// check rebuilds every directory of root's third_party/ and returns what
// differs, one line a problem. An error is a fault of the check itself.
func check(root string, fetch fetcher) ([]string, error) {
	tp := filepath.Join(root, "third_party")
	entries, err := os.ReadDir(tp)
	if err != nil {
		return nil, err
	}
	var problems []string
	names := map[string]bool{}
	for _, e := range entries {
		name := e.Name()
		switch {
		case e.IsDir() && strings.HasSuffix(name, ".patches"):
			names[strings.TrimSuffix(name, ".patches")] = true
		case e.IsDir():
			names[name] = true
		case strings.HasSuffix(name, ".manifest"):
			names[strings.TrimSuffix(name, ".manifest")] = true
		default:
			problems = append(problems, fmt.Sprintf("third_party/%s: not a directory, a manifest or patches", name))
		}
	}
	sorted := make([]string, 0, len(names))
	for name := range names {
		sorted = append(sorted, name)
	}
	sort.Strings(sorted)
	for _, name := range sorted {
		p, err := checkOne(tp, name, fetch)
		if err != nil {
			return nil, err
		}
		problems = append(problems, p...)
	}
	return problems, nil
}

func checkOne(tp, name string, fetch fetcher) ([]string, error) {
	dir := filepath.Join(tp, name)
	label := "third_party/" + name
	var problems []string
	for _, need := range []string{dir, dir + ".patches"} {
		if st, err := os.Stat(need); err != nil || !st.IsDir() {
			problems = append(problems, fmt.Sprintf("%s: no directory %s", label, filepath.Base(need)))
		}
	}
	m, err := readManifest(dir + ".manifest")
	if err != nil {
		problems = append(problems, fmt.Sprintf("%s: %v", label, err))
	}
	if len(problems) > 0 {
		return problems, nil
	}
	patches, bad := listPatches(dir + ".patches")
	for _, b := range bad {
		problems = append(problems, fmt.Sprintf("%s.patches: %s", label, b))
	}

	upstream, sum, err := fetch(m.module, m.version)
	if err != nil {
		return nil, err
	}
	if sum != m.sum {
		return append(problems, fmt.Sprintf("%s: the proxy gives %s@%s the hash %s; the manifest says %s", label, m.module, m.version, sum, m.sum)), nil
	}

	work, err := os.MkdirTemp("", "thirdparty-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)
	rebuilt := filepath.Join(work, "module")
	if err := copyTree(upstream, rebuilt); err != nil {
		return nil, err
	}
	for _, patch := range patches {
		if err := apply(work, rebuilt, filepath.Join(dir+".patches", patch)); err != nil {
			return append(problems, fmt.Sprintf("%s.patches/%s does not apply to %s@%s: %v", label, patch, m.module, m.version, err)), nil
		}
	}
	for _, d := range compareTrees(rebuilt, dir) {
		problems = append(problems, label+": "+d)
	}
	return problems, nil
}

func readManifest(path string) (manifest, error) {
	f, err := os.Open(path)
	if err != nil {
		return manifest{}, errors.New("no manifest")
	}
	defer f.Close()
	var m manifest
	fields := map[string]*string{"module": &m.module, "version": &m.version, "sum": &m.sum}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, _ := strings.Cut(line, " ")
		field, ok := fields[key]
		if !ok || *field != "" {
			return manifest{}, fmt.Errorf("manifest line %q: each of module, version and sum once", line)
		}
		*field = strings.TrimSpace(value)
	}
	if err := sc.Err(); err != nil {
		return manifest{}, err
	}
	if m.module == "" || m.version == "" || !strings.HasPrefix(m.sum, "h1:") {
		return manifest{}, errors.New("the manifest needs a module, a version and an h1: sum")
	}
	return m, nil
}

// listPatches returns the patch files in order, and what is wrong with the
// directory: a file not named NNNN-<what>.patch, or numbers not 1, 2, 3...
func listPatches(dir string) (patches, bad []string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, []string{err.Error()}
	}
	for _, e := range entries {
		m := patchName.FindStringSubmatch(e.Name())
		if m == nil || e.IsDir() {
			bad = append(bad, fmt.Sprintf("%s is not a patch named NNNN-<what>.patch", e.Name()))
			continue
		}
		if n, _ := strconv.Atoi(m[1]); n != len(patches)+1 {
			bad = append(bad, fmt.Sprintf("%s: patches are numbered from 0001 with no gap", e.Name()))
		}
		patches = append(patches, e.Name())
	}
	return patches, bad
}

// apply applies one patch to the tree with git apply, which takes the
// patches `git diff` writes, new files and modes included. Git looks for no
// repository above work, so the paths are the tree's. The machine's settings
// that convert line endings are overridden, so the patch's bytes are written
// as they are: Git for Windows sets core.autocrlf, which wrote CRLF.
func apply(work, tree, patch string) error {
	abs, err := filepath.Abs(patch)
	if err != nil {
		return err
	}
	noAttributes := filepath.Join(work, "no-attributes")
	if err := os.WriteFile(noAttributes, nil, 0o644); err != nil {
		return err
	}
	cmd := exec.Command("git", "-c", "core.autocrlf=false", "-c", "core.eol=lf", "-c", "core.safecrlf=false",
		"-c", "core.attributesFile="+noAttributes, "apply", "--whitespace=nowarn", abs)
	cmd.Dir = tree
	cmd.Env = append(os.Environ(), "GIT_CEILING_DIRECTORIES="+work)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// copyTree copies the regular files of from to a new directory to, writable.
func copyTree(from, to string) error {
	return filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, path)
		target := filepath.Join(to, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("%s: not a regular file", path)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
}

// compareTrees lists every file that is not the same in both trees, byte
// for byte. Directories count only through the files in them.
func compareTrees(rebuilt, committed string) []string {
	a, errA := files(rebuilt)
	b, errB := files(committed)
	if err := errors.Join(errA, errB); err != nil {
		return []string{err.Error()}
	}
	var diffs []string
	for name := range a {
		if _, ok := b[name]; !ok {
			diffs = append(diffs, name+": upstream with the patches has it and the directory does not")
		}
	}
	for name, data := range b {
		want, ok := a[name]
		switch {
		case !ok:
			diffs = append(diffs, name+": the directory has it and upstream with the patches does not")
		case !bytes.Equal(want, data):
			diffs = append(diffs, name+": differs from upstream with the patches")
		}
	}
	sort.Strings(diffs)
	return diffs
}

func files(root string) (map[string][]byte, error) {
	out := map[string][]byte{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		out[filepath.ToSlash(rel)] = data
		return nil
	})
	return out, err
}
