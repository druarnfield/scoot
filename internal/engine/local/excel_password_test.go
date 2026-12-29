package local_test

// An encrypted workbook through a pipeline run and through scoot preview
// (file sources spec #394, sections 4 and 11; ADR 0027; issue #419): it
// loads with the password its pipeline declares by an environment variable,
// each way it does not open has its own sentence, and the password is in
// nothing scoot says or keeps.

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// Both passwords are made up: the first is the generator's, of the payroll
// workbooks, and the second opens nothing.
const (
	payrollPassword = "Harbour-Lane-26"
	otherPassword   = "Quay-Street-19"
)

const payrollColumns = "columns:\n  emp_no: nvarchar(10)\n  name: nvarchar(60)\n  pay_date: date\n  gross: float\n  deductions: float\n  net: float\n"

// payrollPipeline reads one payroll workbook; variable is the variable its
// password is read from, or empty where it declares none.
func payrollPipeline(f *testdb.Fixture, name, workbook, variable string) string {
	password := ""
	if variable != "" {
		password = "  password: {env: " + variable + "}\n"
	}
	return "source: share\nfiles: " + workbook + "\nformat: excel\ntarget: " + f.Table(name) + "\nstrategy: full\nexcel:\n" + password +
		"  every_row_has: [emp_no]\n  drop_rows: [Total]\n" + payrollColumns
}

func payrollWorkbook(t *testing.T, name string) []byte {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(messyWorkbooks, name))
	if err != nil {
		t.Fatal(err)
	}
	return content
}

func TestARunRefusesAnUnsetWorkbookPasswordBeforeItReadsAnything(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := workbooks(t, f, map[string]string{
		"payroll": payrollPipeline(f, "payroll", "payroll.xlsx", "PAYROLL_PASSWORD"),
		"plain":   payrollPipeline(f, "plain", "plain.xlsx", ""),
	})
	// No workbook is there: were the share read, the run would say so.
	for name, value := range map[string]*string{"unset": nil, "set and empty": new(string)} {
		if value != nil {
			s.vars["PAYROLL_PASSWORD"] = *value
		}
		_, _, err := runWith(t, env(s.vars), engine.RunRequest{ProjectDir: s.dir}, nil)
		if engErr := engineError(t, err, engine.CodeMissingEnvVar); !strings.Contains(engErr.Message, "the environment variable PAYROLL_PASSWORD must be set and not empty") {
			t.Errorf("%s: %s", name, engErr.Message)
		}
		// A preview of the pipeline refuses it the same way.
		_, err = local.New(engine.Options{LookupEnv: env(s.vars)}).Preview(context.Background(), engine.PreviewRequest{ProjectDir: s.dir, Pipeline: "payroll"})
		if engErr := engineError(t, err, engine.CodeMissingEnvVar); !strings.Contains(engErr.Message, "PAYROLL_PASSWORD") {
			t.Errorf("%s, previewed: %s", name, engErr.Message)
		}
	}
	// Only a selected pipeline's password is needed.
	result, _, err := runWith(t, env(s.vars), engine.RunRequest{ProjectDir: s.dir, Select: []string{"plain"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if message := fileRunFailed(t, result, engine.BlockNoMatchingFile); !strings.Contains(message, "plain.xlsx") {
		t.Errorf("the pipeline with no password failed with\n  %s", message)
	}
}

// lockedShare is a share with the payroll workbook in both schemes and four
// pipelines that cannot open theirs, one for each failure of spec section
// 11, with the two that load.
func lockedShare(t *testing.T, f *testdb.Fixture) share {
	t.Helper()
	s := workbooks(t, f, map[string]string{
		"standard":            payrollPipeline(f, "standard", "payroll-2026-10-protected.xlsx", "PAYROLL_PASSWORD"),
		"agile":               payrollPipeline(f, "agile", "payroll-2026-10-protected-agile.xlsx", "PAYROLL_PASSWORD"),
		"undeclared":          payrollPipeline(f, "undeclared", "payroll-2026-10-protected-agile.xlsx", ""),
		"wrong":               payrollPipeline(f, "wrong", "payroll-2026-10-protected.xlsx", "OTHER_PASSWORD"),
		"scheme":              payrollPipeline(f, "scheme", "payroll-another-scheme.xlsx", "PAYROLL_PASSWORD"),
		"damaged":             payrollPipeline(f, "damaged", "payroll-damaged.xlsx", "PAYROLL_PASSWORD"),
		"undeclared_standard": payrollPipeline(f, "undeclared_standard", "payroll-2026-10-protected.xlsx", ""),
	})
	s.vars["PAYROLL_PASSWORD"], s.vars["OTHER_PASSWORD"] = payrollPassword, otherPassword
	for _, name := range []string{"payroll-2026-10-protected.xlsx", "payroll-2026-10-protected-agile.xlsx"} {
		s.put(t, name, string(payrollWorkbook(t, name)))
	}
	agile := payrollWorkbook(t, "payroll-2026-10-protected-agile.xlsx")
	// The version of the EncryptionInfo stream stands before its XML: 4.4
	// is the agile scheme, and 1.1 is 40-bit RC4, which scoot does not read.
	version := []byte("\x04\x00\x04\x00\x40\x00\x00\x00<?xml")
	at := bytes.Index(agile, version)
	if at < 0 {
		t.Fatal("the agile workbook's EncryptionInfo stream was not found")
	}
	other := bytes.Clone(agile)
	other[at], other[at+2] = 1, 1
	s.put(t, "payroll-another-scheme.xlsx", string(other))
	// The encrypted workbook is the file's largest stream: a byte changed
	// in it is caught by the check stored with it.
	damaged := bytes.Clone(agile)
	damaged[len(damaged)/2] ^= 0x20
	s.put(t, "payroll-damaged.xlsx", string(damaged))
	return s
}

// lockedFailures are the four failures of an encrypted workbook, by the
// pipeline of lockedShare that meets each.
var lockedFailures = map[string]string{
	"undeclared":          `the data file payroll-2026-10-protected-agile.xlsx could not be read: the workbook "payroll-2026-10-protected-agile.xlsx": the workbook is encrypted, and no password is declared for it: excel.password declares one, as {env: NAME}`,
	"undeclared_standard": `the data file payroll-2026-10-protected.xlsx could not be read: the workbook "payroll-2026-10-protected.xlsx": the workbook is encrypted, and no password is declared for it: excel.password declares one, as {env: NAME}`,
	"wrong":               `the data file payroll-2026-10-protected.xlsx could not be read: the workbook "payroll-2026-10-protected.xlsx": the workbook is encrypted, and the declared password does not open it: the value of excel.password's variable is used as it is, and a line break or a space at its end is part of it`,
	"scheme":              `the data file payroll-another-scheme.xlsx could not be read: the workbook "payroll-another-scheme.xlsx": the workbook is encrypted by a scheme scoot does not read: 40-bit RC4 encryption (EncryptionInfo version 1.1)`,
	"damaged":             `the data file payroll-damaged.xlsx could not be read: the workbook "payroll-damaged.xlsx": the encrypted workbook is damaged, in its EncryptedPackage stream: its bytes do not match the check (HMAC) stored with them`,
}

func TestEncryptedWorkbooksLoadWithTheirPasswordAndEachFailureIsSaidByARunAndByPreviewAlike(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := lockedShare(t, f)
	result, evs := s.run(t)
	ran := map[string]engine.PipelineResult{}
	for _, p := range result.Pipelines {
		ran[p.Pipeline] = p
	}

	// The two payroll workbooks load, each the expected table.
	previews := local.New(engine.Options{LookupEnv: env(s.vars)})
	for name, expected := range map[string]string{
		"standard": "payroll-2026-10-protected.expected.csv", "agile": "payroll-2026-10-protected-agile.expected.csv",
	} {
		if run := ran[name]; run.Outcome == nil || *run.Outcome != engine.OutcomeSucceeded {
			t.Fatalf("%s: %s", name, reasons(result))
		}
		of := []string{"emp_no", "name", "pay_date", "gross", "deductions", "net"}
		var target []string
		for _, row := range f.Query("SELECT emp_no, name, CONVERT(nvarchar(10), pay_date, 23), gross, deductions, net FROM " + f.Table(name) + " ORDER BY emp_no") {
			line := make([]string, len(row))
			for i, v := range row {
				line[i] = asWritten("float", v)
			}
			target = append(target, strings.Join(line, " | "))
		}
		sameLines(t, "after the run the target of "+name+" holds", target, expectedRows(t, expected, of))
		preview, err := previews.Preview(t.Context(), engine.PreviewRequest{ProjectDir: s.dir, Pipeline: name})
		if err != nil || len(preview.Problems) != 0 || len(preview.Sheets) != 1 || preview.Sheets[0].RowsRead != 5 {
			t.Errorf("the preview of %s: %v, problems %q, sheets %+v", name, err, preview.Problems, preview.Sheets)
		}
	}

	// Each of the four failures, in its own sentence, by the run and by
	// the preview in the same words.
	for name, want := range lockedFailures {
		run := ran[name]
		if run.Error == nil || run.Error.Code != engine.FailExtractFailed || !strings.HasSuffix(run.Error.Message, want) {
			t.Errorf("%s: the run: %+v\nwant it to fail with\n  %s", name, run.Error, want)
		}
		preview, err := previews.Preview(t.Context(), engine.PreviewRequest{ProjectDir: s.dir, Pipeline: name})
		if err != nil {
			t.Fatal(err)
		}
		if len(preview.Problems) != 1 || !strings.HasSuffix(preview.Problems[0], want) || run.Error == nil || !strings.Contains(run.Error.Message, preview.Problems[0]) {
			t.Errorf("%s: the preview says\n  %q\nwant\n  %s", name, preview.Problems, want)
		}
	}

	// The password is in nothing the run said or kept: its result, its
	// events, which are the lines of the JSON log, and scoot's records.
	said := map[string]string{}
	doc, _ := json.Marshal(result)
	said["the run's result"] = string(doc)
	for _, ev := range evs.list {
		line, _ := json.Marshal(ev)
		said["the events"] += string(line) + "\n"
	}
	for _, table := range f.Query("SELECT name FROM sys.tables WHERE schema_id = SCHEMA_ID(N'_scoot') ORDER BY name") {
		name := mssql.String(table[0])
		for _, row := range f.Query("SELECT (SELECT s.* FOR JSON PATH, INCLUDE_NULL_VALUES, WITHOUT_ARRAY_WRAPPER) AS r FROM _scoot." + name + " AS s") {
			said["scoot's records"] += name + " " + mssql.String(row[0]) + "\n"
		}
	}
	for where, text := range said {
		if text == "" {
			t.Errorf("%s hold nothing: nothing was looked through", where)
		}
		for _, password := range []string{payrollPassword, otherPassword} {
			if strings.Contains(text, password) {
				t.Errorf("%s hold a workbook's password", where)
			}
		}
	}
	if !strings.Contains(said["scoot's records"], "payroll-2026-10-protected-agile.xlsx") {
		t.Error("scoot's records do not name the workbook that loaded: the wrong records were looked through")
	}
}

// The password's variable is one of the project's: validate lists it with
// the others, and doctor checks that it is set.
func TestValidateListsAWorkbookPasswordsVariableAndDoctorChecksThatItIsSet(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := workbooks(t, f, map[string]string{"payroll": payrollPipeline(f, "payroll", "payroll.xlsx", "PAYROLL_PASSWORD")})
	got, err := validate(t, s.dir)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Valid || !slices.Contains(got.EnvVars, "PAYROLL_PASSWORD") {
		t.Errorf("validate: valid %t, the variables %v, problems %v", got.Valid, got.EnvVars, got.Problems)
	}
	literal := strings.Replace(payrollPipeline(f, "payroll", "payroll.xlsx", "PAYROLL_PASSWORD"), "{env: PAYROLL_PASSWORD}", payrollPassword, 1)
	refused, err := validate(t, workbooks(t, f, map[string]string{"payroll": literal}).dir)
	if err != nil {
		t.Fatal(err)
	}
	if doc, _ := json.Marshal(refused); refused.Valid || !strings.Contains(string(doc), "password: a literal password is refused; give it as {env: NAME} and set that environment variable") || strings.Contains(string(doc), payrollPassword) {
		t.Errorf("validate of a literal password: %s", doc)
	}

	vars := doctorVars(t, f)
	vars["SHARE_ROOT"] = s.root
	result, err := doctor(t, vars, engine.DoctorRequest{ProjectDir: s.dir})
	if err != nil {
		t.Fatal(err)
	}
	if c := check(t, result, engine.CheckEnvVarSet, "PAYROLL_PASSWORD"); c.OK {
		t.Errorf("env_var_set of an unset PAYROLL_PASSWORD passed: %+v", c)
	}
	vars["PAYROLL_PASSWORD"] = payrollPassword
	result, err = doctor(t, vars, engine.DoctorRequest{ProjectDir: s.dir})
	if err != nil {
		t.Fatal(err)
	}
	if c := check(t, result, engine.CheckEnvVarSet, "PAYROLL_PASSWORD"); !c.OK {
		t.Errorf("env_var_set of PAYROLL_PASSWORD: %+v", c)
	}
	if doc, _ := json.Marshal(result); strings.Contains(string(doc), payrollPassword) {
		t.Errorf("doctor's result holds the password: %s", doc)
	}
}

// A workbook whose pipeline declares no columns yet is previewed by its
// stored cells, and an encrypted one is behind its password there too.
func TestPreviewShowsTheStoredCellsOfAnEncryptedWorkbookWithItsPassword(t *testing.T) {
	t.Parallel()
	const workbook = "payroll-2026-10-protected-agile.xlsx"
	for name, c := range map[string]struct {
		block string
		vars  map[string]string
		want  string
	}{
		"with its password":      {"excel:\n  password: {env: PAYROLL_PASSWORD}\n", map[string]string{"PAYROLL_PASSWORD": payrollPassword}, ""},
		"no password declared":   {"", nil, lockedFailures["undeclared"]},
		"a password of another":  {"excel:\n  password: {env: PAYROLL_PASSWORD}\n", map[string]string{"PAYROLL_PASSWORD": otherPassword}, `the workbook is encrypted, and the declared password does not open it: the value of excel.password's variable is used as it is, and a line break or a space at its end is part of it`},
		"its variable never set": {"excel:\n  password: {env: PAYROLL_PASSWORD}\n", nil, "the environment variable PAYROLL_PASSWORD must be set and not empty"},
	} {
		t.Run(name, func(t *testing.T) {
			s := newPreviewed(t, "files: "+workbook+"\nformat: excel\n"+c.block)
			s.put(t, workbook, string(payrollWorkbook(t, workbook)))
			vars := map[string]string{"SHARE_ROOT": s.root}
			for k, v := range c.vars {
				vars[k] = v
			}
			r, err := local.New(engine.Options{LookupEnv: env(vars)}).Preview(context.Background(), engine.PreviewRequest{ProjectDir: s.dir, Pipeline: "orders", MaxRecords: 3})
			switch {
			case errorCode(err) == engine.CodeMissingEnvVar:
				if !strings.Contains(err.Error(), c.want) {
					t.Errorf("refused with %v, want %s", err, c.want)
				}
			case err != nil:
				t.Fatal(err)
			case c.want != "":
				if len(r.Problems) != 1 || !strings.HasSuffix(r.Problems[0], c.want) {
					t.Errorf("the preview says\n  %q\nwant\n  %s", r.Problems, c.want)
				}
			default:
				if !r.Undeclared || len(r.Problems) != 0 || len(r.Sheets) != 1 {
					t.Fatalf("undeclared %t, %d sheets, problems %q", r.Undeclared, len(r.Sheets), r.Problems)
				}
				sameLines(t, "the sheet's rows are", sheetRowLines(r.Sheets[0]), []string{
					"1 as_stored : A1 Payroll summary, October 2026. Confidential.",
					"3 as_stored : A3 Emp no, B3 Name, C3 Pay date, D3 Gross, E3 Deductions, F3 Net",
					"4 as_stored : A4 00417, B4 A. Trevanion, C4 46325, D4 3120.4, E4 702.18, F4 2418.22",
				})
			}
		})
	}
}
