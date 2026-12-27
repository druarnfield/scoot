package local_test

// An s3 source, end to end (file sources spec #394, sections 3, 13, 17 and
// 19; ADRs 0020 and 0028; issue #423): scoot lists a folder of a bucket,
// fetches each data file whole by the ETag that was listed, and the format
// reader reads the copy. The store is the container of compose.yaml, over
// HTTP and over HTTPS; each test skips itself without it. Every name of a
// bucket, a region and a key is made up, and no request leaves the machine.

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/s3source/s3test"
	"github.com/druarnfield/scoot/internal/testdb"
)

// bucket is a project with one s3 source, archive, whose root is a folder
// of the test's own in the store's bucket, and one pipeline, orders, that
// reads CSV files of it. Its fetched copies go to a directory of the test's
// own.
type bucket struct {
	share
	store s3test.Store
	// at is the root in the bucket.
	at string
}

func newBucket(t *testing.T, store s3test.Store, files, strategy string) bucket {
	t.Helper()
	f := testdb.New(t)
	b := bucket{share: share{f: f, vars: f.Env()}, store: store, at: store.Root(t)}
	b.vars["ARCHIVE_ENDPOINT"], b.vars["ARCHIVE_ROOT"], b.vars["ARCHIVE_REGION"] = store.Endpoint, b.at, testdb.S3Region
	b.vars["ARCHIVE_KEY_ID"], b.vars["ARCHIVE_SECRET"] = testdb.S3KeyID, store.Secret
	b.vars[engine.EnvTempDir] = filepath.Join(t.TempDir(), "spill")
	b.dir = projectOf(t, f, map[string]string{
		"orders": "source: archive\nfiles: " + files + "\nformat: csv\ntarget: " + f.Table("orders") + "\nstrategy: " + strategy + "\n" + ordersColumns,
	})
	keys := ""
	if store.CA != "" {
		keys = "certificate: " + store.CA + "\n"
	}
	b.source(t, keys)
	return b
}

// source gives the source its keys beside the address and the access key.
func (b bucket) source(t *testing.T, keys string) {
	t.Helper()
	writeIn(t, b.dir, map[string]string{"sources/archive.yaml": "type: s3\nbucket: " + s3test.Bucket +
		"\nroot: {env: ARCHIVE_ROOT}\nregion: {env: ARCHIVE_REGION}\nendpoint: {env: ARCHIVE_ENDPOINT}\npath_style: true\n" +
		"access_key_id: {env: ARCHIVE_KEY_ID}\nsecret_access_key: {env: ARCHIVE_SECRET}\n" + keys})
}

// put puts a data file in the store.
func (b bucket) put(t *testing.T, name, content string) {
	t.Helper()
	b.store.Put(t, b.at, s3test.File{Name: name, Content: []byte(content)})
}

// etags are the ETags the list of loaded files holds, by file name.
func (b bucket) etags(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, r := range b.f.Query(`SELECT file_name, ISNULL(etag, N'') FROM _scoot.loaded_files WHERE project = N'` + b.f.Project + `'`) {
		out[mssql.String(r[0])] = mssql.String(r[1])
	}
	return out
}

// with is the bucket's variables with one of them another.
func (b bucket) with(name, value string) map[string]string {
	vars := map[string]string{}
	for k, v := range b.vars {
		vars[k] = v
	}
	vars[name] = value
	return vars
}

func TestAPipelineRunLoadsCSVFilesFromAnS3Store(t *testing.T) {
	t.Parallel()
	for name, find := range map[string]func(testing.TB) s3test.Store{"over HTTP": s3test.Find, "over HTTPS, checked against the CA given": s3test.FindTLS} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			store := find(t)
			b := newBucket(t, store, "in/orders-*.csv", "append")
			b.put(t, "in/orders-1.csv", mondayOrders)
			b.put(t, "in/orders-2.csv", tuesdayOrders)
			b.put(t, "in/returns-1.csv", "Order No\nA-0001\n")

			result, evs, err := runWith(t, env(b.vars), engine.RunRequest{ProjectDir: b.dir}, nil)
			if err != nil {
				t.Fatal(err)
			}
			p := loaded(t, result)
			if *p.RowsExtracted != 3 || *p.RowsInserted != 3 {
				t.Errorf("the run extracted %d rows and inserted %d, want 3 and 3", *p.RowsExtracted, *p.RowsInserted)
			}
			if got, want := b.orderNumbers(t), "A-0001 A-0002 A-0003"; got != want {
				t.Errorf("the target holds %s, want %s", got, want)
			}
			fetched := eventsOf(evs, engine.EventFilesFetched)
			if size := int64(len(mondayOrders) + len(tuesdayOrders)); len(fetched) != 1 || *fetched[0].Files != 2 || *fetched[0].Bytes != size {
				t.Errorf("the fetch's events are %+v, want one of 2 files and %d bytes", fetched, size)
			}

			// Each file is in the list with the ETag its listing gave, which
			// is the one the store gives it now.
			etags := b.etags(t)
			for name, etag := range store.ETags(t, b.at, "in/orders-") {
				if etag == "" || etags[name] != etag {
					t.Errorf("the list of loaded files holds the ETag %q for %s, want the store's, %q", etags[name], name, etag)
				}
			}
			if len(etags) != 2 {
				t.Errorf("the list of loaded files holds %v, want the two files that were read", etags)
			}
			// What an s3 source records as its host is the bucket and where
			// it is.
			document := mssql.String(one(t, b.f, `SELECT document FROM _scoot.load_state WHERE project = N'`+b.f.Project+`'`))
			var held struct{ Kind, Host, Root string }
			wantHost := fmt.Sprintf("%s at %s:%d", s3test.Bucket, store.Host, store.Port)
			if err := json.Unmarshal([]byte(document), &held); err != nil || held.Kind != "s3" || held.Host != wantHost || held.Root != b.at {
				t.Errorf("the load state beside the list is %s (%v)\nwant the kind s3, the host %q and the root %s", document, err, wantHost, b.at)
			}
			record := mssql.String(one(t, b.f, `SELECT CONCAT_WS(N' | ', source, source_kind, file_pattern, files_listed, files_matched, files_read) FROM _scoot.pipeline_runs WHERE run_id = N'`+result.RunID+`'`))
			if want := "archive | s3 | in/orders-*.csv | 2 | 2 | 2"; record != want {
				t.Errorf("the run record holds %s, want %s", record, want)
			}

			// A second run finds both listed as they were loaded, ETag and
			// all, and fetches only the file that is new.
			b.put(t, "in/orders-3.csv", "Order No,Units,Net,Paid,Ordered On,Packed At\nA-0004,1,1.00,yes,2026-12-16,2026-12-16 08:00:00\n")
			result, evs, err = runWith(t, env(b.vars), engine.RunRequest{ProjectDir: b.dir}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if p := loaded(t, result); *p.RowsInserted != 1 {
				t.Errorf("the second run inserted %d rows, want the 1 of the new file", *p.RowsInserted)
			}
			if fetched := eventsOf(evs, engine.EventFilesFetched); len(fetched) != 1 || *fetched[0].Files != 1 {
				t.Errorf("the second run's fetch is %+v, want one event of 1 file", fetched)
			}
		})
	}
}

// An object replaced by one of the same size has another ETag, and that
// alone moves its listing when the store's clock has not: it is fetched,
// hashed and found changed.
func TestAnObjectReplacedIsFoundByItsETag(t *testing.T) {
	t.Parallel()
	b := newBucket(t, s3test.Find(t), "in/orders-*.csv", "merge")
	writeIn(t, b.dir, map[string]string{"pipelines/orders.yaml": "source: archive\nfiles: in/orders-*.csv\nformat: csv\ntarget: " + b.f.Table("orders") +
		"\nstrategy: merge\nunique_key: [order_no]\n" + ordersColumns})
	b.put(t, "in/orders-1.csv", mondayOrders)
	if _, _, err := runWith(t, env(b.vars), engine.RunRequest{ProjectDir: b.dir}, nil); err != nil {
		t.Fatal(err)
	}
	before := b.etags(t)["in/orders-1.csv"]
	// The same bytes but one digit: the same size.
	b.put(t, "in/orders-1.csv", strings.Replace(mondayOrders, "A-0001", "A-0009", 1))
	planResult, err := local.New(engine.Options{LookupEnv: env(b.vars)}).Plan(context.Background(), engine.PlanRequest{ProjectDir: b.dir})
	if err != nil {
		t.Fatal(err)
	}
	entry := planned(t, planResult, "orders")
	if entry.Files == nil || !strings.Contains(filesOf(t, entry), `"reason":"changed"`) {
		t.Errorf("the plan's files are %s, want in/orders-1.csv read as changed", filesOf(t, entry))
	}
	result, _, err := runWith(t, env(b.vars), engine.RunRequest{ProjectDir: b.dir}, nil)
	if err != nil {
		t.Fatal(err)
	}
	loaded(t, result)
	if after := b.etags(t)["in/orders-1.csv"]; after == "" || after == before {
		t.Errorf("the list holds the ETag %q after the object was replaced, and held %q before", after, before)
	}
	if got := b.orderNumbers(t); !strings.Contains(got, "A-0009") {
		t.Errorf("the target holds %s, want the replaced file's A-0009", got)
	}
}

func TestDoctorListsTheRootOfAnS3SourceAndSaysWhichStepFailed(t *testing.T) {
	t.Parallel()
	plain, secure := s3test.Find(t), s3test.FindTLS(t)
	b := newBucket(t, secure, "in/orders-*.csv", "append")
	// A data file doctor is to say nothing of, and to fetch nothing of.
	b.put(t, "in/orders-1.csv", mondayOrders)
	connects := func(t *testing.T, vars map[string]string) engine.Check {
		t.Helper()
		result, err := doctor(t, vars, engine.DoctorRequest{ProjectDir: b.dir})
		if err != nil {
			t.Fatal(err)
		}
		return check(t, result, engine.CheckSourceConnects, "archive")
	}
	const reached = "reached the store with the access key and listed the root"

	if c := connects(t, b.vars); !c.OK || c.Message != reached {
		t.Errorf("source_connects over HTTPS with the CA given: %+v", c)
	}
	if left, _ := filepath.Glob(filepath.Join(b.vars[engine.EnvTempDir], "fetched-*")); len(left) != 0 {
		t.Errorf("doctor fetched: %v", left)
	}

	// The setting in force is named when the connection is not fully checked.
	b.source(t, "trust_server_certificate: true\n")
	if c := connects(t, b.vars); !c.OK || c.Message != reached+"; trust_server_certificate: true is in force, so the store's certificate was not checked" {
		t.Errorf("source_connects under trust_server_certificate: %+v", c)
	}
	b.source(t, "")
	if c := connects(t, b.with("ARCHIVE_ENDPOINT", plain.Endpoint)); !c.OK || c.Message != reached+"; the endpoint is http://, so the connection is not encrypted" {
		t.Errorf("source_connects over HTTP: %+v", c)
	}

	// A failure says which step failed.
	ca := "certificate: " + secure.CA + "\n"
	for _, c := range []struct {
		name, keys string
		vars       map[string]string
		want       []string
	}{
		{"a port nothing listens on", ca, b.with("ARCHIVE_ENDPOINT", "https://127.0.0.1:1"),
			[]string{"could not reach the store: https://127.0.0.1:1 could not be reached"}},
		{"a certificate no CA given has signed", "", b.vars,
			[]string{"could not check the store's certificate: the certificate " + secure.Endpoint + " presents is signed by no authority among the system's CAs; give the CA that signed it as certificate"}},
		{"a name the certificate does not hold", ca + "host_name_in_certificate: store.example\n", b.vars,
			[]string{"could not check the store's certificate: ", "does not name store.example", "host_name_in_certificate"}},
		{"a secret the store refuses", ca, b.with("ARCHIVE_SECRET", "Not-the-secret-0f-archive"),
			[]string{"could not sign in with the access key: " + secure.Endpoint + " refused the access key " + testdb.S3KeyID}},
		{"a key id the store does not know", ca, b.with("ARCHIVE_KEY_ID", "NOT-THE-KEY"),
			[]string{"could not sign in with the access key: " + secure.Endpoint + " refused the access key NOT-THE-KEY"}},
		{"a region the store does not sign for", ca, b.with("ARCHIVE_REGION", "nowhere-9"),
			[]string{"could not use the region: " + secure.Endpoint + " refused a request signed for the region nowhere-9"}},
		{"a bucket asked for at a host name of its own", strings.Replace(ca, "certificate", "path_style: false\ncertificate", 1),
			b.with("ARCHIVE_ENDPOINT", fmt.Sprintf("https://localhost:%d", secure.Port)),
			[]string{"path_style is false, so the bucket was asked for at the host " + s3test.Bucket + ".localhost", "needs path_style: true"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			keys := c.keys
			if strings.Contains(keys, "path_style: false") {
				// The source file gives path_style once.
				writeIn(t, b.dir, map[string]string{"sources/archive.yaml": "type: s3\nbucket: " + s3test.Bucket +
					"\nroot: {env: ARCHIVE_ROOT}\nregion: {env: ARCHIVE_REGION}\nendpoint: {env: ARCHIVE_ENDPOINT}\n" +
					"access_key_id: {env: ARCHIVE_KEY_ID}\nsecret_access_key: {env: ARCHIVE_SECRET}\n" + keys})
			} else {
				b.source(t, keys)
			}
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

// The secret key and the session token are kept out of what scoot prints;
// the key's id is treated as a user is, and may be printed.
func TestAnS3SourcesSecretsAreRedacted(t *testing.T) {
	t.Parallel()
	b := newBucket(t, s3test.Find(t), "in/orders-*.csv", "append")
	b.source(t, "session_token: {env: ARCHIVE_TOKEN}\n")
	const secret, token = "Not-the-secret-0f-archive", "Not-a-token-0f-archive-either"
	vars := b.with("ARCHIVE_SECRET", secret)
	vars["ARCHIVE_TOKEN"] = token
	clean := func(what, text string) {
		t.Helper()
		for _, s := range []string{secret, token} {
			if strings.Contains(text, s) {
				t.Errorf("%s holds %q, which is a secret:\n  %s", what, s, text)
			}
		}
	}
	checked, err := doctor(t, vars, engine.DoctorRequest{ProjectDir: b.dir})
	if err != nil {
		t.Fatal(err)
	}
	connects := check(t, checked, engine.CheckSourceConnects, "archive")
	if connects.OK {
		t.Fatalf("source_connects passed: %+v", connects)
	}
	if !strings.Contains(connects.Message, testdb.S3KeyID) {
		t.Errorf("source_connects does not name the access key's id, which may be printed: %s", connects.Message)
	}
	doc, _ := json.Marshal(checked)
	clean("doctor's result", string(doc))

	result, evs, err := runWith(t, env(vars), engine.RunRequest{ProjectDir: b.dir}, nil)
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
	clean("the run record", mssql.String(one(t, b.f, `SELECT ISNULL(error_message, N'') FROM _scoot.pipeline_runs WHERE run_id = N'`+result.RunID+`'`)))
}

// A settling time on an s3 source is warned of by plan and by the run, with
// its code, and the file is loaded once it has waited all the same.
func TestPlanWarnsThatASettlingTimeOnAnS3SourceOnlyDelaysTheLoad(t *testing.T) {
	t.Parallel()
	b := newBucket(t, s3test.Find(t), "in/orders-*.csv", "append")
	writeIn(t, b.dir, map[string]string{
		"pipelines/orders.yaml": "source: archive\nfiles: in/orders-*.csv\nformat: csv\nsettled_for: 1h\ntarget: " + b.f.Table("orders") + "\nstrategy: append\n" + ordersColumns,
	})
	b.put(t, "in/orders-1.csv", mondayOrders)
	planResult, err := local.New(engine.Options{LookupEnv: env(b.vars)}).Plan(context.Background(), engine.PlanRequest{ProjectDir: b.dir})
	if err != nil {
		t.Fatal(err)
	}
	entry := planned(t, planResult, "orders")
	var warned []string
	for _, w := range entry.Warnings {
		if w.Code == engine.WarnSettledForNoEffect {
			warned = append(warned, w.Message)
		}
	}
	if len(warned) != 1 || !strings.Contains(warned[0], "on the s3 source archive, settled_for only delays the load") {
		t.Errorf("the plan's warnings are %+v, want one of settled_for_no_effect", entry.Warnings)
	}
	// The object was put a moment ago: it has not waited its hour.
	if entry.Files == nil || entry.Files.Settling != 1 {
		t.Errorf("the plan's files are %s, want 1 still settling", filesOf(t, entry))
	}
}
