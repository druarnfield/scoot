package project_test

// An s3 source file (file sources spec #394, sections 3 and 18; ADR 0028 as
// amended; issue #423): its keys, and what validate refuses of them. Every
// name here is made up: no bucket, store or key of the sort exists.

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/project"
)

const archivePath = "sources/archive.yaml"

// The spec's example.
const archiveSource = `type: s3
bucket: example-archive
root: exports/daily
region: eu-west-2
access_key_id: {env: ARCHIVE_KEY_ID}
secret_access_key: {env: ARCHIVE_SECRET}
`

const archiveOrders = `source: archive
files: 2026/orders.csv
format: csv
columns:
  order_no: nvarchar(20)
target: stg.orders
strategy: full
`

func archive(source string) files {
	return validProject().with(files{archivePath: source, "pipelines/orders.yaml": archiveOrders})
}

func TestAnS3SourceFile(t *testing.T) {
	// Lines 1 to 5.
	const keys = "type: s3\nbucket: example-archive\nregion: eu-west-2\naccess_key_id: EXAMPLEKEYID\nsecret_access_key: {env: S}\n"
	const store = keys + "endpoint: https://store.example:7070\n" // line 6
	const plain = keys + "endpoint: http://store.example:7070\n"  // line 6
	for name, tc := range map[string]struct {
		source string
		want   []string
	}{
		"the spec's example":          {archiveSource, nil},
		"the bucket alone":            {keys, nil},
		"a session token":             {keys + "session_token: {env: T}\n", nil},
		"a store, by its path":        {store + "path_style: true\n", nil},
		"a store over HTTP":           {plain + "path_style: true\n", nil},
		"path_style: false":           {store + "path_style: false\n", nil},
		"every address by reference":  {"type: s3\nbucket: {env: B}\nroot: {env: R}\nregion: {env: G}\nendpoint: {env: E}\naccess_key_id: {env: K}\nsecret_access_key: {env: S}\n", nil},
		"a root that ends in a slash": {keys + "root: exports/daily/\n", nil},
		"the certificate keys over HTTPS": {
			store + "host_name_in_certificate: gateway.example\ncertificate: /etc/scoot/store-ca.pem\ntls_min: 1.3\n", nil},
		"a certificate that is not checked": {store + "trust_server_certificate: true\n", nil},
		"the certificate keys with no endpoint, which is HTTPS": {
			keys + "certificate: /etc/scoot/proxy-ca.pem\n", nil},

		// The region is never guessed, and nor is anything else.
		"no region": {
			"type: s3\nbucket: example-archive\naccess_key_id: EXAMPLEKEYID\nsecret_access_key: {env: S}\nendpoint: https://store.example\n",
			[]string{`:1: missing required key "region"`}},
		"no bucket": {
			"type: s3\nregion: eu-west-2\naccess_key_id: EXAMPLEKEYID\nsecret_access_key: {env: S}\n",
			[]string{`:1: missing required key "bucket"`}},
		"no keys": {
			"type: s3\nbucket: example-archive\nregion: eu-west-2\n",
			[]string{`:1: missing required key "access_key_id"`, `:1: missing required key "secret_access_key"`}},
		"an empty region": {strings.Replace(keys, "eu-west-2", `""`, 1), []string{":3: region: must not be empty"}},
		"an empty bucket": {strings.Replace(keys, "example-archive", `""`, 1), []string{":2: bucket: must not be empty"}},
		"a folder in the bucket's name": {
			strings.Replace(keys, "example-archive", "example-archive/exports", 1),
			[]string{`:2: bucket: "example-archive/exports" is not a bucket's name: give the bucket alone, and a folder in it as root`}},
		"a root from the top": {keys + "root: /exports/daily\n", []string{`:6: root: "/exports/daily" starts with a slash: a folder in a bucket is written from the bucket, as exports/daily`}},
		"an empty root":       {keys + "root: \"\"\n", []string{":6: root: must not be empty; leave the key out for the whole bucket"}},
		"path_style that is no boolean": {
			store + "path_style: auto\n", []string{":7: path_style: expected true or false"}},

		// A secret is only ever a reference; the key's id is not one.
		"a literal secret": {
			strings.Replace(keys, "{env: S}", "wJalrMadeUpForTheTestsOfScoot", 1),
			[]string{":5: secret_access_key: a literal secret access key is refused; give it as {env: NAME} and set that environment variable"}},
		"a literal session token": {
			keys + "session_token: MadeUpForTheTestsOfScoot\n",
			[]string{":6: session_token: a literal session token is refused; give it as {env: NAME} and set that environment variable"}},

		// The endpoint's scheme says whether the connection is encrypted.
		"an endpoint with no scheme": {
			keys + "endpoint: store.example:7070\n",
			[]string{`:6: endpoint: "store.example:7070" is not the URL of a store: it starts with https:// or http://, which says whether the connection is encrypted, and then names the host`}},
		"an endpoint of another scheme": {
			keys + "endpoint: s3://example-archive\n", []string{`:6: endpoint: "s3://example-archive" is not the URL of a store`}},
		"an endpoint with a path": {
			keys + "endpoint: https://store.example/example-archive\n",
			[]string{`:6: endpoint: "https://store.example/example-archive" holds more than the store's host and port: the bucket is the key bucket, and path_style says how it is asked for`}},
		"an empty endpoint": {keys + "endpoint: \"\"\n", []string{":6: endpoint: must not be empty"}},

		// A key about the certificate has no effect where there is none.
		"a certificate that is not checked, over HTTP": {
			plain + "trust_server_certificate: true\n",
			[]string{":7: trust_server_certificate: it has no effect with an http:// endpoint, which uses no TLS; remove it, or give the endpoint as https://"}},
		"every certificate key over HTTP": {
			plain + "host_name_in_certificate: gateway.example\ncertificate: /etc/scoot/store-ca.pem\ntls_min: 1.2\ntrust_server_certificate: false\n",
			[]string{":7: host_name_in_certificate: it has no effect with an http:// endpoint", ":8: certificate: it has no effect with an http:// endpoint",
				":9: tls_min: it has no effect with an http:// endpoint", ":10: trust_server_certificate: it has no effect with an http:// endpoint"}},
		"a certificate that is not checked, and a name for it": {
			store + "trust_server_certificate: true\nhost_name_in_certificate: gateway.example\n",
			[]string{":7: trust_server_certificate: true cannot be combined with host_name_in_certificate"}},
		"a certificate that is not checked, and a CA": {
			store + "trust_server_certificate: true\ncertificate: /etc/scoot/store-ca.pem\n",
			[]string{":8: certificate: it has no effect with trust_server_certificate: true, which checks no certificate"}},
		"a CA file of another ending": {store + "certificate: /etc/scoot/store-ca.crt\n", []string{`:7: certificate: "/etc/scoot/store-ca.crt" must end in .pem or .der`}},
		"a TLS version that is none":  {store + "tls_min: 1.4\n", []string{`:7: tls_min: "1.4" is not one of 1.0, 1.1, 1.2, 1.3`}},

		// A key of another type of source, and one the SDK would have read.
		"a host":               {archiveSource + "host: store.example\n", []string{`:7: unknown key "host"`}},
		"a password":           {archiveSource + "password: {env: P}\n", []string{`:7: unknown key "password"`}},
		"a profile":            {archiveSource + "profile: production\n", []string{`:7: unknown key "profile"`}},
		"a pinned certificate": {archiveSource + "server_certificate: /etc/scoot/store.pem\n", []string{`:7: unknown key "server_certificate"`}},
	} {
		t.Run(name, func(t *testing.T) {
			want := make([]string, len(tc.want))
			for i, w := range tc.want {
				want[i] = archivePath + w
			}
			wantProblems(t, load(t, archive(tc.source)), want...)
		})
	}
}

func TestAnS3SourcesVariablesAndSecrets(t *testing.T) {
	loaded := load(t, archive("type: s3\nbucket: {env: B}\nroot: {env: R}\nregion: {env: G}\nendpoint: {env: E}\n"+
		"access_key_id: {env: K}\nsecret_access_key: {env: S}\nsession_token: {env: T}\n"+
		"trust_server_certificate: {env: TRUST}\ntls_min: {env: TLS}\n"))
	wantProblems(t, loaded)
	src := loaded.Project.Source("archive")
	if got, want := src.EnvVars(), []string{"B", "E", "G", "K", "R", "S", "T", "TLS", "TRUST"}; !slices.Equal(got, want) {
		t.Errorf("EnvVars = %v, want %v", got, want)
	}
	// The secret key and the token are redacted; the key's id is treated as
	// a user is, and may be printed.
	secrets := loaded.Project.SecretEnvVars()
	for _, name := range []string{"S", "T"} {
		if !slices.Contains(secrets, name) {
			t.Errorf("SecretEnvVars = %v, want %s among them", secrets, name)
		}
	}
	for _, name := range []string{"B", "R", "G", "E", "K"} {
		if slices.Contains(secrets, name) {
			t.Errorf("%s is redacted as a secret is, and it is an address or the key's id", name)
		}
	}
}

func TestAnS3SourceIsResolved(t *testing.T) {
	loaded := load(t, archive("type: s3\nbucket: {env: B}\nroot: exports/daily/\nregion: {env: G}\nendpoint: {env: E}\npath_style: true\n"+
		"access_key_id: {env: K}\nsecret_access_key: {env: S}\nsession_token: {env: T}\n"+
		"host_name_in_certificate: gateway.example\ncertificate: /etc/scoot/store-ca.pem\ntls_min: 1.3\n"))
	wantProblems(t, loaded)
	src := loaded.Project.Source("archive")
	values := map[string]string{"B": "example-archive", "G": "eu-west-2", "E": "https://store.example:7070",
		"K": "EXAMPLEKEYID", "S": "the secret", "T": "the token"}
	lookup := func(name string) (string, bool) { v, ok := values[name]; return v, ok }
	got, problems := src.S3.ResolveAt(src.Path, lookup)
	want := project.ResolvedS3Source{
		// The slash a root ends in says nothing.
		Bucket: "example-archive", Root: "exports/daily", Region: "eu-west-2",
		Endpoint: "https://store.example:7070", PathStyle: true,
		AccessKeyID: "EXAMPLEKEYID", SecretAccessKey: "the secret", SessionToken: "the token",
		HostNameInCertificate: "gateway.example", Certificate: "/etc/scoot/store-ca.pem", TLSMin: "1.3",
	}
	if len(problems) != 0 || !reflect.DeepEqual(got, want) {
		t.Errorf("resolved to %+v with %+v, want %+v", got, problems, want)
	}

	// What a variable holds is judged when it is read, as a literal is by
	// validate.
	for name, tc := range map[string]struct {
		holds map[string]string
		want  string
	}{
		"an endpoint that is no URL":         {map[string]string{"E": "store.example"}, "endpoint: the variable E does not hold the URL of a store"},
		"a certificate key over HTTP":        {map[string]string{"E": "http://store.example"}, "host_name_in_certificate: it has no effect with an http:// endpoint"},
		"a root from the top, in a variable": {map[string]string{"R": "/exports"}, "root: the variable R holds a folder that starts with a slash"},
	} {
		t.Run(name, func(t *testing.T) {
			source := "type: s3\nbucket: example-archive\nroot: {env: R}\nregion: eu-west-2\nendpoint: {env: E}\n" +
				"access_key_id: EXAMPLEKEYID\nsecret_access_key: {env: S}\nhost_name_in_certificate: gateway.example\n"
			loaded := load(t, archive(source))
			wantProblems(t, loaded)
			holds := map[string]string{"E": "https://store.example", "R": "exports", "S": "the secret"}
			for k, v := range tc.holds {
				holds[k] = v
			}
			problems := loaded.Project.Source("archive").ResolveProblems(func(name string) (string, bool) { v, ok := holds[name]; return v, ok })
			if len(problems) == 0 || !strings.Contains(problems[0].Message, tc.want) {
				t.Errorf("the problems are %+v, want one that says %q", problems, tc.want)
			}
		})
	}
}

// A pipeline of an s3 source is a file pipeline, by the rules of one.
func TestAPipelineOfAnS3SourceReadsDataFiles(t *testing.T) {
	wantProblems(t, load(t, archive(archiveSource)))
	f := archive(archiveSource).with(files{"pipelines/orders.yaml": "source: archive\ntable: dbo.orders\ntarget: stg.orders\nstrategy: full\n"})
	wantProblems(t, load(t, f), "pipelines/orders.yaml:2: table: an s3 source has no source objects and takes no query: give files and format")
}
