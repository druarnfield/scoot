package main_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// The image's `plan` shows an SSAS pipeline and its `run` loads the target,
// with nothing but what the image holds: the XMLA client and the table function are scoot's
// own Go, so no extension is loaded for it. The fake listens on the host's
// loopback, where the container's network is the host's.
func TestImageSSASPipeline(t *testing.T) {
	img := image(t)
	t.Parallel()
	f := testdb.New(t)
	srv := xmlatest.Start(t, xmlatest.Options{})
	fields := []xmlatest.Field{
		{Name: "Sales[Id]", Type: "xsd:long"}, {Name: "Sales[Amount]", Type: "xsd:decimal"}, {Name: "Sales[Note]", Type: "xsd:string"},
	}
	cell := func(i int, text string) string {
		name := xmlatest.ElementName(fields[i].Name)
		return "<" + name + ">" + text + "</" + name + ">"
	}
	srv.Reply("EVALUATE Sales", xmlatest.Rowset(fields, cell(0, "1")+cell(1, "12.5")+cell(2, "één"), cell(0, "2")))

	dir := imageProject(t, f, map[string]string{
		"sales": "source: cube\nlanguage: dax\nquery: EVALUATE Sales\ntarget: " + f.Table("sales") + "\nstrategy: full\n",
	}, map[string]string{
		"sources/cube.yaml": fmt.Sprintf("type: ssas\nhost: %s\nport: %d\ndatabase: Sales\nuser: %s\\%s\npassword: {env: CUBE_PASSWORD}\n",
			srv.Host(), srv.Port(), xmlatest.Domain, xmlatest.User),
	})
	vars := f.Env()
	vars["CUBE_PASSWORD"] = xmlatest.Password

	planned := scootCommand(t, img, dir, vars, "plan")
	if planned.code != 0 || planned.stderr != "" {
		t.Fatalf("plan: exit %d, stderr %q; want exit 0 and nothing on stderr\n%s", planned.code, planned.stderr, planned.stdout)
	}
	for _, text := range []string{
		"no source rows were read. A clean plan does not prove the account may read the rows.",
		"! sales", "CREATE TABLE", "+ Sales[Id]      bigint", "+ Sales[Amount]  decimal(19,4)", "+ Sales[Note]    nvarchar(4000)", "Plan: 1 would run, 0 blocked",
	} {
		if !strings.Contains(planned.stdout, text) {
			t.Errorf("plan does not say %q:\n%s", text, planned.stdout)
		}
	}
	if !mssql.Null(f.Query("SELECT OBJECT_ID(N'" + f.Table("sales") + "')")[0][0]) {
		t.Error("plan created the target")
	}

	r := scootRun(t, img, dir, vars)
	if r.code != 0 {
		t.Fatalf("run: exit %d, want 0:\n%s", r.code, r.stderr)
	}
	if strings.Contains(r.stderr, xmlatest.Password) {
		t.Errorf("the log holds the password:\n%s", r.stderr)
	}
	rows := f.Query("SELECT [Sales[Id]]], CONVERT(varchar(40), [Sales[Amount]]]) AS amount, [Sales[Note]]] FROM " + f.Table("sales") + " ORDER BY 1")
	if len(rows) != 2 || mssql.Int(rows[0][0]) != 1 || mssql.String(rows[0][1]) != "12.5000" || mssql.String(rows[0][2]) != "één" ||
		mssql.Int(rows[1][0]) != 2 || !mssql.Null(rows[1][1]) || !mssql.Null(rows[1][2]) {
		t.Errorf("rows: %v", rows)
	}
}

// The image's `doctor` checks an SSAS source, and a refused login fails it
// in the words of the SSAS spec #123, section 12.
func TestImageDoctorChecksAnSSASSource(t *testing.T) {
	img := image(t)
	t.Parallel()
	f := testdb.New(t)
	srv := xmlatest.Start(t, xmlatest.Options{})
	ok := []xmlatest.Field{{Name: "[ok]", Type: "xsd:long"}}
	name := xmlatest.ElementName(ok[0].Name)
	srv.Reply(`EVALUATE ROW("ok", 1)`, xmlatest.Rowset(ok, "<"+name+">1</"+name+">"))
	source := func(password string) string {
		return fmt.Sprintf("type: ssas\nhost: %s\nport: %d\ndatabase: Sales\nuser: %s\\%s\npassword: {env: %s}\n",
			srv.Host(), srv.Port(), xmlatest.Domain, xmlatest.User, password)
	}
	dir := imageProject(t, f, map[string]string{
		"sales": "source: cube\nlanguage: dax\nquery: EVALUATE Sales\ntarget: " + f.Table("sales") + "\nstrategy: full\n",
	}, map[string]string{
		"sources/cube.yaml":       source("CUBE_PASSWORD"),
		"sources/locked_out.yaml": source("LOCKED_OUT_PASSWORD"),
	})
	vars := f.Env()
	vars["CUBE_PASSWORD"], vars["LOCKED_OUT_PASSWORD"] = xmlatest.Password, "not-the-password"

	r := scootCommand(t, img, dir, vars, "doctor", "--format", "json")
	if r.code != 1 || r.stderr != "" {
		t.Fatalf("exit %d, stderr %q; want exit 1 and nothing on stderr\n%s", r.code, r.stderr, r.stdout)
	}
	found := map[string]engine.Check{}
	for _, c := range doctorDocument(t, r).Checks {
		if c.Check == engine.CheckSourceConnects {
			found[c.Subject] = c
		}
	}
	if c := found["cube"]; !c.OK {
		t.Errorf("source_connects of cube: %+v", c)
	}
	if c := found["locked_out"]; c.OK || !strings.Contains(c.Message, "closed the connection during login as "+xmlatest.Domain+`\`+xmlatest.User+".") {
		t.Errorf("source_connects of locked_out: %+v", c)
	}
}

// SCOOT_XMLA_TRACE=/path writes the wire to that file, with a warning at
// start; without it nothing is written. The file is on a volume of its own
// because the project is mounted read-only.
func TestImageSSASTrace(t *testing.T) {
	img := image(t)
	t.Parallel()
	f := testdb.New(t)
	srv := xmlatest.Start(t, xmlatest.Options{})
	fields := []xmlatest.Field{{Name: "Sales[Note]", Type: "xsd:string"}}
	name := xmlatest.ElementName(fields[0].Name)
	srv.Reply("EVALUATE Sales", xmlatest.Rowset(fields, "<"+name+">één</"+name+">"))
	dir := imageProject(t, f, map[string]string{
		"sales": "source: cube\nlanguage: dax\nquery: EVALUATE Sales\ntarget: " + f.Table("sales") + "\nstrategy: full\n",
	}, map[string]string{
		"sources/cube.yaml": fmt.Sprintf("type: ssas\nhost: %s\nport: %d\ndatabase: Sales\nuser: %s\\%s\npassword: {env: CUBE_PASSWORD}\n",
			srv.Host(), srv.Port(), xmlatest.Domain, xmlatest.User),
	})
	vars := f.Env()
	vars["CUBE_PASSWORD"] = xmlatest.Password
	out := t.TempDir()
	if err := os.Chmod(out, 0o777); err != nil {
		t.Fatal(err)
	}
	// The file is 0600 and owned by whoever writes it: the container runs as
	// the test's own user so the test can read it.
	volume := []string{"--volume", out + ":/trace", "--user", fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid())}

	vars["SCOOT_XMLA_TRACE"] = "/trace/wire.txt"
	cmd, _, stderr := scootContainer(t, img, dir, vars, volume, "run")
	if err := cmd.Run(); err != nil {
		t.Fatalf("run: %v:\n%s", err, stderr)
	}
	if !strings.Contains(stderr.String(), "real names and data") {
		t.Errorf("no warning that the trace holds real names and data:\n%s", stderr)
	}
	wire, err := os.ReadFile(filepath.Join(out, "wire.txt"))
	if err != nil {
		t.Fatalf("no trace file: %v", err)
	}
	for _, want := range []string{"EVALUATE Sales", "één"} {
		if !strings.Contains(string(wire), want) {
			t.Errorf("the trace lacks %q", want)
		}
	}
	if strings.Contains(string(wire), xmlatest.Password) {
		t.Error("the trace holds the password")
	}

	// Without the variable, nothing is written.
	if err := os.Remove(filepath.Join(out, "wire.txt")); err != nil {
		t.Fatal(err)
	}
	delete(vars, "SCOOT_XMLA_TRACE")
	cmd, _, stderr = scootContainer(t, img, dir, vars, volume, "run")
	if err := cmd.Run(); err != nil {
		t.Fatalf("second run: %v:\n%s", err, stderr)
	}
	if entries, _ := os.ReadDir(out); len(entries) != 0 {
		t.Errorf("files written without the variable: %v", entries)
	}
	if strings.Contains(stderr.String(), "real names and data") {
		t.Errorf("a trace warning without the variable:\n%s", stderr)
	}
}
