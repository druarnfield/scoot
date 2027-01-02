package binxml

// The documents' cases of the decoder: made from Microsoft's published
// documents and the decoder's interface, binxml.go, by a program whose
// author has seen nothing else of this package (the SSAS reader spec #581,
// "The independent harness"). Where a document leaves a parser a choice, a
// case expects what the interface says the decoder does.
// ../testdata/documents/README.md says what a case is. Nobody here writes,
// edits or regenerates one: the cases and the program,
// harness/ssas-documents, have an owner of their own.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"testing"
)

// documentsDir is the folder of the decoder's cases.
var documentsDir = filepath.Join("..", "testdata", "documents", "binxml")

// gotDirEnv names a folder: when it is set, what the decoder returned for
// each case that failed is written there, as <name>.got.json for a tree and
// <name>.got.txt for an error, to be handed to the case's author.
const gotDirEnv = "SCOOT_BINXML_GOT"

// A ruling is what the owner decided about a case the documents and this
// package disagree on (the SSAS reader spec #581, "The independent
// harness"). The case is kept, and
// docs/maintainers/where-ssas-departs-from-its-documents.md names it with
// the reason.
type ruling int

const (
	// refusedByDesign: the documents allow the document and the decoder
	// refuses it on purpose. The case passes when it is refused.
	refusedByDesign ruling = iota + 1
	// serverDeparts: real SSAS does not do what the documents say, and the
	// decoder reads the server. The case passes when the result is not the
	// documents'.
	serverDeparts
)

// binxmlRulings are the ruled cases of the decoder, by name.
var binxmlRulings = map[string]ruling{}

// docCase is the two files of a case.
type docCase struct {
	document []byte // <name>.binxml: the argument
	expected []byte // <name>.json: the tree, or the refusal
}

// result is what came of one case: problem is empty when it passed. got is
// what the decoder returned, a tree in the form or an error's text.
type result struct {
	problem string
	got     string
	refused bool
}

// readCases reads the pairs of a folder of the decoder's cases. A file that
// is half of no pair, or is named as no case is, is an error.
func readCases(dir string) (map[string]docCase, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	name := regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	cases := map[string]docCase{}
	for _, e := range entries {
		stem, kind, _ := strings.Cut(e.Name(), ".")
		if e.IsDir() || (kind != "binxml" && kind != "json") || !name.MatchString(stem) {
			return nil, fmt.Errorf("%s is not a case's file: a case is <name>.binxml and <name>.json", filepath.Join(dir, e.Name()))
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		if b == nil {
			b = []byte{}
		}
		c := cases[stem]
		if kind == "binxml" {
			c.document = b
		} else {
			c.expected = b
		}
		cases[stem] = c
	}
	for stem, c := range cases {
		if c.document == nil || c.expected == nil {
			return nil, fmt.Errorf("the case %s in %s is one file of two", stem, dir)
		}
	}
	return cases, nil
}

// refusal holds an error of the decoder's to the interface: an *Error that
// names a place in the document.
func refusal(err error, document []byte) string {
	var refused *Error
	if !errors.As(err, &refused) {
		return fmt.Sprintf("the decoder's error is a %T and not an *Error, so it names no place: %v", err, err)
	}
	if refused.Offset < 0 || refused.Offset > len(document) {
		return fmt.Sprintf("the decoder's error names byte %d of a document of %d bytes: %v", refused.Offset, len(document), err)
	}
	return ""
}

// checkCase decodes one case's document and compares the result with what
// the case expects, under its ruling if it has one.
func checkCase(c docCase, how ruling, decode func([]byte) (*Document, error)) result {
	want, err := parseExpected(c.expected)
	if err != nil {
		return result{problem: fmt.Sprintf("the case's .json is not in the form of an expected result: %v", err)}
	}
	tree, err := decode(c.document)
	var r result
	var same bool // whether the result is the one the case expects
	switch {
	case err != nil && tree != nil:
		return result{problem: fmt.Sprintf("the decoder returned a tree and an error: %v", err), got: err.Error(), refused: true}
	case err != nil:
		r.got, r.refused = err.Error(), true
		if problem := refusal(err, c.document); problem != "" {
			r.problem = problem
			return r
		}
		same = want.refusal
	default:
		if r.got, err = encodeTree(tree); err != nil {
			r.problem = fmt.Sprintf("the decoder returned a tree that is no tree of its description: %v", err)
			return r
		}
		if !want.refusal {
			wanted, err := encodeTree(want.tree)
			if err != nil {
				r.problem = fmt.Sprintf("the expected tree is not written: %v", err)
				return r
			}
			same = wanted == r.got
			if !same && how == 0 {
				r.problem = "the tree is not the expected one. " + firstDifference(wanted, r.got)
				return r
			}
		}
	}
	switch how {
	case refusedByDesign:
		if !r.refused {
			r.problem = "ruled refused by design, and it was read"
		}
	case serverDeparts:
		if same {
			r.problem = "ruled a departure of the server's, and the result is the documents'"
		}
	default:
		switch {
		case want.refusal && !r.refused:
			r.problem = fmt.Sprintf("expected a refusal (%s), and it was read", want.reason)
		case !want.refusal && r.refused:
			r.problem = fmt.Sprintf("expected a tree, got the error: %s", r.got)
		}
	}
	return r
}

// firstDifference says where two trees, written a node to a line, first
// differ.
func firstDifference(want, got string) string {
	w, g := strings.Split(want, "\n"), strings.Split(got, "\n")
	i := 0
	for i < len(w) && i < len(g) && w[i] == g[i] {
		i++
	}
	line := func(lines []string) string {
		if i >= len(lines) {
			return "(the tree has ended)"
		}
		return excerpt(strings.TrimSpace(lines[i]))
	}
	return fmt.Sprintf("Written a node to a line, they first differ at line %d:\nexpected: %s\n     got: %s", i+1, line(w), line(g))
}

// excerpt is the start of a line, for a failure's message. The whole of a
// case is in its files, and the whole of what came out where gotDirEnv says.
func excerpt(s string) string {
	if len(s) > 400 {
		return s[:400] + "..."
	}
	return s
}

// runFolder runs every case of a folder. It is an error when the folder is
// not a folder of cases, when a ruled case is not in it, and when no case
// ran.
func runFolder(dir string, rulings map[string]ruling, decode func([]byte) (*Document, error)) (map[string]result, error) {
	cases, err := readCases(dir)
	if err != nil {
		return nil, err
	}
	for name, how := range rulings {
		if _, ok := cases[name]; !ok {
			return nil, fmt.Errorf("the case %s has a ruling (%d) and is not in %s: a ruled case is kept", name, how, dir)
		}
	}
	results := map[string]result{}
	for name, c := range cases {
		results[name] = checkCase(c, rulings[name], decode)
	}
	if len(results) == 0 {
		return nil, fmt.Errorf("no case ran: %s holds none", dir)
	}
	return results, nil
}

// casesResults runs the folder of cases as the test over them does, and
// ends the test where no result is to be had.
func casesResults(t testing.TB, dir string, rulings map[string]ruling) map[string]result {
	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("%s is not there: the documents' cases are committed, and a run without them is not a pass (%d of them have rulings)", dir, len(rulings))
	}
	results, err := runFolder(dir, rulings, Decode)
	if err != nil {
		t.Fatal(err)
	}
	return results
}

// Every case of the decoder gives the tree the documents say, or is refused
// where they say so. The cases are committed: a run in which the folder is
// not there, or in which no case ran, fails.
func TestTheDecoderReadsTheDocumentsCases(t *testing.T) {
	results := casesResults(t, documentsDir, binxmlRulings)
	names := make([]string, 0, len(results))
	for name := range results {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		r := results[name]
		t.Run(name, func(t *testing.T) {
			if r.problem == "" {
				return
			}
			t.Error(r.problem)
			dir := os.Getenv(gotDirEnv)
			if dir == "" || r.got == "" {
				return
			}
			file := filepath.Join(dir, name+".got.json")
			if r.refused {
				file = filepath.Join(dir, name+".got.txt")
			}
			if err := os.WriteFile(file, []byte(r.got), 0o644); err != nil {
				t.Errorf("what the decoder returned was not written: %v", err)
			}
		})
	}
}

// The trees and the decoders of the tests below, which stand in for the
// documents' cases and for the decoder: no made-up case is ever in
// testdata/documents.
const (
	rootTree  = `{"version": 1, "xmldecl": null, "content": [{"element": {"uri": "", "prefix": "", "local": "root"}, "attributes": [], "content": [{"type": "SQL-INT", "value": 7}]}]}`
	otherTree = `{"version": 1, "xmldecl": null, "content": [{"element": {"uri": "", "prefix": "", "local": "root"}, "attributes": [], "content": [{"type": "SQL-INT", "value": 8}]}]}`
	refused   = `{"refused": "the version byte is 3 (2.1.1)"}`
)

func decodesTo(form string) func([]byte) (*Document, error) {
	return func([]byte) (*Document, error) {
		e, err := parseExpected([]byte(form))
		if err != nil {
			panic(err)
		}
		return e.tree, nil
	}
}

func refusesAt(offset int) func([]byte) (*Document, error) {
	return func([]byte) (*Document, error) {
		return nil, &Error{Offset: offset, Reason: "version 3"}
	}
}

func writeCases(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// The test over the cases can fail: a folder with no case in it is a
// failure and not a pass, and so is a case whose tree is not the decoder's.
func TestAFolderInWhichNoCaseRanFails(t *testing.T) {
	results, err := runFolder(writeCases(t, nil), nil, decodesTo(rootTree))
	if err == nil || !strings.Contains(err.Error(), "no case ran") {
		t.Fatalf("an empty folder gave %d results and the error %v, want the error that no case ran", len(results), err)
	}
}

func TestACaseIsHeldToWhatItExpects(t *testing.T) {
	document := "\xdf\xff\x01\xb0\x04"
	for name, c := range map[string]struct {
		expected string
		decode   func([]byte) (*Document, error)
		how      ruling
		problem  string // a phrase of the problem, or empty when the case passes
	}{
		"the expected tree":                   {rootTree, decodesTo(rootTree), 0, ""},
		"another tree":                        {rootTree, decodesTo(otherTree), 0, `got: {"type": "SQL-INT", "value": 8}`},
		"an error for a tree":                 {rootTree, refusesAt(2), 0, "expected a tree, got the error: binary XML, byte 2: version 3"},
		"the expected refusal":                {refused, refusesAt(2), 0, ""},
		"a refusal at the document's end":     {refused, refusesAt(len(document)), 0, ""},
		"a tree for a refusal":                {refused, decodesTo(rootTree), 0, "expected a refusal (the version byte is 3 (2.1.1)), and it was read"},
		"a refusal that names no place":       {refused, func([]byte) (*Document, error) { return nil, errors.New("no") }, 0, "names no place"},
		"a refusal past the document's end":   {refused, refusesAt(len(document) + 1), 0, "names byte 6 of a document of 5 bytes"},
		"a refusal before the document":       {refused, refusesAt(-1), 0, "names byte -1"},
		"a tree and an error":                 {rootTree, func(b []byte) (*Document, error) { d, _ := decodesTo(rootTree)(b); return d, &Error{} }, 0, "a tree and an error"},
		"no tree and no error":                {rootTree, func([]byte) (*Document, error) { return nil, nil }, 0, "no tree of its description"},
		"a tree that breaks the table":        {rootTree, func([]byte) (*Document, error) { return &Document{Version: 1, Content: []Node{Value{SQLInt, 7}}}, nil }, 0, "holds the Go type int"},
		"an expected result not in the form":  {`{"version": 1}`, decodesTo(rootTree), 0, "not in the form"},
		"ruled refused, and refused":          {rootTree, refusesAt(2), refusedByDesign, ""},
		"ruled refused, and read":             {rootTree, decodesTo(rootTree), refusedByDesign, "ruled refused by design, and it was read"},
		"ruled refused, with no place":        {rootTree, func([]byte) (*Document, error) { return nil, errors.New("no") }, refusedByDesign, "names no place"},
		"ruled a departure, and another tree": {rootTree, decodesTo(otherTree), serverDeparts, ""},
		"ruled a departure, and refused":      {rootTree, refusesAt(2), serverDeparts, ""},
		"ruled a departure, and the same":     {rootTree, decodesTo(rootTree), serverDeparts, "the result is the documents'"},
		"ruled a departure from a refusal":    {refused, refusesAt(2), serverDeparts, "the result is the documents'"},
	} {
		t.Run(name, func(t *testing.T) {
			r := checkCase(docCase{[]byte(document), []byte(c.expected)}, c.how, c.decode)
			switch {
			case c.problem == "" && r.problem != "":
				t.Fatalf("the case fails: %s", r.problem)
			case c.problem != "" && !strings.Contains(r.problem, c.problem):
				t.Fatalf("the problem does not say %q: %q", c.problem, r.problem)
			}
		})
	}
}

// A failure gives what the decoder returned, in the form the case's author
// reads: the tree as JSON, or the error's text.
func TestAFailedCaseGivesWhatCameOut(t *testing.T) {
	r := checkCase(docCase{[]byte{}, []byte(rootTree)}, 0, decodesTo(otherTree))
	if e, err := parseExpected([]byte(r.got)); err != nil || e.tree == nil {
		t.Fatalf("what came out is not a tree in the form (%v):\n%s", err, r.got)
	}
	r = checkCase(docCase{[]byte{}, []byte(rootTree)}, 0, refusesAt(0))
	if r.got != "binary XML, byte 0: version 3" || !r.refused {
		t.Fatalf("what came out is %q", r.got)
	}
}

func TestAFolderOfCasesIsRunWhole(t *testing.T) {
	dir := writeCases(t, map[string]string{
		"one-element.binxml": "\xdf\xff\x01\xb0\x04", "one-element.json": rootTree,
		"version-3.binxml": "\xdf\xff\x03\xb0\x04", "version-3.json": refused,
		"empty-document.binxml": "", "empty-document.json": refused,
	})
	results, err := runFolder(dir, nil, func(b []byte) (*Document, error) {
		if len(b) < 5 || b[2] != 1 {
			return refusesAt(min(2, len(b)))(b)
		}
		return decodesTo(rootTree)(b)
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 3 {
		t.Fatalf("%d cases ran, want 3", len(results))
	}
	for name, r := range results {
		if r.problem != "" {
			t.Errorf("%s fails: %s", name, r.problem)
		}
	}
	// The same folder under a decoder that reads everything fails on the
	// two refusals.
	results, _ = runFolder(dir, nil, decodesTo(rootTree))
	if results["version-3"].problem == "" || results["empty-document"].problem == "" || results["one-element"].problem != "" {
		t.Errorf("under a decoder that reads everything: %+v", results)
	}
	// A ruled case that is not in the folder is an error: a ruled case is
	// kept.
	if _, err := runFolder(dir, map[string]ruling{"nested-document": refusedByDesign}, decodesTo(rootTree)); err == nil || !strings.Contains(err.Error(), "a ruled case is kept") {
		t.Errorf("a ruling with no case gave the error %v", err)
	}
}

func TestAFolderOfCasesIsPairsAndNothingElse(t *testing.T) {
	for name, files := range map[string][]string{
		"half a pair":            {"one.binxml"},
		"the other half":         {"one.json"},
		"another kind of file":   {"one.binxml", "one.json", "one.txt"},
		"a name no case has":     {"One_Case.binxml", "One_Case.json"},
		"a file that is no case": {"notes.md"},
		"a second dot":           {"one.binxml", "one.tree.json"},
	} {
		t.Run(name, func(t *testing.T) {
			content := map[string]string{}
			for _, f := range files {
				content[f] = ""
			}
			if cases, err := readCases(writeCases(t, content)); err == nil {
				t.Fatalf("read as %d cases, want an error", len(cases))
			}
		})
	}
	cases, err := readCases(writeCases(t, map[string]string{"empty-document.binxml": "", "empty-document.json": refused}))
	if err != nil || len(cases) != 1 {
		t.Fatalf("a pair whose document is empty: %d cases and %v, want 1", len(cases), err)
	}
}

// verdict is a test's end as the test over the cases reached it: a
// testing.TB that records a skip or a failure where a real one would stop
// the test.
type verdict struct {
	testing.TB
	skipped, failed bool
	words           string
}

func (v *verdict) Skipf(format string, args ...any) {
	v.skipped, v.words = true, fmt.Sprintf(format, args...)
	runtime.Goexit()
}

func (v *verdict) Fatalf(format string, args ...any) {
	v.failed, v.words = true, fmt.Sprintf(format, args...)
	runtime.Goexit()
}

func (v *verdict) Fatal(args ...any) {
	v.failed, v.words = true, fmt.Sprint(args...)
	runtime.Goexit()
}

// The cases are committed, so a folder that is not there is a failure that
// names it, with or without a ruling: a run in which every case is gone is
// not a pass.
func TestTheCasesFolderGoneIsAFailure(t *testing.T) {
	gone := filepath.Join(t.TempDir(), "binxml")
	for what, rulings := range map[string]map[string]ruling{
		"no ruling": {},
		"a ruling":  {"nested-document": refusedByDesign},
	} {
		v := &verdict{TB: t}
		done := make(chan struct{})
		go func() {
			defer close(done)
			casesResults(v, gone, rulings)
		}()
		<-done
		if v.skipped || !v.failed || !strings.Contains(v.words, gone) {
			t.Errorf("with %s and no folder: skipped %v, failed %v, in the words %q; want a failure that names the folder", what, v.skipped, v.failed, v.words)
		}
	}
}
