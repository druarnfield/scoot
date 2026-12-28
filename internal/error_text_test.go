package internal_test

// ADR 0018: a failure is recognised by its type or its code, never by a
// library's text, which an upgrade may reword without a word. This test
// walks the source and fails where code matches on the text of an error
// outside the short list below. Each place on the list is one the library
// gives no type or code for, and has a test that makes the library itself
// produce the failure, so that a reworded text fails that test.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// matchedByText are the places that match on an error's text, as
// "file: the text", each with what holds it. A library's text is held by a
// test that makes the library itself produce the failure and fails where
// scoot no longer recognises it. A mark is a text of scoot's own, which
// scoot put into the error and reads back out of what DuckDB wraps it in.
var matchedByText = map[string]string{
	// Held by tests that need no server: each runs against one in its own
	// process.
	"sftpsource/sftpsource.go: \"unable to authenticate\"": "TestALoginTheSSHLibrarySaysWasRefusedIsRecognisedByItsText (internal/sftpsource/library_text_test.go)",
	"s3source/s3source.go: \"checksum did not match\"":     "TestTheSDKsChecksumFailureIsRecognisedByItsText (internal/s3source/library_text_test.go)",
	"s3source/s3source.go: \"TLS handshake timeout\"":      "TestTheHTTPClientsHandshakeTimeoutIsRecognisedByItsText (internal/s3source/library_text_test.go)",
	// DuckDB's refusal of a Parquet file with a BSON column, which has no
	// code: the test writes such a file and has DuckDB read its footer.
	"fileread/parquet.go: \"Unsupported converted type (20)\"": "TestAFileWithABSONColumnFailsByName (internal/fileread/parquet_test.go)",
	// The SQL Server driver gives a refused certificate and a refused TLS
	// handshake no type, and ADR 0018 says so. The tests need a SQL Server
	// with the test certificates.
	"mssql/encryption.go: \"x509:\"":                                                     "TestARefusedCertificateIsAdvisedByTheSettingInForce (internal/mssql/encryption_test.go)",
	"mssql/encryption.go: \"failed to parse certificate\"":                               "TestTheAdviceAfterARefusedHandshakeNamesOnlyWhatCanHelp (internal/mssql/error_test.go), which holds the text and not the library",
	"mssql/encryption.go: \"server certificate doesn't match the provided certificate\"": "TestARefusedCertificateIsAdvisedByTheSettingInForce (internal/mssql/encryption_test.go)",
	"mssql/encryption.go: (no literal text)":                                             "TestARefusedCertificateIsAdvisedByTheSettingInForce and TestARefusedHandshakeIsToldByTheSettingInForce (internal/mssql/encryption_test.go)",
	// Marks of scoot's own.
	"oracle/stage.go: (no literal text)": "a mark: unfitMark, which scoot's own conversion puts in the error",
	"ssas/stage.go: (no literal text)":   "a mark: refusalMark, which scoot's own conversion puts in the error",
}

// textMatchers are the functions that match on a text.
var textMatchers = map[string]bool{
	"strings.Contains": true, "strings.HasPrefix": true, "strings.HasSuffix": true, "strings.Index": true,
	"strings.EqualFold": true, "strings.ContainsAny": true, "strings.LastIndex": true, "strings.Cut": true,
	"bytes.Contains": true, "regexp.MatchString": true,
	".MatchString": true, ".FindString": true, ".FindStringSubmatch": true, ".FindStringIndex": true,
}

func TestNoFailureIsRecognisedByItsTextOutsideTheNamedPlaces(t *testing.T) {
	found := map[string]bool{}
	fset := token.NewFileSet()
	files := 0
	err := filepath.WalkDir(".", func(file string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(file, ".go") || strings.HasSuffix(file, "_test.go") ||
			strings.Contains(filepath.ToSlash(file), "/testdata/") {
			return err
		}
		// A package of test helpers recognises what its own fakes say.
		if dir := filepath.Base(filepath.Dir(file)); strings.HasSuffix(dir, "test") || dir == "testdb" || dir == "tools" {
			return nil
		}
		parsed, err := parser.ParseFile(fset, file, nil, 0)
		if err != nil {
			return err
		}
		files++
		for _, decl := range parsed.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			for _, text := range textMatches(fn) {
				found[filepath.ToSlash(file)+": "+text] = true
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if files < 100 {
		t.Fatalf("%d source files were walked: the test looks in the wrong place", files)
	}
	var places []string
	for place := range found {
		places = append(places, place)
	}
	sort.Strings(places)
	for _, place := range places {
		if _, named := matchedByText[place]; !named {
			t.Errorf("internal/%s\n  matches on the text of an error (ADR 0018): recognise the failure by its type or its code, or, where the library gives none, "+
				"name the place in matchedByText with a test that makes the library produce the failure", place)
		}
	}
	for place, test := range matchedByText {
		if !found[place] {
			t.Errorf("matchedByText names internal/%s (held by %s), and nothing there matches on that text now: take it off the list", place, test)
		}
	}
}

// textMatches are the texts a function matches an error's text against: the
// literal arguments of a text matcher one of whose arguments is the result
// of an Error method, or a variable given one in the function.
func textMatches(fn *ast.FuncDecl) []string {
	isText := map[string]bool{}
	ofError := func(e ast.Expr) bool {
		is := false
		ast.Inspect(e, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CallExpr:
				if sel, ok := n.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Error" && len(n.Args) == 0 {
					is = true
				}
			case *ast.Ident:
				if isText[n.Name] {
					is = true
				}
			}
			return !is
		})
		return is
	}
	// Twice, so that a text taken from a text taken from an error counts.
	for range 2 {
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if assign, ok := n.(*ast.AssignStmt); ok && len(assign.Lhs) == len(assign.Rhs) {
				for i, rhs := range assign.Rhs {
					if name, ok := assign.Lhs[i].(*ast.Ident); ok && name.Name != "_" && name.Name != "err" && ofError(rhs) && !isMessage(rhs) {
						isText[name.Name] = true
					}
				}
			}
			return true
		})
	}
	var out []string
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		name := "." + sel.Sel.Name
		if pkg, ok := sel.X.(*ast.Ident); ok && textMatchers[pkg.Name+name] {
			name = pkg.Name + name
		}
		if !textMatchers[name] {
			return true
		}
		about, literal := false, "(no literal text)"
		for _, arg := range call.Args {
			if lit, ok := arg.(*ast.BasicLit); ok && lit.Kind == token.STRING {
				if lit.Value == `"\n"` {
					return true // an error's first line is no match on its text
				}
				literal = lit.Value
			} else if ofError(arg) {
				about = true
			}
		}
		if about {
			out = append(out, literal)
		}
		return true
	})
	return out
}

// isMessage says an expression builds a message of scoot's own that holds an
// error's text, as fmt.Sprintf and fmt.Errorf do: matching on such a text is
// not caught here, and making one is no match.
func isMessage(e ast.Expr) bool {
	call, ok := e.(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkg.Name == "fmt"
}
