package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	upstreamModule  = "example.com/driver"
	upstreamVersion = "v1.2.3"
	upstreamSum     = "h1:upstream="
)

// A patch that adds one line to a.go, as `git diff` writes it.
const addLine = `Add a line

Why it is added.
---
diff --git a/a.go b/a.go
--- a/a.go
+++ b/a.go
@@ -1,2 +1,3 @@
 package driver

+// changed by scoot
`

// fixture is a repo root holding third_party/driver/ and what it is rebuilt
// from, with the module upstream as the fake proxy serves it.
type fixture struct {
	root, upstream string
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	f := fixture{root: t.TempDir(), upstream: t.TempDir()}
	f.write(t, f.upstream, "a.go", "package driver\n\n")
	f.write(t, f.upstream, "sub/b.go", "package sub\n")
	f.write(t, f.upstream, "go.mod", "module "+upstreamModule+"\n")
	tp := filepath.Join(f.root, "third_party")
	f.write(t, tp, "driver.manifest", "# a comment\nmodule "+upstreamModule+"\nversion "+upstreamVersion+"\nsum "+upstreamSum+"\n")
	f.write(t, tp, "driver.patches/0001-add-a-line.patch", addLine)
	f.write(t, tp, "driver/a.go", "package driver\n\n// changed by scoot\n")
	f.write(t, tp, "driver/sub/b.go", "package sub\n")
	f.write(t, tp, "driver/go.mod", "module "+upstreamModule+"\n")
	return f
}

func (fixture) write(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// proxy serves the fixture's upstream module at its version and sum, and
// nothing else.
func (f fixture) proxy(t *testing.T) fetcher {
	return func(module, version string) (string, string, error) {
		if module != upstreamModule || version != upstreamVersion {
			t.Errorf("fetched %s@%s; the manifest names %s@%s", module, version, upstreamModule, upstreamVersion)
		}
		return f.upstream, upstreamSum, nil
	}
}

func (f fixture) check(t *testing.T) []string {
	t.Helper()
	problems, err := check(f.root, f.proxy(t))
	if err != nil {
		t.Fatal(err)
	}
	return problems
}

func wantProblem(t *testing.T, problems []string, parts ...string) {
	t.Helper()
	for _, p := range problems {
		found := true
		for _, part := range parts {
			found = found && strings.Contains(p, part)
		}
		if found {
			return
		}
	}
	t.Errorf("no problem naming %q among %q", parts, problems)
}

func TestADirectoryThatIsUpstreamWithItsPatchesPasses(t *testing.T) {
	f := newFixture(t)
	if problems := f.check(t); len(problems) != 0 {
		t.Errorf("problems: %q", problems)
	}
}

func TestAChangeWithNoPatchFails(t *testing.T) {
	f := newFixture(t)
	f.write(t, filepath.Join(f.root, "third_party"), "driver/sub/b.go", "package sub\n\n// edited by hand\n")
	wantProblem(t, f.check(t), "third_party/driver", "sub/b.go", "differs")
}

func TestAFileAddedOrRemovedWithNoPatchFails(t *testing.T) {
	f := newFixture(t)
	tp := filepath.Join(f.root, "third_party")
	f.write(t, tp, "driver/extra.go", "package driver\n")
	if err := os.Remove(filepath.Join(tp, "driver", "go.mod")); err != nil {
		t.Fatal(err)
	}
	problems := f.check(t)
	wantProblem(t, problems, "extra.go", "the directory has it")
	wantProblem(t, problems, "go.mod", "the directory does not")
}

func TestAPatchThatDoesNotApplyFails(t *testing.T) {
	f := newFixture(t)
	f.write(t, f.upstream, "a.go", "package other\n\n")
	wantProblem(t, f.check(t), "0001-add-a-line.patch does not apply", upstreamModule+"@"+upstreamVersion)
}

func TestTheProxysHashMustBeTheManifests(t *testing.T) {
	f := newFixture(t)
	problems, err := check(f.root, func(module, version string) (string, string, error) {
		return f.upstream, "h1:another=", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	wantProblem(t, problems, "h1:another=", "the manifest says "+upstreamSum)
}

func TestADirectoryWithNoManifestFails(t *testing.T) {
	f := newFixture(t)
	f.write(t, filepath.Join(f.root, "third_party"), "unlisted/a.go", "package unlisted\n")
	problems := f.check(t)
	wantProblem(t, problems, "third_party/unlisted", "no manifest")
	wantProblem(t, problems, "third_party/unlisted", "no directory unlisted.patches")
}

func TestPatchesAreNumberedInOrderWithNoGap(t *testing.T) {
	f := newFixture(t)
	tp := filepath.Join(f.root, "third_party")
	f.write(t, tp, "driver.patches/0003-skipped-two.patch", "")
	f.write(t, tp, "driver.patches/notes.txt", "")
	problems := f.check(t)
	wantProblem(t, problems, "0003-skipped-two.patch", "no gap")
	wantProblem(t, problems, "notes.txt", "not a patch")
}

// Every directory is checked, each against its own manifest.
func TestEveryDirectoryIsChecked(t *testing.T) {
	f := newFixture(t)
	tp := filepath.Join(f.root, "third_party")
	other := t.TempDir()
	f.write(t, other, "c.go", "package second\n")
	f.write(t, tp, "second.manifest", "module example.com/second\nversion v0.1.0\nsum h1:second=\n")
	if err := os.MkdirAll(filepath.Join(tp, "second.patches"), 0o755); err != nil {
		t.Fatal(err)
	}
	f.write(t, tp, "second/c.go", "package second\n\n// edited by hand\n")
	problems, err := check(f.root, func(module, version string) (string, string, error) {
		if module == "example.com/second" {
			return other, "h1:second=", nil
		}
		return f.upstream, upstreamSum, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	wantProblem(t, problems, "third_party/second", "c.go", "differs")
	for _, p := range problems {
		if strings.Contains(p, "third_party/driver") {
			t.Errorf("the first directory is as rebuilt, yet: %s", p)
		}
	}
}

// A machine's git settings do not change the bytes a patch writes. Git for
// Windows sets core.autocrlf, which made git apply write CRLF line endings
// and every patched file differ.
func TestGitSettingsThatConvertLineEndingsChangeNothing(t *testing.T) {
	f := newFixture(t)
	config := filepath.Join(t.TempDir(), "gitconfig")
	f.write(t, filepath.Dir(config), "gitconfig", "[core]\n\tautocrlf = true\n\teol = crlf\n")
	t.Setenv("GIT_CONFIG_GLOBAL", config)
	if problems := f.check(t); len(problems) != 0 {
		t.Errorf("problems: %q", problems)
	}
}
