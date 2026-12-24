package project_test

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// savedFingerprints are the fingerprints of the declarations saved in
// testdata/declarations. They were worked out with sha256sum and again with
// Python, from the format docs/maintainers/changing-the-records.md gives, and
// not by scoot.
//
// They are never edited: runs already recorded hold fingerprints made by this
// method. A failure here means that the method changed. Put it back.
var savedFingerprints = map[string]string{
	"a_table":                      "f7746f1c294c1cbcf0f54a6de854fccde3f184dd69a867180c9c28e6f7b81eca",
	"an_inline_query":              "15b6b1036cc63842aabe6de056b4807291826f557381ac772ecd98428a52651c",
	"a_query_file":                 "c4825d6e3935327574af794ebe8bece8f678bde8f957cd402dd57464307ca0a8",
	"a_statement_and_values_files": "f44791d60ddecd651700a50776d62e153ce3748bf925364f0a98c7737a85c489",
	"a_values_file_alone":          "89c5d52630b1e867fdc08ec20081f6e850df4042a08865ba16c19b6ccc46fa80",
}

// savedDeclarations is the project of the saved declarations.
func savedDeclarations(t *testing.T) files {
	t.Helper()
	root := filepath.Join("testdata", "declarations")
	saved := files{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		saved[filepath.ToSlash(rel)] = string(content)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return saved
}

// fingerprintsOf is the fingerprint of each pipeline's declaration.
func fingerprintsOf(t *testing.T, f files) map[string]string {
	t.Helper()
	found := map[string]string{}
	for _, p := range loadValid(t, f).Pipelines {
		found[p.Name] = p.DeclarationFingerprint()
	}
	return found
}

func TestTheFingerprintsOfTheSavedDeclarationsNeverChange(t *testing.T) {
	saved := savedDeclarations(t)
	crlf := files{}
	for path, content := range saved {
		if strings.Contains(content, "\r") {
			t.Fatalf("%s is saved with CR in it", path)
		}
		crlf[path] = strings.ReplaceAll(content, "\n", "\r\n")
	}
	marked := files{}
	for path, content := range saved {
		marked[path] = "\uFEFF" + content
	}
	for name, copied := range map[string]files{"as saved": saved, "a CRLF copy": crlf, "with byte order marks": marked} {
		t.Run(name, func(t *testing.T) {
			got := fingerprintsOf(t, copied)
			if !maps.Equal(got, savedFingerprints) {
				t.Errorf("the fingerprints of the declarations:\n got %v\nwant %v", got, savedFingerprints)
			}
		})
	}

	// Only CR LF counts as LF, and only the first byte order mark is no part
	// of the text. The query file has each, a CR alone and a CR before a
	// CR LF. Worked out with Python.
	const odd = "\uFEFFSELECT 1 AS a\r\n-- x\ry\r\r\n"
	for name, tc := range map[string]struct{ query, want string }{
		"other carriage returns": {odd, "9624bc058e437ff415e50ceddfe68232f86eee33aac9d50fb0c5f98d347b8f1d"},
		"two byte order marks":   {"\uFEFF" + odd, "3e788b562f25f395d85c8da57d2ce15a8a589581222455c5489639928b854f00"},
	} {
		t.Run(name, func(t *testing.T) {
			got := fingerprintsOf(t, validProject().with(files{
				"pipelines/odd.yaml": "source: erp\nquery_file: odd.sql\ntarget: stg.odd\nstrategy: full\n",
				"queries/odd.sql":    tc.query,
			}))["odd"]
			if got != tc.want {
				t.Errorf("the fingerprint is %s, want %s", got, tc.want)
			}
		})
	}
}

func TestTheFingerprintChangesWithAnyOfTheDeclarationsFilesAndNothingElse(t *testing.T) {
	const (
		pipeline = "pipelines/a_statement_and_values_files.yaml"
		query    = "queries/sales_by_month.dax"
		values   = "queries/months.dax"
	)
	saved := savedDeclarations(t)
	before := savedFingerprints["a_statement_and_values_files"]
	of := func(t *testing.T, changes files) string {
		t.Helper()
		return fingerprintsOf(t, saved.with(changes))["a_statement_and_values_files"]
	}
	for name, tc := range map[string]struct {
		changes files
		same    bool
	}{
		"the pipeline file":                  {changes: files{pipeline: strings.Replace(saved[pipeline], "stg.sales", "stg.sold", 1)}},
		"a comment in the pipeline file":     {changes: files{pipeline: "# Nightly.\n" + saved[pipeline]}},
		"the query file":                     {changes: files{query: saved[query] + "ORDER BY Sales[Month]\n"}},
		"a comment in the query file":        {changes: files{query: "// All of it.\n" + saved[query]}},
		"the values statement's file":        {changes: files{values: "EVALUATE VALUES('Date'[Month])\n"}},
		"a comment in the values statement":  {changes: files{values: "// Months.\n" + saved[values]}},
		"a line moved from one to the other": {changes: files{query: saved[query] + "// Every month the cube holds.\n", values: "EVALUATE VALUES(Sales[Month])\n"}},
		"the last line break of a file":      {changes: files{query: strings.TrimSuffix(saved[query], "\n")}},
		"the pipeline file's directory":      {changes: files{"pipelines/cube/a_statement_and_values_files.yaml": saved[pipeline], pipeline: ""}, same: true},
		"the source's file":                  {changes: files{"sources/sales_cube.yaml": saved["sources/sales_cube.yaml"] + "chunk_connections: 2\n"}, same: true},
		"another pipeline's files":           {changes: files{"queries/finance/returns.sql": "SELECT 1 AS a\n"}, same: true},
	} {
		t.Run(name, func(t *testing.T) {
			if got := of(t, tc.changes); (got == before) != tc.same {
				t.Errorf("before %s, after %s; want the same: %t", before, got, tc.same)
			}
		})
	}

	// The name of a pipeline's file is not part of its fingerprint either.
	renamed := fingerprintsOf(t, saved.with(files{pipeline: "", "pipelines/sales.yaml": saved[pipeline]}))["sales"]
	if renamed != before {
		t.Errorf("before %s, and %s under another name", before, renamed)
	}
	for _, host := range []string{"cube01.example.internal", "cube02.example.internal"} {
		t.Setenv("CUBE_HOST", host)
		if got := of(t, nil); got != before {
			t.Errorf("with CUBE_HOST=%s the fingerprint is %s, want %s", host, got, before)
		}
	}
}
