package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fixture is a module that links example.com/linked and requires, without
// linking, example.com/unused. Each is a directory beside it, so nothing is
// downloaded.
type fixture struct{ root string }

func newFixture(t *testing.T) fixture {
	t.Helper()
	f := fixture{root: t.TempDir()}
	f.write(t, "go.mod", "module example.com/app\n\ngo 1.24\n\n"+
		"require (\n\texample.com/linked v1.0.0\n\texample.com/unused v1.0.0\n)\n\n"+
		"replace example.com/linked => ./deps/linked\n\nreplace example.com/unused => ./deps/unused\n")
	f.write(t, "cmd/app/main.go", "package main\n\nimport _ \"example.com/linked\"\n\nfunc main() {}\n")
	for _, dep := range []string{"linked", "unused"} {
		f.write(t, "deps/"+dep+"/go.mod", "module example.com/"+dep+"\n")
		f.write(t, "deps/"+dep+"/a.go", "package "+dep+"\n")
		f.write(t, "deps/"+dep+"/LICENSE", "The licence of "+dep+".\n")
	}
	return f
}

func (f fixture) write(t *testing.T, name, content string) {
	t.Helper()
	path := filepath.Join(f.root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (f fixture) generate(t *testing.T) string {
	t.Helper()
	out, err := generate(f.root, "./cmd/app", "linux", "amd64")
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func wantIn(t *testing.T, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("the file lacks %q:\n%.4000s", want, text)
		}
	}
}

func TestTheFileHoldsTheLicenceOfEveryLinkedModuleAndNoOther(t *testing.T) {
	text := newFixture(t).generate(t)
	wantIn(t, text, "example.com/linked", "The licence of linked.")
	if strings.Contains(text, "example.com/unused") {
		t.Errorf("the file names a module nothing links:\n%s", text)
	}
}

func TestALinkedModuleWithNoLicenceTextFailsAndIsNamed(t *testing.T) {
	f := newFixture(t)
	if err := os.Remove(filepath.Join(f.root, "deps", "linked", "LICENSE")); err != nil {
		t.Fatal(err)
	}
	// Neither a notice nor a licence further down is the module's licence.
	f.write(t, "deps/linked/NOTICE", "A notice.\n")
	f.write(t, "deps/linked/vendored/LICENSE", "Someone else's.\n")
	f.write(t, "deps/linked/licence_test.go", "package linked\n")

	_, err := generate(f.root, "./cmd/app", "linux", "amd64")
	if err == nil || !strings.Contains(err.Error(), "example.com/linked") {
		t.Fatalf("err = %v; want one that names example.com/linked", err)
	}
}

func TestEveryLicenceAndNoticeFileOfAModuleIsCarried(t *testing.T) {
	f := newFixture(t)
	if err := os.Remove(filepath.Join(f.root, "deps", "linked", "LICENSE")); err != nil {
		t.Fatal(err)
	}
	f.write(t, "deps/linked/LICENSE.txt", "The top licence.\n")
	f.write(t, "deps/linked/NOTICE", "A notice.\n")
	f.write(t, "deps/linked/PATENTS", "A patent grant.\n")
	f.write(t, "deps/linked/ATTRIBUTION.md", "Where it came from.\n")
	f.write(t, "deps/linked/internal/vendored/LICENSE", "Someone else's.\n")
	f.write(t, "deps/linked/testdata/LICENSE", "A test's.\n")
	f.write(t, "deps/linked/license.go", "package linked\n\n// source, not a licence\n")
	// Scoot's own tree holds a ported client with a licence of its own.
	f.write(t, "internal/ported/LICENSE", "The ported licence.\n")

	text := f.generate(t)
	wantIn(t, text, "The top licence.", "A notice.", "A patent grant.", "Where it came from.",
		"internal/vendored/LICENSE", "Someone else's.", "The ported licence.")
	for _, unwanted := range []string{"A test's.", "source, not a licence", "The licence of unused."} {
		if strings.Contains(text, unwanted) {
			t.Errorf("the file holds %q", unwanted)
		}
	}
	if strings.Contains(text, f.root) {
		t.Errorf("the file names the directory it was built in")
	}
}

// Scoot's own licence and notice are carried beside the file, as LICENSE and
// NOTICE (#235): the file is what is not scoot's own, and what is ported into
// scoot's tree is not.
func TestTheFileLeavesOutTheProgramsOwnLicenceAndNoticeButNotWhatIsPortedIntoIt(t *testing.T) {
	f := newFixture(t)
	f.write(t, "LICENSE", "The program's own licence.\n")
	f.write(t, "NOTICE", "The program's own notice.\n")
	f.write(t, "internal/ported/LICENSE", "The ported licence.\n")
	f.write(t, "internal/ported/ATTRIBUTION.md", "Where the port came from.\n")

	text := f.generate(t)
	wantIn(t, text, "internal/ported/LICENSE", "The ported licence.", "Where the port came from.")
	for _, unwanted := range []string{"The program's own licence.", "The program's own notice."} {
		if strings.Contains(text, unwanted) {
			t.Errorf("the file holds %q", unwanted)
		}
	}
}

// A changed driver the product does not link yet is carried all the same.
func TestEveryDriverHeldInThirdPartyIsCarried(t *testing.T) {
	f := newFixture(t)
	f.write(t, "go.mod", "module example.com/app\n\ngo 1.24\n\n"+
		"require (\n\texample.com/linked v1.0.0\n\texample.com/held v1.0.0\n)\n\n"+
		"replace example.com/linked => ./deps/linked\n\nreplace example.com/held => ./third_party/held\n")
	f.write(t, "third_party/held/go.mod", "module example.com/held\n")
	f.write(t, "third_party/held/LICENSE", "The licence of the held driver.\n")

	wantIn(t, f.generate(t), "example.com/held v1.0.0", "third_party/held", "The licence of the held driver.")
}

// The binary holds Go's standard library and runtime, which are no module.
func TestTheFileHoldsTheLicenceOfGoItself(t *testing.T) {
	wantIn(t, newFixture(t).generate(t), "Go standard library", "The Go Authors")
}

func TestScootsFileNamesBothChangedDriversAndDuckDBsBinding(t *testing.T) {
	for goos, lib := range map[string]string{"linux": "linux-amd64", "windows": "windows-amd64"} {
		out, err := generate("../../..", "./cmd/scoot", goos, "amd64")
		if err != nil {
			t.Fatal(err)
		}
		wantIn(t, string(out),
			"github.com/sijms/go-ora/v3 ", "third_party/go-ora",
			"github.com/microsoft/go-mssqldb ", "third_party/go-mssqldb",
			"github.com/duckdb/duckdb-go/v2 ", "github.com/duckdb/duckdb-go-bindings ",
			"go.duckdb.org/libduckdb/"+lib+" ", "Stichting DuckDB Foundation",
			"internal/xmla/LICENSE")
	}
}
