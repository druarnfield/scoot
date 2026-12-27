package workbook

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// Scoot reads a workbook with code of its own (ADR 0027): excelize is not
// in the binary, and scoot's go.mod never names it, not even as a module
// another one needs.
func TestExcelizeIsNotInTheBinaryAndGoModDoesNotNameIt(t *testing.T) {
	for _, file := range []string{"../../go.mod", "../../go.sum"} {
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if len(text) == 0 {
			t.Fatalf("%s is empty", file)
		}
		if strings.Contains(strings.ToLower(string(text)), "excelize") {
			t.Errorf("%s names excelize", file)
		}
	}
	out, err := exec.Command("go", "list", "-deps", "../../cmd/scoot").CombinedOutput()
	if err != nil {
		t.Fatalf("listing what the binary is built from: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "github.com/druarnfield/scoot/internal/cli") {
		t.Fatalf("the list of what the binary is built from does not hold scoot's own packages:\n%s", out)
	}
	if strings.Contains(strings.ToLower(string(out)), "excelize") {
		t.Errorf("the binary is built from excelize")
	}
}
