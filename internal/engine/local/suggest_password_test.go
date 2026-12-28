package local_test

// scoot suggest of an encrypted workbook given by its path (the fix pass of
// spec #394, the owner's ruling): --password-env names the variable that
// holds its password.

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
)

func TestSuggestOpensAnEncryptedWorkbookGivenByItsPathWithThePasswordOfTheVariableNamed(t *testing.T) {
	t.Parallel()
	locked, err := os.ReadFile(filepath.Join(messyWorkbooks, "payroll-2026-10-protected-agile.xlsx"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	writeIn(t, dir, map[string]string{"payroll-2026-10.xlsx": string(locked)})
	of := filepath.Join(dir, "payroll-2026-10.xlsx")
	vars := map[string]string{"PAYROLL_PASSWORD": "Harbour-Lane-26"}
	r, err := suggester(vars).Suggest(context.Background(), engine.SuggestRequest{Of: of, PasswordEnv: "PAYROLL_PASSWORD"})
	if err != nil {
		t.Fatal(err)
	}
	// The draft declares the password by its variable, never its value, and
	// its preview opens the workbook with it.
	if !strings.Contains(r.Draft, "excel:\n  password: {env: PAYROLL_PASSWORD}\n") || strings.Contains(r.Draft, "Harbour") {
		t.Errorf("the draft is\n%s", r.Draft)
	}
	if p := r.Preview; p == nil || len(p.Problems) != 0 || len(rowsRead(*p)) == 0 {
		t.Errorf("the preview is %+v", p)
	}

	// The variable unset is refused before anything is read.
	_, err = suggester(nil).Suggest(context.Background(), engine.SuggestRequest{Of: of, PasswordEnv: "PAYROLL_PASSWORD"})
	if errorCode(err) != engine.CodeMissingEnvVar || !strings.Contains(err.Error(), "PAYROLL_PASSWORD") {
		t.Errorf("with the password's variable unset: %v", err)
	}
	// With no variable named, the refusal says how one is.
	_, err = suggester(vars).Suggest(context.Background(), engine.SuggestRequest{Of: of})
	if errorCode(err) != engine.CodeSuggestRefused || !strings.Contains(err.Error(), "the workbook is encrypted") || !strings.Contains(err.Error(), "--password-env NAME") {
		t.Errorf("an encrypted workbook with no variable named: %v", err)
	}
	// A name that is no variable's is refused, and not written into a draft.
	_, err = suggester(vars).Suggest(context.Background(), engine.SuggestRequest{Of: of, PasswordEnv: "Harbour-Lane-26"})
	if errorCode(err) != engine.CodeSuggestRefused || !strings.Contains(err.Error(), "--password-env takes the name of an environment variable") || strings.Contains(err.Error(), "Harbour") {
		t.Errorf("a password given in place of a variable's name: %v", err)
	}
}

func TestSuggestOfAPipelineTakesItsPasswordFromThePipelineAlone(t *testing.T) {
	t.Parallel()
	s := newPreviewed(t, "")
	writeIn(t, s.dir, map[string]string{"pipelines/orders.yaml": "source: share\nfiles: branch-sales-*.xlsx\nformat: excel\n"})
	s.put(t, "branch-sales-11.xlsx", novemberSales())
	_, err := suggester(map[string]string{"SHARE_ROOT": s.root, "X": "y"}).Suggest(context.Background(), engine.SuggestRequest{ProjectDir: s.dir, Of: "orders", PasswordEnv: "X"})
	if errorCode(err) != engine.CodeSuggestRefused || !strings.Contains(err.Error(), "--password-env is for a workbook given by its path: the pipeline orders declares its own password, as excel.password") {
		t.Errorf("--password-env beside a pipeline: %v", err)
	}
}
