// Package internal_test holds the one test that enforces the import rules of
// the step 1 spec, section 17 ("Modules").
package internal_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// A test that logs in to its binary's database takes its settings from
// testdb.Target, which makes the database. The settings alone, with the
// database's name put into them, name one that may not be there yet: such a
// test passes only when another has asked for a fixture before it (#315).
func TestNoTestNamesItsDatabaseWithoutMakingIt(t *testing.T) {
	files := 0
	err := filepath.WalkDir(".", func(file string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(file, "_test.go") || file == "imports_test.go" {
			return err
		}
		files++
		text, err := os.ReadFile(file)
		if strings.Contains(string(text), "testdb.MSSQL(testdb.Database())") {
			t.Errorf("internal/%s: use testdb.Target(t) for the settings of the test's own database", filepath.ToSlash(file))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if files == 0 {
		t.Error("no test file was read")
	}
}

const (
	modulePath = "github.com/druarnfield/scoot"
	driverPath = "github.com/duckdb/"
	// ntlmPath is the one module the XMLA client imports beyond the standard
	// library (SSAS source spec #123, section 14).
	ntlmPath = "github.com/Azure/go-ntlmssp"
	// sharedFunction is the one table function (ADR 0015), and duckDBPath
	// the one module beyond the standard library it imports.
	sharedFunction = "internal/tablefunc"
	duckDBPath     = "github.com/duckdb/duckdb-go/v2"
	// formatReader is the Excel format reader (ADR 0027), which imports the
	// standard library only.
	formatReader = "internal/workbook"
	// oraPath is go-ora, held in third_party/ with scoot's changes (Go
	// drivers spec #209, section 6): any version of it.
	oraPath = "github.com/sijms/go-ora"
	// mssqldbPath is go-mssqldb, held in third_party/ too.
	mssqldbPath = "github.com/microsoft/go-mssqldb"
	// sftpPath and sshPath are the libraries of the sftp file source (file
	// sources spec #394, section 25): its driver is their only importer.
	sftpPath = "github.com/pkg/sftp"
	sshPath  = "golang.org/x/crypto/ssh"
	// ftpPath is the library of the ftp file source, by the same rule.
	ftpPath = "github.com/jlaffaye/ftp"
	// awsPath and smithyPath are the libraries of the s3 file source: its
	// driver is their only importer. awsConfigPath is the SDK's
	// configuration loader, which finds credentials no source file names
	// (ADR 0028): nothing imports it, and scoot's module does not hold it.
	awsPath       = "github.com/aws/aws-sdk-go-v2"
	smithyPath    = "github.com/aws/smithy-go"
	awsConfigPath = "github.com/aws/aws-sdk-go-v2/config"
)

// The modules of section 17, by their path under internal/.
var (
	pure   = []string{"project", "source", "definition", "plan"}
	access = []string{"duck", "mssql", "oracle"}
	// kinds are the packages of the source kinds, one each.
	kinds = []string{"oracle", "sqlserver", "ssas", "sftpsource", "ftpsource", "s3source"}
	// text are the two leaves that write a name, a value or a number into
	// text. They import the standard library only, and any package but
	// engine may import them, as any may import engine.
	text = []string{"internal/sqltext", "internal/numtext"}
	// client is the XMLA client and its test package (SSAS source spec #123,
	// section 14). They import nothing of scoot's and never DuckDB, so that
	// the client can be lifted into a module of its own. binxml is its
	// binary XML decoder, held to the standard library as they are.
	client = []string{"internal/xmla", "internal/xmla/xmlatest", "internal/xmla/binxml"}
)

// allowed lists, for every package in the module, which of scoot's own
// packages it may import. A package missing from this table fails the test:
// adding a package means deciding where it sits.
//
// Any package but engine may import engine, the contract.
var allowed = map[string][]string{
	// The command's main is the only package outside internal/.
	"cmd/scoot": {"internal/cli"},

	// "cli imports engine and engine/local and nothing else of scoot's."
	"internal/cli": {"internal/engine", "internal/engine/local"},

	// "engine imports the standard library only."
	"internal/engine": {},

	// "Only pipelinerun and engine/local import across the access, state and
	// pure modules."
	//
	// Neither names a source kind (Go drivers spec #209, section 4): a source
	// is reached through extract. The mssql they import is the instance the
	// target is on.
	"internal/engine/local": in("engine", pure, "duck", "mssql", "state", "extract", "pipelinerun", "suggest"),
	"internal/pipelinerun":  in("engine", pure, "duck", "mssql", "state", "extract", "suggest"),

	// extract is the one interface to every source kind, and the one switch
	// that turns a source declaration into a connected source (ADR 0012).
	"internal/extract": in("engine", pure, "duck", kinds, "filesource", "filepattern", "fileread", "fetched", "suggest"),

	// The file sources (file sources spec #394, section 25). filesource is
	// the driver interface of the file source kinds, and the local driver:
	// it imports the standard library only, and the driver of a remote kind
	// is a package of its own, the only importer of its library. conversion
	// is the one conversion of a value that arrives as text (ADR 0026). Both
	// are pure: neither imports DuckDB or a driver.
	"internal/filesource": {},
	// The one suite of list-and-fetch cases every file source kind passes.
	// Only tests import it.
	"internal/filesource/drivertest": in("filesource"),
	// fakesource is a file source in the test's own process, for the faults
	// of a fetch that no container shows at an exact byte (ADR 0020). Only
	// tests import it.
	"internal/filesource/fakesource": in("filesource"),
	// fetched keeps the folders of fetched copies: each one's lock, the sweep
	// of those nobody holds, and the free space beside them. It imports the
	// standard library and the system's calls only.
	"internal/fetched": {},
	// sftpsource is the driver of the sftp file source: the only importer of
	// the SFTP and SSH libraries, and of scoot's own it imports the driver
	// interface alone. Only extract imports it. sftptest puts the tests'
	// data files on the SFTP server of compose.yaml; only tests import it.
	"internal/sftpsource":          in("filesource"),
	"internal/sftpsource/sftptest": in("sftpsource", "testdb"),
	// ftpsource is the driver of the ftp file source, by the same rules, and
	// ftptest puts the tests' data files on the FTP servers of compose.yaml.
	"internal/ftpsource":         in("filesource"),
	"internal/ftpsource/ftptest": in("ftpsource", "testdb"),
	// s3source is the driver of the s3 file source: the only importer of
	// the AWS SDK, and of scoot's own it imports the driver interface
	// alone. Only extract imports it. s3test puts the tests' data files in
	// the S3-compatible store of compose.yaml; only tests import it.
	"internal/s3source":        in("filesource"),
	"internal/s3source/s3test": in("s3source", "testdb"),
	// filepattern is the pattern matcher (ADR 0023), pure as they are: it
	// imports the standard library only.
	"internal/filepattern": {},
	"internal/conversion":  in("definition", "numshown"),
	// numshown renders the number as shown (ADR 0029). It is pure as the
	// conversion is, and imports the standard library only.
	"internal/numshown": {},
	// fileread holds the format readers: it reads a file set into an extract
	// table, through the conversion and the shared table function. It knows
	// no source kind, and only extract imports it.
	// workbook is its Excel format reader.
	"internal/fileread": in("definition", "duck", "tablefunc", "conversion", "workbook", "filepattern", "numshown", "suggest"),
	// suggest is the guess of scoot suggest (file sources spec #394, section
	// 22): the draft of a sheet table's declaration, from cells it is handed.
	// It is pure, and beyond the standard library imports the pattern
	// matcher alone. fileread hands it a workbook's cells, and pipelinerun
	// and engine/local ask it for the draft.
	"internal/suggest": in("filepattern"),
	// The Parquet files the tests write: DuckDB's own writer, and a footer
	// written by hand for the types that writer has none of. Only tests
	// import it.
	"internal/fileread/parquettest": in("duck"),

	// The pure modules import each other and the contract, never an access
	// module.
	"internal/project":    in("engine", pure, "filepattern", "conversion"),
	"internal/source":     in("engine", pure),
	"internal/definition": in("engine", pure),
	"internal/plan":       in("engine", pure),

	// "mssql and oracle import duck. The access modules import the pure
	// ones, never the reverse."
	"internal/duck": in("engine", pure),
	// mssql also reads a SQL Server source through go-mssqldb, and decodes
	// its rows into the batches of the shared table function (Go drivers
	// spec #209, change 6).
	"internal/mssql": in("engine", pure, "duck", "tablefunc", "mssql/encoder"),
	// encoder is the bulk encoder, beneath mssql (ADR 0014): DuckDB's vectors
	// in, the rows of a bulk copy out. It knows no driver and imports nothing
	// of scoot's; mssql is its only importer.
	"internal/mssql/encoder": {},
	// oracle also decodes go-ora's rows into the batches of the shared
	// table function (Go drivers spec #209, change 4).
	"internal/oracle": in("engine", pure, "duck", "tablefunc"),

	// ssas is the counterpart of oracle for an SSAS source (SSAS source spec
	// #123, section 14): it is the only package that imports the XMLA
	// client. Its rows reach DuckDB through the shared table function. Only
	// extract imports it.
	"internal/ssas": append(in("engine", pure, "duck", "tablefunc"), "internal/xmla"),

	// sqlserver is the counterpart of oracle for a SQL Server source: it
	// connects through mssql, which holds the driver, and gives mssql's
	// errors.
	"internal/sqlserver": in("engine", pure, "duck", "mssql"),

	// tablefunc is the one table function through which rows read in Go
	// reach DuckDB, for every source kind (ADR 0015). It knows no driver:
	// beyond DuckDB and the standard library it imports nothing.
	"internal/tablefunc": in("engine", "duck"),

	// "state imports mssql", is handed a control transaction and never
	// opens a connection, so it does not import duck.
	"internal/state": in("engine", pure, "mssql"),

	// The integration harness: its fixtures and checks reach SQL Server
	// through go-mssqldb and Oracle through go-ora, and it gives the tests of
	// the access modules scoot's own connection. Only tests import it.
	"internal/testdb": in("engine", access),

	// The program that writes the published JSON Schemas (section 2).
	"internal/tools/schemas": in("project"),

	// The rebuild check of the changed drivers in third_party/ (Go drivers
	// spec #209, section 6). It imports the standard library only.
	"internal/tools/thirdparty": {},

	// The program that writes the licence texts of the modules scoot links,
	// for a release to carry (Go drivers spec #209, change R). It imports the
	// standard library only.
	"internal/tools/licences": {},

	// The program that makes a release's archives (the same change). It
	// imports the standard library only.
	"internal/tools/pack": {},

	// The program that measures the SSAS read floor (the SSAS reader spec
	// #581, section 11) imports the fake server, which plays a recorded
	// reply back for the headroom (#618), and otherwise the standard library
	// only. read is one read of it, in a process of its own: a pipeline's
	// extract stage over an SSAS source. It is built a second time over a
	// checkout of the release the floor is measured against. Its build that
	// measures, made with the tag scoot_readsplit, reads the marks that the
	// client, the SSAS reader and the table function set under that tag, and
	// writes its recording in the fake server's form.
	"internal/tools/ssasfloor":      in("xmla/xmlatest"),
	"internal/tools/ssasfloor/read": in("project", "duck", "extract", "ssas", "tablefunc", "xmla", "xmla/xmlatest"),

	// "sqltext and numtext import the standard library only."
	"internal/sqltext": {},
	"internal/numtext": {},

	// "xmla imports the standard library and Azure/go-ntlmssp only", and of
	// scoot its own binary XML decoder, which is a package beneath it and
	// goes wherever it does: the rows of a binary XML reply are read from
	// the decoder's items (the SSAS reader spec #581, section 5). Its fake
	// server is written against the specs alone and imports the standard
	// library only: it shares no code with the decoder.
	"internal/xmla":          {"internal/xmla/binxml"},
	"internal/xmla/xmlatest": {},
	// binxml is the binary XML decoder (the SSAS reader spec #581, section
	// 5): the bytes of a document in, a tree out, or its items one at a
	// time as it arrives. It is proved alone, and imports the standard
	// library only.
	"internal/xmla/binxml": {},

	// workbook is the Excel format reader (ADR 0027), proved alone: it
	// imports the standard library only, so neither DuckDB nor a driver.
	"internal/workbook": {},
	// workbooktest makes the small workbooks of other packages' tests, from
	// the standard library alone.
	"internal/workbook/workbooktest": {},
}

// usesDuckDB lists the packages that may import the DuckDB driver: the "Uses
// DuckDB: Yes" rows of section 17.
var usesDuckDB = []string{
	"internal/engine/local", "internal/duck", "internal/mssql", "internal/mssql/encoder", "internal/oracle", "internal/tablefunc",
	"internal/state", "internal/pipelinerun", "internal/testdb",
}

// usesGoOra lists the packages that may import go-ora: the Oracle package,
// and the tests' fixtures, which make and check Oracle tables through it.
var usesGoOra = []string{"internal/oracle", "internal/testdb"}

// usesGoMSSQLDB lists the packages that may import go-mssqldb: the tests'
// fixtures, and internal/mssql, the driver's only importer in the product,
// which reads a SQL Server source through it and holds an environment's
// control transaction, metadata, DDL and load on it (Go drivers spec #209,
// changes 6 and 7).
var usesGoMSSQLDB = []string{"internal/mssql", "internal/testdb"}

// usesSFTP lists the packages that may import the SFTP and SSH libraries:
// the driver of the sftp file source, and the package its tests and the
// engine's put data files on the test server with.
var usesSFTP = []string{"internal/sftpsource", "internal/sftpsource/sftptest"}

// ofSFTP reports whether an import is of one of those libraries.
func ofSFTP(imp string) bool {
	return imp == sftpPath || strings.HasPrefix(imp, sftpPath+"/") || imp == sshPath || strings.HasPrefix(imp, sshPath+"/")
}

// usesFTP lists the packages that may import the FTP library: the driver of
// the ftp file source alone. The tests' data files reach its servers through
// a folder of this machine.
var usesFTP = []string{"internal/ftpsource"}

// usesS3 lists the packages that may import the AWS SDK: the driver of the
// s3 file source, and the package its tests and the engine's put data files
// in the test store with.
var usesS3 = []string{"internal/s3source", "internal/s3source/s3test"}

// ofS3 reports whether an import is of the AWS SDK or of the library under
// it.
func ofS3(imp string) bool {
	return imp == awsPath || strings.HasPrefix(imp, awsPath+"/") || imp == smithyPath || strings.HasPrefix(imp, smithyPath+"/")
}

// The SDK's configuration loader reads the environment, shared profiles,
// single sign-on and the role of the machine. Scoot's module does not hold
// it, so nothing in scoot can call it.
func TestTheSDKsConfigurationLoaderIsNoPartOfScoot(t *testing.T) {
	mod, err := os.ReadFile(filepath.Join("..", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(mod), "\n") {
		for _, module := range []string{awsConfigPath, "github.com/aws/aws-sdk-go-v2/credentials"} {
			if fields := strings.Fields(line); len(fields) > 0 && fields[0] == module {
				t.Errorf("go.mod holds %s: it finds credentials no source file names (ADR 0028), and an s3 source is given its keys alone", module)
			}
		}
	}
}

// namesNoKind lists the packages that see a source only through extract:
// they neither import a kind's package nor ask a source which kind it is.
var namesNoKind = []string{"internal/engine/local", "internal/pipelinerun"}

// kindNames are what package project calls the kinds: the types a source
// file writes, and the fields and types of a source's declaration.
var kindNames = []string{
	"SourceOracle", "SourceSQLServer", "SourceSSAS", "SourceLocal", "SourceSFTP", "SourceFTP", "SourceS3",
	"Oracle", "SQLServer", "SSAS", "Local", "SFTP", "FTP", "S3",
	"OracleSource", "SQLServerSource", "SSASSource", "LocalSource", "SFTPSource", "FTPSource", "S3Source",
	"ResolvedOracleSource", "ResolvedSQLServerSource", "ResolvedSSASSource", "ResolvedLocalSource", "ResolvedSFTPSource", "ResolvedFTPSource", "ResolvedS3Source",
}

func TestTheEngineNamesNoSourceKind(t *testing.T) {
	for _, pkg := range namesNoKind {
		for _, kind := range in(kinds) {
			if slices.Contains(allowed[pkg], kind) {
				t.Errorf("the import rules let %s import the source kind %s", pkg, kind)
			}
		}
		files, err := filepath.Glob(filepath.Join("..", filepath.FromSlash(pkg), "*.go"))
		if err != nil || len(files) == 0 {
			t.Fatalf("%s: %d files, %v", pkg, len(files), err)
		}
		fset := token.NewFileSet()
		for _, file := range files {
			if strings.HasSuffix(file, "_test.go") {
				continue
			}
			f, err := parser.ParseFile(fset, file, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			ast.Inspect(f, func(n ast.Node) bool {
				if sel, ok := n.(*ast.SelectorExpr); ok && slices.Contains(kindNames, sel.Sel.Name) {
					t.Errorf("%s names a source kind, %s: only internal/extract tells the kinds apart", fset.Position(sel.Sel.Pos()), sel.Sel.Name)
				}
				return true
			})
		}
	}
}

func in(parts ...any) []string {
	var out []string
	for _, p := range parts {
		switch p := p.(type) {
		case string:
			out = append(out, "internal/"+p)
		case []string:
			for _, s := range p {
				out = append(out, "internal/"+s)
			}
		}
	}
	return out
}

func TestImportRules(t *testing.T) {
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	imports := packageImports(t, root)

	for pkg := range allowed {
		if _, ok := imports[pkg]; !ok {
			t.Errorf("%s: section 17 names this package but it does not exist", pkg)
		}
	}

	pkgs := make([]string, 0, len(imports))
	for pkg := range imports {
		pkgs = append(pkgs, pkg)
	}
	sort.Strings(pkgs)

	for _, pkg := range pkgs {
		may, known := allowed[pkg]
		if !known {
			t.Errorf("%s: not in the import rules; add it to the table in this test", pkg)
			continue
		}
		if pkg != "cmd/scoot" && !strings.HasPrefix(pkg, "internal/") {
			t.Errorf("%s: everything but the command's main is internal", pkg)
		}
		for _, imp := range imports[pkg] {
			checkImport(t, pkg, imp, may)
			if ofS3(imp) && !slices.Contains(usesS3, pkg) {
				t.Errorf("%s imports %s; only %v import the AWS SDK", pkg, imp, usesS3)
			}
		}
	}
}

// checkImport holds one import of a package to the rules: may is what of
// scoot's own the package may import. The first rule that applies decides.
func checkImport(t *testing.T, pkg, imp string, may []string) {
	t.Helper()
	checkFTPImport(t, pkg, imp)
	switch {
	case strings.HasPrefix(imp, modulePath+"/"):
		dep := strings.TrimPrefix(imp, modulePath+"/")
		if slices.Contains(text, dep) && pkg != "internal/engine" && !slices.Contains(text, pkg) && !(pkg == "internal/cli" && dep == "internal/sqltext") {
			return
		}
		if !slices.Contains(may, dep) {
			t.Errorf("%s imports %s; it may import only %v", pkg, dep, may)
		}
	case (pkg == "internal/engine" || slices.Contains(text, pkg)) && !standardLibrary(imp):
		t.Errorf("%s imports %s; it imports the standard library only", pkg, imp)
	case pkg == sharedFunction && !standardLibrary(imp) && imp != duckDBPath:
		t.Errorf("%s imports %s; the shared table function knows no driver, and imports the standard library and %s only", pkg, imp, duckDBPath)
	case pkg == formatReader && !standardLibrary(imp):
		t.Errorf("%s imports %s; the Excel format reader imports the standard library only", pkg, imp)
	case slices.Contains(client, pkg) && !standardLibrary(imp) && !(pkg == "internal/xmla" && imp == ntlmPath):
		t.Errorf("%s imports %s; the XMLA client imports the standard library and %s only, and its test package the standard library only", pkg, imp, ntlmPath)
	case strings.HasPrefix(imp, driverPath) && !slices.Contains(usesDuckDB, pkg):
		t.Errorf("%s imports %s; it does not use DuckDB", pkg, imp)
	case (imp == oraPath || strings.HasPrefix(imp, oraPath+"/")) && !slices.Contains(usesGoOra, pkg):
		t.Errorf("%s imports %s; only %v import go-ora", pkg, imp, usesGoOra)
	case (imp == mssqldbPath || strings.HasPrefix(imp, mssqldbPath+"/")) && !slices.Contains(usesGoMSSQLDB, pkg):
		t.Errorf("%s imports %s; only %v import go-mssqldb", pkg, imp, usesGoMSSQLDB)
	case ofSFTP(imp) && !slices.Contains(usesSFTP, pkg):
		t.Errorf("%s imports %s; only %v import the SFTP and SSH libraries", pkg, imp, usesSFTP)
	}
}

// checkFTPImport holds the FTP library to its one importer.
func checkFTPImport(t *testing.T, pkg, imp string) {
	t.Helper()
	if imp == ftpPath && !slices.Contains(usesFTP, pkg) {
		t.Errorf("%s imports %s; only %v import the FTP library", pkg, imp, usesFTP)
	}
}

// testDrivers lists the test files that import a driver their package may
// not, each with the drivers it imports and why. Every other test imports a
// driver only where its package may (usesDuckDB, usesGoOra, usesGoMSSQLDB):
// beyond that a test may import anything.
var testDrivers = map[string]struct {
	drivers []string
	why     string
}{
	"cmd/scoot/exe_windows_test.go":              {[]string{mssqldbPath}, "the Windows job's one test of the driver alone: the go-mssqldb scoot carries connecting under encrypt: strict on its own, beside scoot.exe"},
	"cmd/scoot/exe_windows_user_windows_test.go": {[]string{mssqldbPath}, "the driver's own NTLM login, which it makes off Windows, taken by the Windows job's server: scoot has no way to ask for it on Windows"},
	"internal/mssql/encoder/cells_test.go":       {[]string{mssqldbPath}, "the encoder's cells sent through the changed driver's encoded bulk copy, as the load sends them, with no internal/mssql between"},
}

// driverOf is the driver an import is of, or empty when it is of none.
func driverOf(imp string) string {
	switch {
	case strings.HasPrefix(imp, driverPath):
		return driverPath
	case imp == oraPath || strings.HasPrefix(imp, oraPath+"/"):
		return oraPath
	case imp == mssqldbPath || strings.HasPrefix(imp, mssqldbPath+"/"):
		return mssqldbPath
	case ofSFTP(imp):
		return sftpPath
	case imp == ftpPath:
		return ftpPath
	case ofS3(imp):
		return awsPath
	}
	return ""
}

// A test imports a driver only where its package may, or where testDrivers
// names the file and the driver. Every file is read, whatever its build
// constraints, so a test built only on Windows is held too.
func TestATestImportsADriverOnlyWhereTheRulesSay(t *testing.T) {
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	may := map[string][]string{driverPath: usesDuckDB, oraPath: usesGoOra, mssqldbPath: usesGoMSSQLDB, sftpPath: usesSFTP, ftpPath: usesFTP, awsPath: usesS3}
	used := map[string]bool{}
	for file, imports := range testImports(t, root) {
		pkg := path.Dir(file)
		for _, imp := range imports {
			driver := driverOf(imp)
			if driver == "" || slices.Contains(may[driver], pkg) {
				continue
			}
			if listed, ok := testDrivers[file]; ok && slices.Contains(listed.drivers, driver) {
				used[file+" "+driver] = true
				continue
			}
			t.Errorf("%s imports %s; a test imports a driver only where its package may (%v), or where testDrivers names the file and says why", file, imp, may[driver])
		}
	}
	for file, listed := range testDrivers {
		for _, driver := range listed.drivers {
			if !used[file+" "+driver] {
				t.Errorf("testDrivers lets %s import %s, for %s, and it does not: take it off the list", file, driver, listed.why)
			}
		}
	}
}

// testImports maps each test file under root (slash-separated, relative) to
// what it imports.
func testImports(t *testing.T, root string) map[string][]string {
	t.Helper()
	imports := map[string][]string{}
	walkGo(t, root, func(path string, f *ast.File) {
		if !strings.HasSuffix(path, "_test.go") {
			return
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			t.Fatal(err)
		}
		imports[filepath.ToSlash(rel)] = importsOf(t, f)
	})
	return imports
}

// importsOf is what a file imports.
func importsOf(t *testing.T, f *ast.File) []string {
	t.Helper()
	var out []string
	for _, spec := range f.Imports {
		imp, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, imp)
	}
	return out
}

// walkGo parses the imports of every Go file of the module under root,
// whatever its build constraints.
func walkGo(t *testing.T, root string, each func(path string, f *ast.File)) {
	t.Helper()
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if path != root && (strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") || name == "testdata" || name == "spikes") {
				return filepath.SkipDir
			}
			// A nested module (a spike, a changed driver) is not part of
			// this one.
			if path != root {
				if _, err := os.Stat(filepath.Join(path, "go.mod")); err == nil {
					return filepath.SkipDir
				}
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		each(path, f)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// packageImports maps each package directory under root (slash-separated,
// relative) to what its non-test files import. A test's imports are held by
// TestATestImportsADriverOnlyWhereTheRulesSay.
func packageImports(t *testing.T, root string) map[string][]string {
	t.Helper()
	imports := map[string][]string{}
	walkGo(t, root, func(path string, f *ast.File) {
		if strings.HasSuffix(path, "_test.go") {
			return
		}
		rel, err := filepath.Rel(root, filepath.Dir(path))
		if err != nil {
			t.Fatal(err)
		}
		pkg := filepath.ToSlash(rel)
		if _, ok := imports[pkg]; !ok {
			imports[pkg] = nil
		}
		for _, imp := range importsOf(t, f) {
			if !slices.Contains(imports[pkg], imp) {
				imports[pkg] = append(imports[pkg], imp)
			}
		}
	})
	return imports
}

// standardLibrary reports whether an import path is in the standard library:
// its first element has no dot.
func standardLibrary(imp string) bool {
	first, _, _ := strings.Cut(imp, "/")
	return !strings.Contains(first, ".")
}

// decoderFiles are scoot's decoders of a SQL Server source's rows.
var decoderFiles = []string{"mssql/decoder.go", "mssql/decode.go"}

// The decoders take from go-mssqldb what its raw row sink hands over and
// nothing else (Go drivers spec #209, change 6): the description of a
// column. Its bytes they read by [MS-TDS] alone, so that no change inside
// the driver changes a value scoot stages.
func TestTheSQLServerDecodersUseNoDriverInternals(t *testing.T) {
	fset := token.NewFileSet()
	for _, file := range decoderFiles {
		f, err := parser.ParseFile(fset, filepath.FromSlash(file), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		driver := ""
		for _, spec := range f.Imports {
			imp, _ := strconv.Unquote(spec.Path.Value)
			switch {
			case imp == mssqldbPath:
				driver = "mssql"
				if spec.Name != nil {
					driver = spec.Name.Name
				}
			case strings.HasPrefix(imp, mssqldbPath+"/"):
				t.Errorf("%s imports %s; the decoders import nothing from inside the driver", file, imp)
			case strings.HasPrefix(imp, driverPath) || strings.HasPrefix(imp, oraPath):
				t.Errorf("%s imports %s; the decoders import no other driver", file, imp)
			}
		}
		if driver == "" {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == driver && pkg.Obj == nil && sel.Sel.Name != "RawColumn" {
				t.Errorf("%s uses the driver's %s; the decoders use only RawColumn, which the sink hands over", fset.Position(sel.Pos()), sel.Sel.Name)
			}
			return true
		})
	}
}
