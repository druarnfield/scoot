package local_test

// scoot suggest of a workbook given by its path (file sources spec #394,
// section 22): the draft is made from the file named, whatever characters its
// name holds, and its files key matches that file and none beside it.

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v4"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/filepattern"
	"github.com/druarnfield/scoot/internal/workbook/workbooktest"
)

// neighbourSales is a workbook laid out another way than novemberSales.
func neighbourSales() string {
	b := workbooktest.New()
	b.Sheet("Working").Row(1, "Ref", "Qty").Row(2, "R1", 1).Row(3, "R2", 2)
	return string(b.Bytes())
}

func TestSuggestDraftsFromTheFileNamedWhateverCharactersItsNameHolds(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, neighbour string
		// windows says a file on Windows may have the name.
		windows bool
	}{
		{"sales {a}.xlsx", "sales b.xlsx", true},
		{"sales }.xlsx", "sales b.xlsx", true},
		{"{a.xlsx", "b.xlsx", true},
		{"sales [ab].xlsx", "sales a.xlsx", true},
		{"~{a}.xlsx", "~b.xlsx", true},
		{"~sales~.xlsx", "sales.xlsx", true},
		{"sales *.xlsx", "sales b.xlsx", false},
		{"sales **.xlsx", "sales b.xlsx", false},
		{"~**.xlsx", "~b.xlsx", false},
		{"sales ?.xlsx", "sales b.xlsx", false},
		{`sales \*.xlsx`, `sales \b.xlsx`, false},
		{"sales\n11.xlsx", "sales b.xlsx", false},
	} {
		if runtime.GOOS == "windows" && !c.windows {
			continue
		}
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			for name, content := range map[string]string{c.name: novemberSales(), c.neighbour: neighbourSales()} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			// The neighbour is the newer, so that a pattern that matches
			// both picks it.
			if err := os.Chtimes(filepath.Join(dir, c.neighbour), time.Time{}, time.Now().Add(time.Hour)); err != nil {
				t.Fatal(err)
			}
			r, err := suggester(nil).Suggest(context.Background(), engine.SuggestRequest{Of: filepath.Join(dir, c.name)})
			if err != nil {
				t.Fatal(err)
			}
			if r.Workbook != c.name || r.Sheet != "Sales" || len(r.Unread) != 0 {
				t.Errorf("the draft is of %q, sheet %q, unread for %q; want %q, sheet Sales", r.Workbook, r.Sheet, r.Unread, c.name)
			}
			if p := r.Preview; p == nil || p.File != c.name || p.Matched != 1 || len(p.Problems) != 0 {
				t.Errorf("the preview is %+v, want %q alone", p, c.name)
			}
			var draft struct{ Files string }
			if err := yaml.Unmarshal([]byte(r.Draft), &draft); err != nil {
				t.Fatalf("the draft is no YAML: %v\n%s", err, r.Draft)
			}
			pattern, err := filepattern.Parse(draft.Files)
			if err != nil {
				t.Fatalf("the draft's files: %v", err)
			}
			if got := pattern.Match(c.name).Fit; got != filepattern.Fits || len(pattern.Parts()) > 0 {
				t.Errorf("files: %s does not match %q as it stands (%v, name parts %q)", draft.Files, c.name, got, pattern.Parts())
			}
			if got := pattern.Match(c.neighbour).Fit; got != filepattern.No {
				t.Errorf("files: %s matches %q beside it", draft.Files, c.neighbour)
			}
		})
	}
}

// A name that is not UTF-8 has no spelling in a pipeline file.
func TestSuggestRefusesAWorkbookWhoseNameNoPatternCanSpell(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" {
		t.Skip("only Linux keeps a file's name as the bytes it was given")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "sales-\xff.xlsx")
	if err := os.WriteFile(path, []byte(novemberSales()), 0o644); err != nil {
		t.Skipf("this file system takes no such name: %v", err)
	}
	_, err := suggester(nil).Suggest(context.Background(), engine.SuggestRequest{Of: path})
	refusedAs(t, err, engine.CodeSuggestRefused, `sales-\xff.xlsx" is not UTF-8`, "rename the file")
}

// A pipeline's name holds no dot, so an argument with one is a path, and the
// refusal says so to whoever meant a pipeline.
func TestSuggestSaysThatAnArgumentWithADotIsNoPipelinesName(t *testing.T) {
	t.Parallel()
	_, err := suggester(nil).Suggest(context.Background(), engine.SuggestRequest{Of: "orders.eu"})
	refusedAs(t, err, engine.CodeSuggestRefused, "orders.eu is not a workbook", "a pipeline's name holds no dot")
}

func refusedAs(t *testing.T, err error, code engine.ErrorCode, says ...string) {
	t.Helper()
	engErr, ok := err.(*engine.Error)
	if !ok || engErr.Code != code {
		t.Fatalf("the error is %v, want one of code %s", err, code)
	}
	for _, text := range says {
		if !strings.Contains(engErr.Message, text) {
			t.Errorf("the error is %q, want it to say %q", engErr.Message, text)
		}
	}
}
