package project_test

// An sftp source file (file sources spec #394, sections 3 and 18; ADR 0028;
// issue #421): its keys, and what validate refuses of them.

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/project"
)

const dropPath = "sources/supplier_drop.yaml"

// A host key as ssh-keyscan prints it. It is made up: no server has it.
const (
	dropHostKey  = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIMadeUpForTheTestsOfScootAndOfNoServer0000"
	otherHostKey = "ssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAABAQMadeUpForTheTestsOfScootAndOfNoServer"
)

const dropSource = `type: sftp
host: {env: DROP_HOST}
user: scoot
private_key: {env: DROP_PRIVATE_KEY}
host_key: ` + dropHostKey + `
root: /outbound
`

const dropOrders = `source: supplier_drop
files: 2026/orders.csv
format: csv
columns:
  order_no: nvarchar(20)
target: stg.orders
strategy: full
`

func drop(source string) files {
	return validProject().with(files{dropPath: source, "pipelines/orders.yaml": dropOrders})
}

func TestAnSFTPSourceFile(t *testing.T) {
	const address = "type: sftp\nhost: drop.example\nuser: scoot\nroot: /outbound\n" // lines 1 to 4
	const keyed = address + "private_key: {env: K}\n"                                // line 5
	const pinned = "host_key: " + dropHostKey + "\n"
	for name, tc := range map[string]struct {
		source string
		want   []string
	}{
		"the spec's example":             {dropSource, nil},
		"a password and a port":          {address + "port: 2222\npassword: {env: P}\n" + pinned, nil},
		"a key with its passphrase":      {keyed + "private_key_passphrase: {env: PP}\n" + pinned, nil},
		"every address by reference":     {"type: sftp\nhost: {env: H}\nport: {env: PORT}\nuser: {env: U}\nroot: {env: R}\npassword: {env: P}\nknown_hosts: {env: KH}\n", nil},
		"a list of host keys":            {keyed + "host_key:\n  - " + dropHostKey + "\n  - " + otherHostKey + "\n", nil},
		"a host key with its host":       {keyed + "host_key: \"[drop.example]:2222 " + dropHostKey + "\"\n", nil},
		"a known_hosts file":             {keyed + "known_hosts: /etc/scoot/known_hosts\n", nil},
		"a host key that is not checked": {keyed + "trust_host_key: true\n", nil},
		"a root under the login's folder": {
			strings.Replace(keyed, "root: /outbound", "root: outbound", 1) + pinned, nil},

		"no root": {"type: sftp\nhost: drop.example\nuser: scoot\nprivate_key: {env: K}\n" + pinned, []string{`:1: missing required key "root"`}},
		"no host": {"type: sftp\nuser: scoot\nroot: /outbound\nprivate_key: {env: K}\n" + pinned, []string{`:1: missing required key "host"`}},
		"no user": {"type: sftp\nhost: drop.example\nroot: /outbound\nprivate_key: {env: K}\n" + pinned, []string{`:1: missing required key "user"`}},
		"an empty root": {
			strings.Replace(keyed, "root: /outbound", `root: ""`, 1) + pinned, []string{":4: root: must not be empty"}},
		"a port that is none": {keyed + "port: 70000\n" + pinned, []string{":6: port: 70000 is not a port"}},

		// A secret is only ever a reference.
		"a literal password": {address + "password: hunter2hunter2\n" + pinned, []string{":5: password: a literal password is refused; give it as {env: NAME}"}},
		"a literal private key": {
			address + "private_key: |\n  -----BEGIN OPENSSH PRIVATE KEY-----\n  b3BlbnNzaC1rZXktdjEAAAAA\n  -----END OPENSSH PRIVATE KEY-----\n" + pinned,
			[]string{":5: private_key: a literal private key is refused; give it as {env: NAME} and set that environment variable to the key's text"}},
		"a literal passphrase": {
			keyed + "private_key_passphrase: correct-horse\n" + pinned,
			[]string{":6: private_key_passphrase: a literal passphrase is refused; give it as {env: NAME}"}},

		// Exactly one login.
		"a password and a private key": {
			keyed + "password: {env: P}\n" + pinned,
			[]string{":6: password: it cannot be combined with private_key: an sftp source logs in one way; remove one of the two"}},
		"no login": {address + pinned, []string{":1: an sftp source needs a login: password, or private_key…{env: NAME}"}},
		"a passphrase with a password": {
			address + "password: {env: P}\nprivate_key_passphrase: {env: PP}\n" + pinned,
			[]string{":6: private_key_passphrase: it has no effect without private_key"}},

		// Exactly one way to check the host key.
		"no way to check the host key": {
			keyed, []string{":1: an sftp source needs exactly one of host_key, known_hosts and trust_host_key: true…nothing to check the server's host key against"}},
		"trust_host_key: false and no other": {
			keyed + "trust_host_key: false\n", []string{":6: trust_host_key: false leaves nothing to check the server's host key against: give host_key or known_hosts"}},
		"a host key and a known_hosts file": {
			keyed + pinned + "known_hosts: /etc/scoot/known_hosts\n",
			[]string{":7: known_hosts: it cannot be combined with host_key: exactly one of host_key, known_hosts and trust_host_key: true is needed"}},
		"a host key that is not checked, and a host key": {
			keyed + pinned + "trust_host_key: true\n",
			[]string{":7: trust_host_key: it cannot be combined with host_key: exactly one of"}},
		"all three": {
			keyed + pinned + "known_hosts: /etc/scoot/known_hosts\ntrust_host_key: true\n",
			[]string{":7: known_hosts: it cannot be combined with host_key", ":8: trust_host_key: it cannot be combined with host_key"}},
		"a host key by reference": {
			keyed + "host_key: {env: HK}\n", []string{":6: host_key: expected a string or a list of them"}},
		"a host key that is no key": {
			keyed + "host_key: drop.example\n", []string{`:6: host_key: "drop.example" is not a public key as ssh-keyscan prints one`}},
		"a fingerprint for a host key": {
			keyed + "host_key: SHA256:nThbg6kXUpJWGl7E1IGOCspRomTxdCARLviKw6E5SY8\n", []string{`:6: host_key: "SHA256:nThbg6kXUpJWGl7E1IGOCspRomTxdCARLviKw6E5SY8" is not a public key`}},
		"an empty list of host keys": {keyed + "host_key: []\n", []string{":6: host_key: at least one key is needed"}},
		"an empty known_hosts":       {keyed + "known_hosts: \"\"\n", []string{":6: known_hosts: must not be empty"}},

		// A key of another type of source.
		"a database": {dropSource + "database: sales\n", []string{`:7: unknown key "database"`}},
		"encrypt":    {dropSource + "encrypt: disable\n", []string{`:7: unknown key "encrypt"`}},
		"a bucket":   {dropSource + "bucket: example-archive\n", []string{`:7: unknown key "bucket"`}},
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

func TestAnSFTPSourcesVariablesAndSecrets(t *testing.T) {
	loaded := load(t, drop("type: sftp\nhost: {env: H}\nport: {env: PORT}\nuser: {env: U}\nroot: {env: R}\n"+
		"private_key: {env: K}\nprivate_key_passphrase: {env: PP}\nknown_hosts: {env: KH}\n"))
	wantProblems(t, loaded)
	src := loaded.Project.Source("supplier_drop")
	if got, want := src.EnvVars(), []string{"H", "K", "KH", "PORT", "PP", "R", "U"}; !slices.Equal(got, want) {
		t.Errorf("EnvVars = %v, want %v", got, want)
	}
	// The key and its passphrase are redacted; an address is not.
	secrets := loaded.Project.SecretEnvVars()
	for _, name := range []string{"K", "PP"} {
		if !slices.Contains(secrets, name) {
			t.Errorf("SecretEnvVars = %v, want %s among them", secrets, name)
		}
	}
	for _, name := range []string{"H", "PORT", "U", "R", "KH"} {
		if slices.Contains(secrets, name) {
			t.Errorf("%s is redacted as a secret is, and it is an address", name)
		}
	}
	withPassword := load(t, drop(strings.Replace(dropSource, "private_key: {env: DROP_PRIVATE_KEY}", "password: {env: DROP_PASSWORD}", 1)))
	wantProblems(t, withPassword)
	if got := withPassword.Project.SecretEnvVars(); !slices.Contains(got, "DROP_PASSWORD") {
		t.Errorf("SecretEnvVars = %v, want DROP_PASSWORD among them", got)
	}
}

func TestAnSFTPSourceIsResolved(t *testing.T) {
	loaded := load(t, drop("type: sftp\nhost: {env: H}\nport: {env: PORT}\nuser: scoot\nroot: /outbound\n"+
		"private_key: {env: K}\nprivate_key_passphrase: {env: PP}\nhost_key:\n  - "+dropHostKey+"\n  - "+otherHostKey+"\n"))
	wantProblems(t, loaded)
	src := loaded.Project.Source("supplier_drop")
	values := map[string]string{"H": "drop.example", "PORT": "2222", "K": "the key's text", "PP": "its passphrase"}
	lookup := func(name string) (string, bool) { v, ok := values[name]; return v, ok }
	got, problems := src.SFTP.ResolveAt(src.Path, lookup)
	want := project.ResolvedSFTPSource{
		Host: "drop.example", Port: 2222, User: "scoot", Root: "/outbound",
		PrivateKey: "the key's text", PrivateKeyPassphrase: "its passphrase", HostKeys: []string{dropHostKey, otherHostKey},
	}
	if len(problems) != 0 || !reflect.DeepEqual(got, want) {
		t.Errorf("resolved to %+v with %+v, want %+v", got, problems, want)
	}
	// The port defaults to 22, and one a variable holds must be a number.
	loaded = load(t, drop(dropSource))
	if got, _ := loaded.Project.Source("supplier_drop").SFTP.ResolveAt(dropPath, lookup); got.Port != 22 {
		t.Errorf("the port defaults to %d, want 22", got.Port)
	}
	values["PORT"] = "ssh"
	if problems := src.ResolveProblems(lookup); len(problems) != 1 || !strings.Contains(problems[0].Message, "PORT") {
		t.Errorf("a port that is no number has the problems %+v", problems)
	}
}

// A pipeline of an sftp source is a file pipeline, by the rules of one.
func TestAPipelineOfAnSFTPSourceReadsDataFiles(t *testing.T) {
	wantProblems(t, load(t, drop(dropSource)))
	f := drop(dropSource).with(files{"pipelines/orders.yaml": "source: supplier_drop\ntable: dbo.orders\ntarget: stg.orders\nstrategy: full\n"})
	wantProblems(t, load(t, f), "pipelines/orders.yaml:2: table: an sftp source has no source objects and takes no query: give files and format")
}
