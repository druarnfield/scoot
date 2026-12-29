package local_test

// An ftp source, end to end (file sources spec #394, sections 3, 5, 17, 19
// and 24; ADRs 0020, 0023 and 0028; issue #424). The servers are the
// containers of compose.yaml, which have no MLSD; what needs a server that
// has it runs against one in the test's process. A test that needs a
// container skips itself without it.

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/ftpsource"
	"github.com/druarnfield/scoot/internal/ftpsource/ftptest"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// ftpDrop is a project with one ftp source, drop, and one pipeline, orders,
// that appends CSV files of it. Its fetched copies go to a directory of the
// test's own.
type ftpDrop struct {
	share
	server ftptest.Server
	spill  string
}

// The files' times are midnights, which a listing without MLSD gives alike
// however old the file is.
var (
	ftpMonday  = time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	ftpTuesday = time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
)

func newFTPDrop(t *testing.T, server ftptest.Server, root string) ftpDrop {
	t.Helper()
	f := testdb.New(t)
	r := ftpDrop{share: share{f: f, vars: f.Env()}, server: server, spill: filepath.Join(t.TempDir(), "spill")}
	r.vars["DROP_HOST"], r.vars["DROP_PORT"], r.vars["DROP_ROOT"], r.vars["DROP_PASSWORD"] = server.Host, fmt.Sprint(server.Port), root, server.Password
	r.vars["DROP_CA"], r.vars[engine.EnvTempDir] = ftptest.CA(), r.spill
	r.dir = projectOf(t, f, map[string]string{})
	keys := "encrypt: " + server.Encrypt + "\n"
	if server.Encrypt != ftpsource.Disable {
		keys += "certificate: {env: DROP_CA}\n"
	}
	r.source(t, keys)
	r.orders(t, "")
	return r
}

// source gives the source its keys beside its address and its login.
func (r ftpDrop) source(t *testing.T, keys string) {
	t.Helper()
	writeIn(t, r.dir, map[string]string{"sources/drop.yaml": "type: ftp\nhost: {env: DROP_HOST}\nport: {env: DROP_PORT}\nuser: " + ftptest.User +
		"\npassword: {env: DROP_PASSWORD}\nroot: {env: DROP_ROOT}\n" + keys})
}

// orders writes the pipeline, with keys of its own.
func (r ftpDrop) orders(t *testing.T, keys string) {
	t.Helper()
	writeIn(t, r.dir, map[string]string{"pipelines/orders.yaml": "source: drop\nfiles: in/orders-*.csv\nformat: csv\n" + keys +
		"target: " + r.f.Table("orders") + "\nstrategy: append\n" + ordersColumns})
}

// connects is doctor's check of the source, and the warnings of a settling
// time it gives.
func (r ftpDrop) connects(t *testing.T, vars map[string]string) (engine.Check, []engine.DoctorWarning) {
	t.Helper()
	result, err := doctor(t, vars, engine.DoctorRequest{ProjectDir: r.dir})
	if err != nil {
		t.Fatal(err)
	}
	return check(t, result, engine.CheckSourceConnects, "drop"), warningsOf(result, engine.DoctorSettledForWithoutMLSD)
}

// with are the project's variables with one changed.
func (r ftpDrop) with(name, value string) map[string]string {
	vars := map[string]string{}
	for k, v := range r.vars {
		vars[k] = v
	}
	vars[name] = value
	return vars
}

func (r ftpDrop) noCopies(t *testing.T, when string) {
	t.Helper()
	if left, _ := filepath.Glob(filepath.Join(r.spill, "fetched-*")); len(left) != 0 {
		t.Errorf("after %s these fetched copies are left: %v", when, left)
	}
}

func TestAPipelineRunLoadsCSVFilesFromAnFTPServer(t *testing.T) {
	t.Parallel()
	server := ftptest.Find(t, ftpsource.Explicit)
	root := ftptest.Root(t,
		ftptest.File{Name: "in/orders-1.csv", Content: []byte(mondayOrders), Modified: ftpMonday},
		ftptest.File{Name: "in/orders-2.csv", Content: []byte(tuesdayOrders), Modified: ftpTuesday},
		ftptest.File{Name: "in/returns-1.csv", Content: []byte("Order No\nA-0001\n"), Modified: ftpMonday})
	r := newFTPDrop(t, server, root)

	result, evs := r.run(t)
	if p := loaded(t, result); *p.RowsExtracted != 3 || *p.RowsInserted != 3 {
		t.Errorf("the run extracted %d rows and inserted %d, want 3 and 3", *p.RowsExtracted, *p.RowsInserted)
	}
	if got, want := r.orderNumbers(t), "A-0001 A-0002 A-0003"; got != want {
		t.Errorf("the target holds %s, want %s", got, want)
	}
	if fetched := eventsOf(evs, engine.EventFilesFetched); len(fetched) != 1 || *fetched[0].Files != 2 || *fetched[0].Bytes != int64(len(mondayOrders)+len(tuesdayOrders)) {
		t.Errorf("the fetch of the file set is %+v, want one event of 2 files", fetched)
	}
	r.noCopies(t, "the run")
	sameLines(t, "the list of loaded files is", r.list(t, result.RunID), []string{
		loadedLine("in/orders-1.csv", mondayOrders, 2, "this run"),
		loadedLine("in/orders-2.csv", tuesdayOrders, 1, "this run"),
	})
	if got, want := r.modified(t, "in/orders-1.csv"), "2026-12-14T00:00:00"; got != want {
		t.Errorf("the list holds the modified time %s, want the listing's, %s", got, want)
	}
	document := mssql.String(one(t, r.f, `SELECT document FROM _scoot.load_state WHERE project = N'`+r.f.Project+`'`))
	var held struct{ Kind, Host, Root string }
	if err := json.Unmarshal([]byte(document), &held); err != nil || held.Kind != "ftp" || held.Host != server.Address() || held.Root != root {
		t.Errorf("the load state beside the list is %s (%v)\nwant the kind ftp, the host %s and the root %s", document, err, server.Address(), root)
	}
	record := mssql.String(one(t, r.f, `SELECT CONCAT_WS(N' | ', source, source_kind, file_pattern, files_listed, files_matched, files_read) FROM _scoot.pipeline_runs WHERE run_id = N'`+result.RunID+`'`))
	if want := "drop | ftp | in/orders-*.csv | 2 | 2 | 2"; record != want {
		t.Errorf("the run record holds %s, want %s", record, want)
	}

	// The next run finds both loaded, by listings whose times are coarse, and
	// fetches the new file alone.
	ftptest.Put(t, root, ftptest.File{Name: "in/orders-3.csv", Content: []byte(ordersHeader + "A-0004,1,2.00,yes,2026-11-05,\n"), Modified: ftpTuesday})
	entry := r.ordersPlan(t)
	if entry.SourceType != "ftp" || entry.Files == nil || entry.Files.Loaded != 2 || len(entry.Files.FileSet) != 1 || entry.Files.Fetched.Files != 0 {
		t.Errorf("the plan's entry is of the source type %q with the files %s, want 2 loaded, 1 to read and none fetched", entry.SourceType, filesOf(t, entry))
	}
	result, evs = r.run(t)
	if p := loaded(t, result); *p.RowsInserted != 1 {
		t.Errorf("the second run inserted %d rows, want the new file's 1", *p.RowsInserted)
	}
	if fetched := eventsOf(evs, engine.EventFilesFetched); len(fetched) != 1 || *fetched[0].Files != 1 {
		t.Errorf("the second run's fetch is %+v, want one event of the 1 new file", fetched)
	}
}

// A connection lost under a fetch is made again, as for every remote kind.
func TestAFetchWhoseFTPConnectionIsLostIsTriedAgain(t *testing.T) {
	t.Parallel()
	cut := make(chan struct{}, 1)
	cut <- struct{}{}
	fake := &ftptest.Fake{MLSD: true, Cut: func(string) (int, string, bool) {
		select {
		case <-cut:
			return 20, "", true // and the server hangs up
		default:
			return 0, "", false
		}
	}}
	r := newFTPDrop(t, fake.Serve(t, ftptest.File{Name: "in/orders-1.csv", Content: []byte(mondayOrders), Modified: ftpMonday}), ".")
	result, evs := r.run(t)
	if p := loaded(t, result); *p.RowsInserted != 2 {
		t.Errorf("the run inserted %d rows, want 2", *p.RowsInserted)
	}
	if retried := eventsOf(evs, engine.EventAttemptRetried); len(retried) != 1 || !strings.Contains(retried[0].Message, "the connection to 127.0.0.1 was lost") {
		t.Errorf("the attempts tried again are %+v, want one whose connection was lost", retried)
	}
}

func TestDoctorSaysHowAnFTPSourceIsReachedAndWhetherItOffersMLSD(t *testing.T) {
	t.Parallel()
	const reached, noMLSD = "connected, logged in and listed the root", "; the server does not offer MLSD"
	root := ftptest.Root(t, ftptest.File{Name: "in/orders-1.csv", Content: []byte(mondayOrders), Modified: ftpMonday})
	r := newFTPDrop(t, ftptest.Find(t, ftpsource.Explicit), root)
	implicit, plain := ftptest.Find(t, ftpsource.Implicit), ftptest.Find(t, ftpsource.Disable)
	other := &ftptest.Fake{MLSD: true}
	withMLSD := other.Serve(t)

	for _, c := range []struct {
		name, keys string
		vars       map[string]string
		want       string
	}{
		{"explicit TLS", "certificate: {env: DROP_CA}\n", r.vars, reached + noMLSD},
		{"implicit TLS", "encrypt: implicit\ncertificate: {env: DROP_CA}\n", r.with("DROP_PORT", fmt.Sprint(implicit.Port)), reached + noMLSD},
		{"a certificate that is not checked", "trust_server_certificate: true\n", r.vars,
			reached + "; trust_server_certificate: true is in force, so the server's certificate was not checked" + noMLSD},
		{"plain FTP", "encrypt: disable\n", r.with("DROP_PORT", fmt.Sprint(plain.Port)),
			reached + "; encrypt: disable is in force, so the password and the data files are sent unencrypted" + noMLSD},
	} {
		r.source(t, c.keys)
		if got, warned := r.connects(t, c.vars); !got.OK || got.Message != c.want || len(warned) != 0 {
			t.Errorf("%s: source_connects is %+v with the warnings %v, want\n  %s", c.name, got, warned, c.want)
		}
	}
	vars := r.with("DROP_PORT", fmt.Sprint(withMLSD.Port))
	vars["DROP_ROOT"], vars["DROP_PASSWORD"] = ".", withMLSD.Password
	r.source(t, "encrypt: disable\n")
	if got, _ := r.connects(t, vars); !got.OK || !strings.HasSuffix(got.Message, "; the server offers MLSD") {
		t.Errorf("a server with MLSD: source_connects is %+v", got)
	}
	r.noCopies(t, "doctor")

	// A failure says which step failed, and says nothing of the password.
	const password = "Not-the-password-0f-drop"
	for _, c := range []struct {
		name, keys string
		vars       map[string]string
		want       string
	}{
		{"a port nothing listens on", "certificate: {env: DROP_CA}\n", r.with("DROP_PORT", "1"), "could not reach the host: could not reach 127.0.0.1:1"},
		{"a server that has no TLS", "certificate: {env: DROP_CA}\n", r.with("DROP_PORT", fmt.Sprint(plain.Port)), "could not encrypt the connection: " + plain.Address() + " refused AUTH TLS"},
		{"a certificate of an unknown CA", "", r.vars, "could not check the certificate: the certificate of " + r.server.Address() + " was refused"},
		{"a password the server refuses", "certificate: {env: DROP_CA}\n", r.with("DROP_PASSWORD", password), "could not log in: " + r.server.Address() + " refused the login of drop with its password"},
		{"a root that is not there", "certificate: {env: DROP_CA}\n", r.with("DROP_ROOT", root+"/gone"), "could not list the root: the root " + root + "/gone cannot be listed"},
	} {
		r.source(t, c.keys)
		if got, _ := r.connects(t, c.vars); got.OK || !strings.Contains(got.Message, c.want) || strings.Contains(got.Message, password) {
			t.Errorf("%s: source_connects is %+v, want a failure that says\n  %s", c.name, got, c.want)
		}
	}
}

// The password is kept out of what scoot prints and records, where the
// server says it back too.
func TestAnFTPSourcesPasswordIsRedacted(t *testing.T) {
	t.Parallel()
	const password = "Not-the-password-0f-drop"
	fake := &ftptest.Fake{Answer: func(command, argument string) (string, bool) {
		return "530 The password " + argument + " is wrong.", command == "PASS"
	}}
	server := fake.Serve(t)
	server.Password = password
	r := newFTPDrop(t, server, ".")
	clean := func(what string, holds any) {
		t.Helper()
		doc, err := json.Marshal(holds)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(doc), password) {
			t.Errorf("%s holds the password:\n  %s", what, doc)
		}
		if !strings.Contains(string(doc), "The password *** is wrong.") {
			t.Errorf("%s lacks what the server said, with the password replaced:\n  %s", what, doc)
		}
	}
	checked, err := doctor(t, r.vars, engine.DoctorRequest{ProjectDir: r.dir})
	if err != nil {
		t.Fatal(err)
	}
	clean("doctor's result", checked)
	result, evs := r.run(t)
	fileRunFailed(t, result, engine.BlockSourceUnreachable)
	clean("the run's result", result)
	clean("the run's log", evs.list)
	clean("the run record", mssql.String(one(t, r.f, `SELECT ISNULL(error_message, N'') FROM _scoot.pipeline_runs WHERE run_id = N'`+result.RunID+`'`)))
	// A login the source refuses is tried once in a run.
	logins := 0
	for _, command := range fake.Commands() {
		if command == "PASS" {
			logins++
		}
	}
	if logins != 2 {
		t.Errorf("doctor and a run logged in %d times, want once each", logins)
	}
}

// Without MLSD no time of a listing says how old a file is, so a pipeline
// with a settling time is never run on one.
func TestASettlingTimeIsRefusedOnAnFTPServerWithoutMLSD(t *testing.T) {
	t.Parallel()
	server := ftptest.Find(t, ftpsource.Explicit)
	root := ftptest.Root(t, ftptest.File{Name: "in/orders-1.csv", Content: []byte(mondayOrders), Modified: ftpMonday})
	r := newFTPDrop(t, server, root)
	r.orders(t, "settled_for: 15m\n")
	const why = "the age of a data file on the source drop cannot be told: the server does not offer MLSD"
	if entry := r.blocked(t, engine.BlockSettlingTimeUnknown); !strings.Contains(entry.Block.Message, why) {
		t.Errorf("the plan's block says\n  %s\nwant it to say\n  %s", entry.Block.Message, why)
	}
	result, evs := r.run(t)
	if message := fileRunFailed(t, result, engine.BlockSettlingTimeUnknown); !strings.Contains(message, why) {
		t.Errorf("the run fails with\n  %s\nwant it to say\n  %s", message, why)
	}
	if fetched := eventsOf(evs, engine.EventFilesFetched); len(fetched) != 0 {
		t.Errorf("the run fetched: %+v", fetched)
	}
	if exists(t, r.f, "orders") {
		t.Error("the run made the target")
	}

	// Doctor names every pipeline that declares one there, and no other.
	content := func(target, keys string) string {
		return "source: drop\nfiles: in/orders-*.csv\nformat: csv\n" + keys + "target: " + r.f.Table(target) + "\nstrategy: append\n" + ordersColumns
	}
	writeIn(t, r.dir, map[string]string{"pipelines/sales/late_orders.yaml": content("late_orders", "settled_for: 1h\n"), "pipelines/sales/all_orders.yaml": content("all_orders", "")})
	got, warned := r.connects(t, r.vars)
	if !got.OK {
		t.Errorf("source_connects fails for the settling time: %+v", got)
	}
	if len(warned) != 1 || warned[0].Subject != "drop" || warned[0].Statement != nil ||
		!strings.HasPrefix(warned[0].Message, "the pipelines late_orders, orders declare settled_for on this source and cannot run: the server does not offer MLSD") {
		t.Errorf("the warnings of settled_for_without_mlsd are %+v, want one of drop that names late_orders and orders alone", warned)
	}

	// Without the key the same pipeline runs.
	r.orders(t, "")
	result, _, err := runWith(t, env(r.vars), engine.RunRequest{ProjectDir: r.dir, Select: []string{"orders"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	loaded(t, result)
}

// With MLSD the times are to the second and in UTC, and a settling time is
// decided from them.
func TestASettlingTimeIsDecidedFromTheTimesAnFTPServerWithMLSDLists(t *testing.T) {
	t.Parallel()
	fake := &ftptest.Fake{MLSD: true}
	r := newFTPDrop(t, fake.Serve(t,
		ftptest.File{Name: "in/orders-1.csv", Content: []byte(mondayOrders), Modified: ftpMonday},
		ftptest.File{Name: "in/orders-2.csv", Content: []byte(tuesdayOrders), Modified: ftpTuesday}), ".")
	r.orders(t, "settled_for: 1h\n")
	if _, warned := r.connects(t, r.vars); len(warned) != 0 {
		t.Errorf("doctor warns of a settling time on a server with MLSD: %+v", warned)
	}
	result, _ := r.runAt(t, ftpTuesday.Add(time.Hour-time.Second), nil)
	if p := loaded(t, result); *p.RowsInserted != 2 {
		t.Errorf("a second before the hour is up the run inserted %d rows, want the 2 of the first file", *p.RowsInserted)
	}
	result, _ = r.runAt(t, ftpTuesday.Add(time.Hour), nil)
	if p := loaded(t, result); *p.RowsInserted != 1 {
		t.Errorf("once the hour is up the run inserted %d rows, want the 1 of the second file", *p.RowsInserted)
	}
}

// Preview fetches the one file it shows, and deletes its copy.
func TestPreviewFetchesTheFileItShowsFromAnFTPServer(t *testing.T) {
	t.Parallel()
	server := ftptest.Find(t, ftpsource.Implicit)
	r := newFTPDrop(t, server, ftptest.Root(t,
		ftptest.File{Name: "in/orders-1.csv", Content: []byte(mondayOrders), Modified: ftpMonday},
		ftptest.File{Name: "in/orders-2.csv", Content: []byte(tuesdayOrders), Modified: ftpTuesday}))
	shown, err := local.New(engine.Options{LookupEnv: env(r.vars)}).Preview(context.Background(), engine.PreviewRequest{ProjectDir: r.dir, Pipeline: "orders"})
	if err != nil {
		t.Fatal(err)
	}
	if shown.Source != "drop" || shown.Matched != 2 || shown.File != "in/orders-2.csv" || shown.Records == nil || len(shown.Problems) != 0 {
		doc, _ := json.Marshal(shown)
		t.Errorf("the preview is %s\nwant the newest of the 2 matching files of drop, in/orders-2.csv, with its records and no problem", doc)
	}
	r.noCopies(t, "the preview")
}
