package main_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
)

// doctorDocument reads stdout as the doctor document.
func doctorDocument(t *testing.T, r result) engine.DoctorResult {
	t.Helper()
	var doc engine.DoctorResult
	dec := json.NewDecoder(strings.NewReader(r.stdout))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&doc); err != nil {
		t.Fatalf("stdout is not the doctor document: %v\n%s", err, r.stdout)
	}
	return doc
}

// reported is the document's checks as "check subject ok|FAILED".
func reported(doc engine.DoctorResult) []string {
	var out []string
	for _, c := range doc.Checks {
		word := "ok"
		if !c.OK {
			word = "FAILED"
		}
		out = append(out, fmt.Sprintf("%s %s %s", c.Check, c.Subject, word))
	}
	return out
}

func TestImageDoctor(t *testing.T) {
	img := image(t)

	t.Run("outside a project, with no network, the container's own checks pass", func(t *testing.T) {
		t.Parallel()
		r := scoot(t, img, nil, "doctor", "--format", "json")
		if r.code != 0 || r.stderr != "" {
			t.Fatalf("exit %d, stderr %q; want exit 0 and nothing on stderr\n%s", r.code, r.stderr, r.stdout)
		}
		doc := doctorDocument(t, r)
		// The image presets SSL_CERT_FILE, so the bundle is always checked.
		want := []string{
			"engine_version engine ok",
			"extension_loads mssql ok",
			"ca_bundle /etc/ssl/certs/ca-certificates.crt ok",
			"temp_dir /tmp/scoot ok",
			"memory_limit engine ok",
		}
		if got := reported(doc); strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("checks:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		dev := 0
		for _, w := range doc.Warnings {
			if w.Code == engine.DoctorDevBuild {
				dev++
			}
		}
		if wantDev := imageVersion() == "dev"; (dev == 1) != wantDev {
			t.Errorf("%d dev_build warnings from an image of version %s", dev, imageVersion())
		}
	})

	t.Run("a healthy project exits 0 with one line per check and a closing count", func(t *testing.T) {
		t.Parallel()
		f := testdb.New(t)
		f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL)")
		dir := imageProject(t, f, map[string]string{
			"orders": "source: src\ntable: " + f.Table("src") + "\ntarget: " + f.Table("orders") + "\nstrategy: full\n",
		})

		r := scootCommand(t, img, dir, f.Env(), "doctor")
		if r.code != 0 || r.stderr != "" {
			t.Fatalf("exit %d, stderr %q; want exit 0 and nothing on stderr\n%s", r.code, r.stderr, r.stdout)
		}
		lines := strings.Split(strings.TrimSuffix(r.stdout, "\n"), "\n")
		for _, line := range lines[:len(lines)-1] {
			if !strings.HasPrefix(line, "ok ") && !strings.HasPrefix(line, "warning ") {
				t.Errorf("a line starts with neither ok nor warning: %q", line)
			}
		}
		for _, text := range []string{
			"environment_connects test:", "state_schema test:", "database_exists " + testdb.Database() + ": exists; recovery model",
			"source_connects src:", "env_var_set " + testdb.EnvMSSQLPassword + ": set",
		} {
			if !strings.Contains(r.stdout, text) {
				t.Errorf("stdout does not say %q:\n%s", text, r.stdout)
			}
		}
		if last := lines[len(lines)-1]; !strings.Contains(last, " checks, 0 failed, ") {
			t.Errorf("the closing count is %q", last)
		}
		if strings.Contains(r.stdout, f.Env()[testdb.EnvMSSQLPassword]) {
			t.Errorf("stdout holds the password's value:\n%s", r.stdout)
		}
	})

	t.Run("an unset variable exits 1 and the JSON document is complete", func(t *testing.T) {
		t.Parallel()
		f := testdb.New(t)
		f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL)")
		dir := imageProject(t, f, map[string]string{
			"orders": "source: src\ntable: " + f.Table("src") + "\ntarget: " + f.Table("orders") + "\nstrategy: full\n",
		})
		vars := f.Env()
		delete(vars, testdb.EnvMSSQLPassword)

		r := scootCommand(t, img, dir, vars, "doctor", "--format", "json")
		if r.code != 1 || r.stderr != "" {
			t.Fatalf("exit %d, stderr %q; want exit 1 and nothing on stderr\n%s", r.code, r.stderr, r.stdout)
		}
		doc := doctorDocument(t, r)
		if doc.Summary.Failed != 1 || doc.Summary.Checks != len(doc.Checks) {
			t.Errorf("summary %+v with %d checks; want the one fault as one failure:\n%s", doc.Summary, len(doc.Checks), strings.Join(reported(doc), "\n"))
		}
		for _, c := range doc.Checks {
			switch c.Check {
			case engine.CheckEnvironmentConnects, engine.CheckStateSchema, engine.CheckSourceConnects:
				t.Errorf("%s was reported with the password unset: %+v", c.Check, c)
			}
		}
	})

	t.Run("a certificate refusal fails the connection check with advice in the project file's keys", func(t *testing.T) {
		t.Parallel()
		f := testdb.New(t)
		f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL)")
		dir := imageProject(t, f, map[string]string{
			"orders": "source: src\ntable: " + f.Table("src") + "\ntarget: " + f.Table("orders") + "\nstrategy: full\n",
		}, map[string]string{
			// The test server presents SQL Server's self-signed fallback
			// certificate; this source verifies it.
			"sources/strict.yaml": strings.Replace(f.SourceFile(), "trust_server_certificate: true\n", "", 1),
		})

		r := scootCommand(t, img, dir, f.Env(), "doctor", "--format", "json")
		if r.code != 1 {
			t.Fatalf("exit %d; want 1\n%s%s", r.code, r.stdout, r.stderr)
		}
		doc := doctorDocument(t, r)
		for _, c := range doc.Checks {
			if c.Check != engine.CheckSourceConnects || c.Subject != "strict" {
				continue
			}
			// A source is connected through the Go driver: the reason is
			// Go's, and the advice names what can help this certificate.
			for _, want := range []string{"x509:", "host_name_in_certificate", "trust_server_certificate"} {
				if c.OK || !strings.Contains(c.Message, want) {
					t.Errorf("source_connects of strict = %+v; want a failure holding %q", c, want)
				}
			}
			return
		}
		t.Errorf("no source_connects check of strict:\n%s", strings.Join(reported(doc), "\n"))
	})
}
