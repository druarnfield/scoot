package project_test

// An ftp source file (file sources spec #394, sections 3 and 18; ADR 0028;
// issue #424): its keys, and what validate refuses of them.

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/project"
)

// ftpKeys is lines 1 to 5 of a source file of type ftp.
const ftpKeys = "type: ftp\nhost: ftp.example\nuser: scoot\npassword: {env: P}\nroot: /outbound\n"

func TestAnFTPSourceFile(t *testing.T) {
	const none = "it has no effect with encrypt: disable, which uses no TLS; remove one of the two"
	for name, tc := range map[string]struct {
		source string
		want   []string
	}{
		"the keys it needs": {ftpKeys, nil},
		"every key":         {ftpKeys + "port: 2121\nencrypt: explicit\nhost_name_in_certificate: files.example\ncertificate: /etc/scoot/ca.pem\ntls_min: 1.3\n", nil},
		"every key by reference": {"type: ftp\nhost: {env: H}\nport: {env: PORT}\nuser: {env: U}\npassword: {env: P}\nroot: {env: R}\nencrypt: {env: E}\n" +
			"trust_server_certificate: {env: T}\nhost_name_in_certificate: {env: N}\ncertificate: {env: C}\ntls_min: {env: M}\n", nil},
		"implicit TLS":        {ftpKeys + "encrypt: implicit\ntrust_server_certificate: true\n", nil},
		"plain FTP":           {ftpKeys + "encrypt: disable\n", nil},
		"an anonymous server": {strings.Replace(ftpKeys, "user: scoot", "user: anonymous", 1), nil},
		"a root under the login's folder": {
			strings.Replace(ftpKeys, "root: /outbound", "root: outbound", 1), nil},

		"no host":     {strings.Replace(ftpKeys, "host: ftp.example\n", "", 1), []string{`:1: missing required key "host"`}},
		"no user":     {strings.Replace(ftpKeys, "user: scoot\n", "", 1), []string{`:1: missing required key "user"`}},
		"no password": {strings.Replace(ftpKeys, "password: {env: P}\n", "", 1), []string{`:1: missing required key "password"`}},
		"no root":     {strings.Replace(ftpKeys, "root: /outbound\n", "", 1), []string{`:1: missing required key "root"`}},
		"an empty root": {
			strings.Replace(ftpKeys, "root: /outbound", `root: ""`, 1), []string{":5: root: must not be empty"}},
		"a port that is none": {ftpKeys + "port: 70000\n", []string{":6: port: 70000 is not a port"}},
		"a literal password": {
			strings.Replace(ftpKeys, "{env: P}", "hunter2hunter2", 1), []string{":4: password: a literal password is refused; give it as {env: NAME}"}},

		"a value of encrypt that is SQL Server's": {ftpKeys + "encrypt: mandatory\n", []string{`:6: encrypt: "mandatory" is not one of explicit, implicit, disable`}},
		"a version of TLS there is none of":       {ftpKeys + "tls_min: 1.4\n", []string{`:6: tls_min: "1.4" is not one of 1.0, 1.1, 1.2, 1.3`}},
		"a certificate file of another ending":    {ftpKeys + "certificate: /etc/scoot/ca.crt\n", []string{`:6: certificate: "/etc/scoot/ca.crt" must end in .pem or .der`}},
		"an empty host_name_in_certificate":       {ftpKeys + "host_name_in_certificate: \"\"\n", []string{":6: host_name_in_certificate: must not be empty"}},

		// Each certificate key needs TLS, whatever its value.
		"the certificate keys under encrypt: disable": {
			ftpKeys + "encrypt: disable\ntrust_server_certificate: false\nhost_name_in_certificate: files.example\ncertificate: /etc/scoot/ca.pem\ntls_min: 1.2\n",
			[]string{":7: trust_server_certificate: " + none, ":8: host_name_in_certificate: " + none, ":9: certificate: " + none, ":10: tls_min: " + none}},
		// And a certificate that is trusted is checked against nothing.
		"a trusted certificate and a CA file": {
			ftpKeys + "trust_server_certificate: true\ncertificate: /etc/scoot/ca.pem\n",
			[]string{":7: certificate: it has no effect with trust_server_certificate: true"}},
		"a trusted certificate and a name": {
			ftpKeys + "trust_server_certificate: true\nhost_name_in_certificate: files.example\n",
			[]string{":6: trust_server_certificate: true cannot be combined with host_name_in_certificate"}},

		// A key of another type of source, or of none.
		"a private key":      {ftpKeys + "private_key: {env: K}\n", []string{`:6: unknown key "private_key"`}},
		"server_certificate": {ftpKeys + "server_certificate: /etc/scoot/one.pem\n", []string{`:6: unknown key "server_certificate"`}},
		"active mode":        {ftpKeys + "active: true\n", []string{`:6: unknown key "active"`}},
		"a time zone":        {ftpKeys + "time_zone: Europe/London\n", []string{`:6: unknown key "time_zone"`}},
	} {
		t.Run(name, func(t *testing.T) {
			want := make([]string, len(tc.want))
			for i, w := range tc.want {
				want[i] = dropPath + w
			}
			wantProblems(t, load(t, drop(tc.source)), want...)
		})
	}
}

func TestAnFTPSourceIsResolved(t *testing.T) {
	values := map[string]string{"P": "its password", "PORT": "2121", "E": "implicit", "T": "true"}
	lookup := func(name string) (string, bool) { v, ok := values[name]; return v, ok }
	resolve := func(t *testing.T, source string) (project.ResolvedFTPSource, []string) {
		t.Helper()
		loaded := load(t, drop(source))
		wantProblems(t, loaded)
		src := loaded.Project.Source("supplier_drop")
		got, problems := src.FTP.ResolveAt(src.Path, lookup)
		var said []string
		for _, p := range problems {
			said = append(said, p.Message)
		}
		return got, said
	}
	base := project.ResolvedFTPSource{Host: "ftp.example", Port: 21, User: "scoot", Password: "its password", Root: "/outbound", Encrypt: "explicit"}
	for name, c := range map[string]struct {
		keys   string
		change func(*project.ResolvedFTPSource)
	}{
		// The port defaults by the mode, and the mode to explicit.
		"by default":                 {"", func(*project.ResolvedFTPSource) {}},
		"under implicit":             {"encrypt: implicit\n", func(r *project.ResolvedFTPSource) { r.Encrypt, r.Port = "implicit", 990 }},
		"under implicit by variable": {"encrypt: {env: E}\n", func(r *project.ResolvedFTPSource) { r.Encrypt, r.Port = "implicit", 990 }},
		"under disable":              {"encrypt: disable\n", func(r *project.ResolvedFTPSource) { r.Encrypt = "disable" }},
		"with a port":                {"encrypt: implicit\nport: {env: PORT}\n", func(r *project.ResolvedFTPSource) { r.Encrypt, r.Port = "implicit", 2121 }},
		"with the certificate keys": {"host_name_in_certificate: files.example\ncertificate: ca.pem\ntls_min: 1.3\n", func(r *project.ResolvedFTPSource) {
			r.HostNameInCertificate, r.Certificate, r.TLSMin = "files.example", "ca.pem", "1.3"
		}},
		"trusting the certificate": {"trust_server_certificate: {env: T}\n", func(r *project.ResolvedFTPSource) { r.TrustServerCertificate = true }},
	} {
		want := base
		c.change(&want)
		if got, problems := resolve(t, ftpKeys+c.keys); len(problems) != 0 || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: resolved to %+v with %v, want %+v", name, got, problems, want)
		}
	}

	// What a variable holds is judged when it is read, as what a file holds is.
	values["OFF"], values["MODE"] = "disable", "mandatory"
	for keys, want := range map[string]string{
		"encrypt: {env: MODE}\n":                                                        "encrypt: the variable MODE does not hold one of explicit, implicit, disable",
		"encrypt: {env: OFF}\ntls_min: 1.2\n":                                           "tls_min: it has no effect with encrypt: disable",
		"trust_server_certificate: {env: T}\ncertificate: ca.pem\n":                     "certificate: it has no effect with trust_server_certificate: true",
		"trust_server_certificate: {env: T}\nhost_name_in_certificate: files.example\n": "host_name_in_certificate: it has no effect with trust_server_certificate true",
	} {
		if _, problems := resolve(t, ftpKeys+keys); len(problems) != 1 || !strings.Contains(problems[0], want) {
			t.Errorf("%q gave the problems %q, want one that says %q", keys, problems, want)
		}
	}
}

func TestAnFTPSourcesPasswordIsItsOneSecret(t *testing.T) {
	loaded := load(t, drop("type: ftp\nhost: {env: H}\nport: {env: PORT}\nuser: {env: U}\npassword: {env: P}\nroot: {env: R}\nencrypt: {env: E}\n"+
		"trust_server_certificate: {env: T}\nhost_name_in_certificate: {env: N}\ncertificate: {env: C}\ntls_min: {env: M}\n"))
	wantProblems(t, loaded)
	src := loaded.Project.Source("supplier_drop")
	if got, want := src.EnvVars(), []string{"C", "E", "H", "M", "N", "P", "PORT", "R", "T", "U"}; !slices.Equal(got, want) {
		t.Errorf("EnvVars = %v, want %v", got, want)
	}
	secrets := (&project.Project{Sources: []*project.Source{src}}).SecretEnvVars()
	if !slices.Equal(secrets, []string{"P"}) {
		t.Errorf("SecretEnvVars = %v, want P alone", secrets)
	}
}

// The port has two defaults, so the schema states neither.
func TestTheSchemaOfAnFTPSourceGivesItsPortNoDefault(t *testing.T) {
	data, err := project.Schema("source")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		OneOf []struct {
			Title      string
			Properties map[string]map[string]any
		}
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	for _, one := range doc.OneOf {
		if one.Title != "An FTP file source" {
			continue
		}
		if port, stated := one.Properties["port"]["default"]; stated {
			t.Errorf("the schema gives the port of an ftp source the default %v", port)
		}
		if got := one.Properties["encrypt"]["default"]; got != "explicit" {
			t.Errorf("the schema gives encrypt the default %v, want explicit", got)
		}
		return
	}
	t.Error("the schema has no ftp source")
}

func TestAPipelineOfAnFTPSourceReadsDataFiles(t *testing.T) {
	wantProblems(t, load(t, drop(ftpKeys)))
	f := drop(ftpKeys).with(files{"pipelines/orders.yaml": "source: supplier_drop\ntable: dbo.orders\ntarget: stg.orders\nstrategy: full\n"})
	wantProblems(t, load(t, f), "pipelines/orders.yaml:2: table: an ftp source has no source objects and takes no query: give files and format")
}
