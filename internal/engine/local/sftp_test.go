package local_test

// An sftp source, end to end (file sources spec #394, sections 3, 13, 17, 19
// and 20; ADRs 0020 and 0028; issue #421): scoot connects, lists, fetches
// each data file whole to a fetched copy, and the format reader reads the
// copy. The server is the container of compose.yaml; each test skips itself
// without it.

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	p "github.com/druarnfield/scoot/internal/fileread/parquettest"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/sftpsource/sftptest"
	"github.com/druarnfield/scoot/internal/testdb"
)

// remote is a project with one sftp source, drop, whose root is a folder of
// the test's own on the server, and one pipeline, orders, that reads CSV
// files of it. Its fetched copies go to a directory of the test's own.
type remote struct {
	share
	server sftptest.Server
	// at is the root on the server, and spill the directory DuckDB spills
	// to, where the fetched copies go.
	at, spill string
}

// dropSource is the source file: a private key, and the server's ed25519
// host key pinned.
func dropSource(t *testing.T, keys string) string {
	return "type: sftp\nhost: {env: DROP_HOST}\nport: {env: DROP_PORT}\nuser: " + sftptest.User + "\nroot: {env: DROP_ROOT}\n" + keys
}

func newRemote(t *testing.T, files, strategy string) remote {
	t.Helper()
	server := sftptest.Find(t)
	f := testdb.New(t)
	r := remote{share: share{f: f, vars: f.Env()}, server: server, at: server.Root(t), spill: filepath.Join(t.TempDir(), "spill")}
	r.vars["DROP_HOST"], r.vars["DROP_PORT"], r.vars["DROP_ROOT"] = server.Host, fmt.Sprint(server.Port), r.at
	r.vars["DROP_KEY"], r.vars["DROP_PASSWORD"] = sftptest.Fixture(t, "client/id_ed25519"), server.Password
	r.vars[engine.EnvTempDir] = r.spill
	r.dir = projectOf(t, f, map[string]string{
		"orders": "source: drop\nfiles: " + files + "\nformat: csv\ntarget: " + f.Table("orders") + "\nstrategy: " + strategy + "\n" + ordersColumns,
	})
	r.source(t, "private_key: {env: DROP_KEY}\nhost_key: "+sftptest.HostKey(t, "ed25519")+"\n")
	return r
}

// source gives the source its login and its host key check.
func (r remote) source(t *testing.T, keys string) {
	t.Helper()
	writeIn(t, r.dir, map[string]string{"sources/drop.yaml": dropSource(t, keys)})
}

// put writes a data file on the server.
func (r remote) put(t *testing.T, name, content string, modified time.Time) {
	t.Helper()
	r.server.Put(t, r.at, sftptest.File{Name: name, Content: []byte(content), Modified: modified})
}

// copies are the fetched copies there are now: each folder under the spill
// directory and each file in one, with its mode.
func (r remote) copies(t *testing.T) []string {
	t.Helper()
	var out []string
	folders, err := filepath.Glob(filepath.Join(r.spill, "fetched-*"))
	if err != nil {
		t.Fatal(err)
	}
	for _, folder := range folders {
		info, err := os.Stat(folder)
		if err != nil {
			continue
		}
		out = append(out, fmt.Sprintf("folder %s", info.Mode().Perm()))
		files, _ := os.ReadDir(folder)
		for _, file := range files {
			if file.Name() == "lock" {
				continue // the folder's lock, which is no copy (#422)
			}
			info, err := file.Info()
			if err != nil {
				t.Fatal(err)
			}
			content, err := os.ReadFile(filepath.Join(folder, file.Name()))
			if err != nil {
				t.Fatal(err)
			}
			out = append(out, fmt.Sprintf("%s %s %s", file.Name(), info.Mode().Perm(), fileSHA(string(content))))
		}
	}
	return out
}

// eventsOf are a run's events of one kind.
func eventsOf(evs *events, kind engine.EventKind) []engine.Event {
	var out []engine.Event
	for _, ev := range evs.list {
		if ev.Event == kind {
			out = append(out, ev)
		}
	}
	return out
}

var (
	monday  = time.Date(2026, 12, 14, 6, 0, 0, 0, time.UTC)
	tuesday = time.Date(2026, 12, 15, 6, 0, 0, 0, time.UTC)
)

func TestAPipelineRunLoadsCSVFilesFromAnSFTPServer(t *testing.T) {
	t.Parallel()
	r := newRemote(t, "in/orders-*.csv", "append")
	r.put(t, "in/orders-1.csv", mondayOrders, monday)
	r.put(t, "in/orders-2.csv", tuesdayOrders, tuesday)
	r.put(t, "in/returns-1.csv", "Order No\nA-0001\n", monday)

	// While the run is at its fetch's end: both files are fetched before
	// either is read, to a folder and to files only scoot's account can read.
	var whileFetched, kinds []string
	result, evs, err := runWith(t, env(r.vars), engine.RunRequest{ProjectDir: r.dir}, func(ev engine.Event) {
		kind := string(ev.Event)
		if ev.Stage != nil {
			kind += ":" + string(*ev.Stage)
		}
		kinds = append(kinds, kind)
		if ev.Event == engine.EventFilesFetched {
			whileFetched = r.copies(t)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	p := loaded(t, result)
	if *p.RowsExtracted != 3 || *p.RowsInserted != 3 {
		t.Errorf("the run extracted %d rows and inserted %d, want 3 and 3", *p.RowsExtracted, *p.RowsInserted)
	}
	if got, want := r.orderNumbers(t), "A-0001 A-0002 A-0003"; got != want {
		t.Errorf("the target holds %s, want %s", got, want)
	}
	sameLines(t, "the fetched copies, once the fetch was whole, were", whileFetched, []string{
		"folder -rwx------",
		"000001-orders-1.csv -rw------- " + fileSHA(mondayOrders),
		"000002-orders-2.csv -rw------- " + fileSHA(tuesdayOrders),
	})
	// They are deleted once the extract table is filled.
	if left := r.copies(t); len(left) != 0 {
		t.Errorf("after the run these fetched copies are left: %v", left)
	}

	// One event for the fetch, before any file is read and inside the
	// extract stage.
	fetched := eventsOf(evs, engine.EventFilesFetched)
	if len(fetched) != 1 {
		t.Fatalf("%d files_fetched events, want 1: %v", len(fetched), evs.kinds())
	}
	ev, size := fetched[0], int64(len(mondayOrders)+len(tuesdayOrders))
	if ev.Files == nil || *ev.Files != 2 || ev.Bytes == nil || *ev.Bytes != size || ev.DurationMS == nil || *ev.DurationMS < 0 ||
		ev.Level != engine.LevelInfo || ev.Pipeline == nil || *ev.Pipeline != "orders" || ev.RunID == nil || *ev.RunID != result.RunID || ev.File != nil || ev.Rows != nil {
		doc, _ := json.Marshal(ev)
		t.Errorf("the files_fetched event is %s\nwant 2 files, %d bytes and a duration, at info, of this pipeline run", doc, size)
	}
	if want := fmt.Sprintf("fetched 2 files, %d bytes in ", size); !strings.HasPrefix(ev.Message, want) {
		t.Errorf("the event's message is %q, want it to start %q", ev.Message, want)
	}
	if got, want := strings.Join(kinds, " "), "files_fetched file_finished file_finished stage_finished:extract"; !strings.Contains(got, want) {
		t.Errorf("the events are\n  %s\nwant the fetch, then each file, then the end of the extract stage:\n  %s", got, want)
	}

	// Each file is in the list with the hash taken as it arrived, and the
	// record says where the files were.
	sameLines(t, "the list of loaded files is", r.list(t, result.RunID), []string{
		loadedLine("in/orders-1.csv", mondayOrders, 2, "this run"),
		loadedLine("in/orders-2.csv", tuesdayOrders, 1, "this run"),
	})
	if got, want := r.modified(t, "in/orders-1.csv"), "2026-12-14T06:00:00"; got != want {
		t.Errorf("the list holds the modified time %s, want the server's, %s", got, want)
	}
	document := mssql.String(one(t, r.f, `SELECT document FROM _scoot.load_state WHERE project = N'`+r.f.Project+`'`))
	var held struct{ Kind, Host, Root string }
	if err := json.Unmarshal([]byte(document), &held); err != nil || held.Kind != "sftp" || held.Host != r.server.Address() || held.Root != r.at {
		t.Errorf("the load state beside the list is %s (%v)\nwant the kind sftp, the host %s and the root %s", document, err, r.server.Address(), r.at)
	}
	record := mssql.String(one(t, r.f, `SELECT CONCAT_WS(N' | ', source, source_kind, file_pattern, files_listed, files_matched, files_read) FROM _scoot.pipeline_runs WHERE run_id = N'`+result.RunID+`'`))
	// The listing is of the names under the pattern's fixed start.
	if want := "drop | sftp | in/orders-*.csv | 2 | 2 | 2"; record != want {
		t.Errorf("the run record holds %s, want %s", record, want)
	}
}

// A second run fetches what it must and no more: the new file to read it,
// and a loaded file whose listing moved to hash it, once.
func TestASecondRunFetchesOnlyTheNewFileAndTheOneWhoseListingMoved(t *testing.T) {
	t.Parallel()
	r := newRemote(t, "in/orders-*.csv", "append")
	r.put(t, "in/orders-1.csv", mondayOrders, monday)
	loaded(t, first(r.run(t)))

	// The same bytes under a later time, and a new file.
	r.put(t, "in/orders-1.csv", mondayOrders, tuesday)
	r.put(t, "in/orders-2.csv", tuesdayOrders, tuesday)

	// A plan fetches the file whose listing moved, and says so.
	planResult, err := local.New(engine.Options{LookupEnv: env(r.vars)}).Plan(context.Background(), engine.PlanRequest{ProjectDir: r.dir})
	if err != nil {
		t.Fatal(err)
	}
	entry := planned(t, planResult, "orders")
	if entry.SourceType != "sftp" || entry.Files == nil {
		t.Fatalf("the plan's entry is of the source type %q with the files %v", entry.SourceType, entry.Files)
	}
	if got, want := filesOf(t, entry), fmt.Sprintf(`{"listed":2,"matched":2,"hidden":0,"settling":0,"loaded":1,"fetched":{"files":1,"bytes":%d,"compared":0,"hashed":1},`+
		`"file_set":[{"name":"in/orders-2.csv","reason":"new","name_parts":{}}]}`, len(mondayOrders)); got != want {
		t.Errorf("the plan's files are\n  %s\nwant\n  %s", got, want)
	}
	if left := r.copies(t); len(left) != 0 {
		t.Errorf("after the plan these fetched copies are left: %v", left)
	}

	result, evs := r.run(t)
	if p := loaded(t, result); *p.RowsInserted != 1 {
		t.Errorf("the second run inserted %d rows, want the new file's 1", *p.RowsInserted)
	}
	fetched := eventsOf(evs, engine.EventFilesFetched)
	if len(fetched) != 1 || *fetched[0].Files != 1 || *fetched[0].Bytes != int64(len(tuesdayOrders)) {
		t.Errorf("the fetch of the file set is %+v, want one event of the 1 new file", fetched)
	}
	if got, want := r.modified(t, "in/orders-1.csv"), "2026-12-15T06:00:00"; got != want {
		t.Errorf("the list holds the modified time %s for the file whose listing moved, want %s", got, want)
	}
	if left := r.copies(t); len(left) != 0 {
		t.Errorf("after the run these fetched copies are left: %v", left)
	}
}

// The copies do not outlive a run that fails, or one that is cancelled.
func TestTheFetchedCopiesAreDeletedWhenTheRunFailsOrIsCancelled(t *testing.T) {
	t.Parallel()
	t.Run("a value that does not fit", func(t *testing.T) {
		r := newRemote(t, "in/orders-*.csv", "append")
		r.put(t, "in/orders-1.csv", ordersHeader+"A-0001,five,1.00,yes,2026-11-02,\n", monday)
		var whileFetched []string
		result, _, err := runWith(t, env(r.vars), engine.RunRequest{ProjectDir: r.dir}, func(ev engine.Event) {
			if ev.Event == engine.EventFilesFetched {
				whileFetched = r.copies(t)
			}
		})
		if err != nil {
			t.Fatal(err)
		}
		if msg := fileRunFailed(t, result, engine.FailExtractFailed); !strings.Contains(msg, "in/orders-1.csv") {
			t.Errorf("the failure is %q, want it to name the data file by its name on the server", msg)
		}
		if len(whileFetched) != 2 {
			t.Errorf("at the fetch's end the copies were %v, want a folder and one file", whileFetched)
		}
		if left := r.copies(t); len(left) != 0 {
			t.Errorf("after the failed run these fetched copies are left: %v", left)
		}
	})
	t.Run("a cancel once the files are fetched", func(t *testing.T) {
		r := newRemote(t, "in/orders-*.csv", "append")
		r.put(t, "in/orders-1.csv", mondayOrders, monday)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		var whileFetched []string
		sink := &watched{on: func(ev engine.Event) {
			if ev.Event == engine.EventFilesFetched {
				whileFetched = r.copies(t)
				cancel()
			}
		}}
		_, err := local.New(engine.Options{LookupEnv: env(r.vars), Sink: sink, MinLevel: engine.LevelInfo}).Run(ctx, engine.RunRequest{ProjectDir: r.dir})
		if err == nil && ctx.Err() == nil {
			t.Fatal("the run was not cancelled")
		}
		if len(whileFetched) != 2 {
			t.Errorf("at the fetch's end the copies were %v, want a folder and one file", whileFetched)
		}
		if left := r.copies(t); len(left) != 0 {
			t.Errorf("after the cancelled run these fetched copies are left: %v", left)
		}
		if exists(t, r.f, "orders") {
			t.Error("the cancelled run made the target")
		}
	})
}

func TestDoctorConnectsLogsInAndListsTheRootOfAnSFTPSource(t *testing.T) {
	t.Parallel()
	r := newRemote(t, "in/orders-*.csv", "append")
	// A data file doctor is to say nothing of, and to fetch nothing of.
	r.put(t, "in/orders-1.csv", mondayOrders, monday)
	hostKey := sftptest.HostKey(t, "ed25519")
	other := strings.TrimSpace(sftptest.Fixture(t, "client/other_host.pub"))
	connects := func(t *testing.T, vars map[string]string) engine.Check {
		t.Helper()
		result, err := doctor(t, vars, engine.DoctorRequest{ProjectDir: r.dir})
		if err != nil {
			t.Fatal(err)
		}
		return check(t, result, engine.CheckSourceConnects, "drop")
	}
	with := func(name, value string) map[string]string {
		vars := map[string]string{}
		for k, v := range r.vars {
			vars[k] = v
		}
		vars[name] = value
		return vars
	}

	if c := connects(t, r.vars); !c.OK || c.Message != "connected, logged in and listed the root" {
		t.Errorf("source_connects with a pinned host key: %+v", c)
	}
	if left := r.copies(t); len(left) != 0 {
		t.Errorf("doctor fetched: %v", left)
	}

	// The setting in force is named when the host key is not checked.
	r.source(t, "password: {env: DROP_PASSWORD}\ntrust_host_key: true\n")
	if c := connects(t, r.vars); !c.OK || c.Message != "connected, logged in and listed the root; trust_host_key: true is in force, so the server's host key was not checked" {
		t.Errorf("source_connects under trust_host_key: %+v", c)
	}

	// A failure says which step failed.
	for _, c := range []struct {
		name, keys string
		vars       map[string]string
		want       []string
	}{
		{"a port nothing listens on", "password: {env: DROP_PASSWORD}\nhost_key: " + hostKey + "\n", with("DROP_PORT", "1"),
			[]string{"could not reach the host: could not reach " + r.server.Host + ":1"}},
		{"a host key that is not the server's", "password: {env: DROP_PASSWORD}\nhost_key: " + other + "\n", r.vars,
			[]string{"could not check the host key: the host key of " + r.server.Address() + " is not the key given as host_key", "the server presented " + hostKey, "a key of type ssh-ed25519"}},
		{"a password the server refuses", "password: {env: DROP_PASSWORD}\nhost_key: " + hostKey + "\n", with("DROP_PASSWORD", "Not-the-password"),
			[]string{"could not log in: " + r.server.Address() + " refused the login of drop with its password"}},
		{"a private key with no line breaks", "private_key: {env: DROP_KEY}\nhost_key: " + hostKey + "\n", with("DROP_KEY", strings.ReplaceAll(strings.TrimSpace(r.vars["DROP_KEY"]), "\n", " ")),
			[]string{"could not log in: private_key: the key's line breaks were lost"}},
		{"an encrypted private key and no passphrase", "private_key: {env: DROP_KEY}\nhost_key: " + hostKey + "\n", with("DROP_KEY", sftptest.Fixture(t, "client/id_enc")),
			[]string{"could not log in: private_key: the key is encrypted and the source gives no private_key_passphrase"}},
		{"a root that is not there", "password: {env: DROP_PASSWORD}\nhost_key: " + hostKey + "\n", with("DROP_ROOT", r.at+"/gone"),
			[]string{"could not list the root: the root " + r.at + "/gone does not exist"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			r.source(t, c.keys)
			got := connects(t, c.vars)
			if got.OK {
				t.Fatalf("source_connects passed: %+v", got)
			}
			for _, want := range c.want {
				if !strings.Contains(got.Message, want) {
					t.Errorf("source_connects says\n  %s\nwant it to say\n  %s", got.Message, want)
				}
			}
		})
	}
}

// Every secret of the source is kept out of what scoot prints, the private
// key line by line: the library's own words for each failure, and scoot's.
func TestAnSFTPSourcesSecretsAreRedacted(t *testing.T) {
	t.Parallel()
	r := newRemote(t, "in/orders-*.csv", "append")
	hostKey := sftptest.HostKey(t, "ed25519")
	encrypted, passphrase := sftptest.Fixture(t, "client/id_enc"), sftptest.Fixture(t, "client/id_enc.passphrase")
	stranger := sftptest.Fixture(t, "client/id_stranger")
	for _, c := range []struct {
		name, keys string
		secrets    map[string]string
	}{
		{"a password the server refuses", "password: {env: DROP_PASSWORD}\nhost_key: " + hostKey + "\n", map[string]string{"DROP_PASSWORD": "Not-the-password-0f-drop"}},
		{"a private key the server does not know", "private_key: {env: DROP_KEY}\nhost_key: " + hostKey + "\n", map[string]string{"DROP_KEY": stranger}},
		{"a private key cut short", "private_key: {env: DROP_KEY}\nhost_key: " + hostKey + "\n", map[string]string{"DROP_KEY": stranger[:len(stranger)/2]}},
		{"a private key on one line", "private_key: {env: DROP_KEY}\nhost_key: " + hostKey + "\n", map[string]string{"DROP_KEY": strings.ReplaceAll(strings.TrimSpace(stranger), "\n", " ")}},
		{"a passphrase that is wrong", "private_key: {env: DROP_KEY}\nprivate_key_passphrase: {env: DROP_PASSPHRASE}\nhost_key: " + hostKey + "\n",
			map[string]string{"DROP_KEY": encrypted, "DROP_PASSPHRASE": "Not-the-passphrase-0f-drop"}},
		{"a passphrase that is right, and a root that is gone", "private_key: {env: DROP_KEY}\nprivate_key_passphrase: {env: DROP_PASSPHRASE}\nhost_key: " + hostKey + "\n",
			map[string]string{"DROP_KEY": encrypted, "DROP_PASSPHRASE": passphrase, "DROP_ROOT": r.at + "/gone"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			r.source(t, c.keys)
			vars := map[string]string{}
			for k, v := range r.vars {
				vars[k] = v
			}
			var secrets []string
			for name, value := range c.secrets {
				if vars[name] = value; name == "DROP_ROOT" {
					continue
				}
				secrets = append(secrets, value)
				// Each line of a key, and each word of one that lost its lines.
				for _, part := range strings.Fields(value) {
					if len(part) >= engine.MinRedactedLength && !strings.Contains(part, "-----") && part != "OPENSSH" && part != "PRIVATE" {
						secrets = append(secrets, part)
					}
				}
			}
			clean := func(what, text string) {
				t.Helper()
				for _, secret := range secrets {
					if strings.Contains(text, secret) {
						t.Errorf("%s holds %q, which is of a secret:\n  %s", what, secret, text)
					}
				}
			}
			checked, err := doctor(t, vars, engine.DoctorRequest{ProjectDir: r.dir})
			if err != nil {
				t.Fatal(err)
			}
			connects := check(t, checked, engine.CheckSourceConnects, "drop")
			if connects.OK {
				t.Fatalf("source_connects passed: %+v", connects)
			}
			doc, _ := json.Marshal(checked)
			clean("doctor's result", string(doc))

			result, evs, err := runWith(t, env(vars), engine.RunRequest{ProjectDir: r.dir}, nil)
			if err != nil {
				t.Fatal(err)
			}
			fileRunFailed(t, result, engine.BlockSourceUnreachable)
			doc, _ = json.Marshal(result)
			clean("the run's result", string(doc))
			for _, ev := range evs.list {
				line, _ := json.Marshal(ev)
				clean("a log line", string(line))
			}
			record := mssql.String(one(t, r.f, `SELECT ISNULL(error_message, N'') FROM _scoot.pipeline_runs WHERE run_id = N'`+result.RunID+`'`))
			clean("the run record", record)
			if record == "" {
				t.Error("the run record holds no error message")
			}
		})
	}
}

// Preview fetches the one file it shows, and deletes its copy.
func TestPreviewFetchesTheFileItShowsFromAnSFTPServer(t *testing.T) {
	t.Parallel()
	r := newRemote(t, "in/orders-*.csv", "append")
	r.put(t, "in/orders-1.csv", mondayOrders, monday)
	r.put(t, "in/orders-2.csv", tuesdayOrders, tuesday)
	shown, err := local.New(engine.Options{LookupEnv: env(r.vars)}).Preview(context.Background(), engine.PreviewRequest{ProjectDir: r.dir, Pipeline: "orders"})
	if err != nil {
		t.Fatal(err)
	}
	if shown.Source != "drop" || shown.Matched != 2 || shown.File != "in/orders-2.csv" || shown.Records == nil || len(shown.Problems) != 0 {
		doc, _ := json.Marshal(shown)
		t.Errorf("the preview is %s\nwant the newest of the 2 matching files of drop, in/orders-2.csv, with its records and no problem", doc)
	}
	if left := r.copies(t); len(left) != 0 {
		t.Errorf("after the preview these fetched copies are left: %v", left)
	}
}

// A Parquet pipeline's plan fetches the files whose footers it compares, and
// the run reads the fetched copies.
func TestParquetFilesAreFetchedFromAnSFTPServerForTheirFootersAndTheirRows(t *testing.T) {
	t.Parallel()
	r := newRemote(t, "in/orders-*.parquet", "full")
	writeIn(t, r.dir, map[string]string{
		"pipelines/orders.yaml": "source: drop\nfiles: in/orders-*.parquet\nformat: parquet\ntarget: " + r.f.Table("orders") + "\nstrategy: full\n",
	})
	var size int64
	for name, query := range map[string]string{
		"in/orders-1.parquet": "SELECT 'A-0001' AS order_no, 5 AS units",
		"in/orders-2.parquet": "SELECT 'A-0002' AS order_no, 7 AS units",
	} {
		at := filepath.Join(t.TempDir(), "made.parquet")
		size += p.Write(t, at, query)
		content, err := os.ReadFile(at)
		if err != nil {
			t.Fatal(err)
		}
		r.put(t, name, string(content), monday)
	}
	entry := r.ordersPlan(t)
	if want := fmt.Sprintf(`"fetched":{"files":2,"bytes":%d,"compared":2,"hashed":0}`, size); !strings.Contains(filesOf(t, entry), want) {
		t.Errorf("the plan's files are\n  %s\nwant them to hold\n  %s", filesOf(t, entry), want)
	}
	if left := r.copies(t); len(left) != 0 {
		t.Errorf("after the plan these fetched copies are left: %v", left)
	}
	result, evs := r.run(t)
	if got := loaded(t, result); *got.RowsInserted != 2 {
		t.Errorf("the run inserted %d rows, want 2", *got.RowsInserted)
	}
	if got, want := r.orderNumbers(t), "A-0001 A-0002"; got != want {
		t.Errorf("the target holds %s, want %s", got, want)
	}
	// Each file is fetched once, for its footer, and its copy is then read:
	// the fetch is told of all the same.
	if fetched := eventsOf(evs, engine.EventFilesFetched); len(fetched) != 1 || *fetched[0].Files != 2 || *fetched[0].Bytes != size {
		t.Errorf("the fetch of the file set is %+v, want one event of 2 files and %d bytes", fetched, size)
	}
	if left := r.copies(t); len(left) != 0 {
		t.Errorf("after the run these fetched copies are left: %v", left)
	}
}

// A settling time is decided from the times the server lists (#411): a file
// the server says was modified too lately is left, and not fetched.
func TestASettlingTimeIsDecidedFromTheTimesAnSFTPServerLists(t *testing.T) {
	t.Parallel()
	r := newRemote(t, "in/orders-*.csv", "append")
	writeIn(t, r.dir, map[string]string{
		"pipelines/orders.yaml": "source: drop\nfiles: in/orders-*.csv\nformat: csv\nsettled_for: 1h\ntarget: " + r.f.Table("orders") + "\nstrategy: append\n" + ordersColumns,
	})
	r.put(t, "in/orders-1.csv", mondayOrders, monday)
	r.put(t, "in/orders-2.csv", tuesdayOrders, tuesday)

	// Half an hour after the second file was written.
	result, evs := r.runAt(t, tuesday.Add(30*time.Minute), nil)
	if p := loaded(t, result); *p.RowsInserted != 2 {
		t.Errorf("the run inserted %d rows, want the 2 of the file that has settled", *p.RowsInserted)
	}
	if fetched := eventsOf(evs, engine.EventFilesFetched); len(fetched) != 1 || *fetched[0].Files != 1 || *fetched[0].Bytes != int64(len(mondayOrders)) {
		t.Errorf("the fetch of the file set is %+v, want one event of the 1 file that has settled", fetched)
	}
	sameLines(t, "the list of loaded files is", r.list(t, result.RunID), []string{loadedLine("in/orders-1.csv", mondayOrders, 2, "this run")})

	// Two hours after.
	result, _ = r.runAt(t, tuesday.Add(2*time.Hour), nil)
	if p := loaded(t, result); *p.RowsInserted != 1 {
		t.Errorf("the later run inserted %d rows, want the 1 of the file that has settled since", *p.RowsInserted)
	}
	if got, want := r.orderNumbers(t), "A-0001 A-0002 A-0003"; got != want {
		t.Errorf("the target holds %s, want %s", got, want)
	}
}
