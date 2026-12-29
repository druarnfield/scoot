package state_test

// The list of loaded files and the load state record beside it (file sources
// spec #394, sections 14 and 23; issue #405).

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/state"
	"github.com/druarnfield/scoot/internal/testdb"
)

// savedFilesSources are the saved documents of the record beside the list,
// by format, each with what it must give. A released format's are never
// edited.
var savedFilesSources = map[int]map[string]state.FilesSource{
	1: {
		"loaded-files-format-1-local.json": {
			Kind: "local", Root: "/srv/drop/sales", Reading: "a7e8c6422a31bc4c1414a053e92b7dd088a48f0b5346f2a960d614a90a50b7b3",
		},
		"loaded-files-format-1-windows-share.json": {
			Kind: "local", Root: `\\files01\Daily Files`, Reading: strings.Repeat("0", 64),
		},
	},
}

func savedFilesSource(t *testing.T, name string) string {
	t.Helper()
	document, err := os.ReadFile(filepath.Join("testdata", "load_state", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(document)
}

func TestEveryFormatOfTheRecordBesideTheListOfLoadedFilesIsStillRead(t *testing.T) {
	for format := 1; format <= state.FilesSourceFormat; format++ {
		if len(savedFilesSources[format]) == 0 {
			t.Errorf("format %d has no saved document: write one by hand, from its description in docs/maintainers/changing-the-records.md", format)
		}
	}
	for format, documents := range savedFilesSources {
		for name, want := range documents {
			got, err := state.ReadFilesSource(int64(format), savedFilesSource(t, name))
			if err != nil || got != want {
				t.Errorf("%s gives\n%+v, %v; want\n%+v", name, got, err, want)
			}
		}
	}
	for name, c := range map[string]struct {
		format   int64
		document string
		says     string
	}{
		"a later format": {2, `{}`, "format 2"},
		"no root":        {1, `{"kind":"local","host":"","reading":"00"}`, "no root"},
		"another key":    {1, `{"kind":"local","host":"","root":"/a","reading":"00","files":3}`, "not the JSON of format 1"},
		"no JSON":        {1, `local`, "not the JSON of format 1"},
		"two documents":  {1, `{"kind":"local","host":"","root":"/a","reading":"00"}{}`, "something follows"},
	} {
		if _, err := state.ReadFilesSource(c.format, c.document); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v; want an error that says %q", name, err, c.says)
		}
	}
}

// What scoot writes is the format as it is described: the saved documents
// again, but for white space and the order of the keys.
func TestTheRecordBesideTheListIsWrittenInTheFormatOfTheSavedDocuments(t *testing.T) {
	for name, record := range savedFilesSources[state.FilesSourceFormat] {
		written, err := record.Document()
		if err != nil {
			t.Fatal(err)
		}
		var got, want map[string]any
		if err := json.Unmarshal([]byte(written), &got); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(savedFilesSource(t, name)), &want); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s is written as %s", name, written)
		}
	}
}

func TestTheListOfLoadedFilesKeepsANameExactlyAndIsATargetsOwn(t *testing.T) {
	t.Parallel()
	srv := testdb.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := migrate(t, srv); err != nil {
		t.Fatal(err)
	}
	server := srv.Server()
	const first, second = "01890000-0000-7000-8000-000000000001", "01890000-0000-7000-8000-000000000002"
	at := time.Date(2026, 11, 2, 6, 15, 30, 123456789, time.FixedZone("", 3600))
	file := func(name string, size int64, sha string, rows int64) state.LoadedFile {
		return state.LoadedFile{Name: name, Size: size, Modified: at, SHA256: strings.Repeat(sha, 64), Rows: rows}
	}
	record := func(target, run string, f state.FilesLoaded) {
		t.Helper()
		if err := state.RecordLoadedFiles(ctx, server, "p", target, "orders", run, f); err != nil {
			t.Fatalf("the list of %s: %v", target, err)
		}
	}
	list := func(project, target string) []string {
		t.Helper()
		files, err := state.ReadLoadedFiles(ctx, server, project, target)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, f := range files {
			if f.Pipeline != "orders" || f.LoadedAt.IsZero() || f.Accepted || f.AcceptedBy != "" || f.ETag != "" {
				t.Errorf("the row of %s: %+v; want it loaded by orders, at a time, and not accepted", f.Name, f)
			}
			out = append(out, fmt.Sprintf("%s %d %s %d %s %s", f.Name, f.Size, f.SHA256[:1], f.Rows, f.Modified.Format("2006-01-02T15:04:05.000000000Z07:00"), f.RunID[35:]))
		}
		return out
	}
	// The time is kept in UTC, to 100 nanoseconds.
	const kept = "2026-11-02T05:15:30.123456700Z"
	if got := source.ListingTime(at).Format("2006-01-02T15:04:05.000000000Z07:00"); got != kept {
		t.Errorf("a listing's time is kept as %s, want %s", got, kept)
	}

	// Names that differ in case or in an accent are different files, whatever
	// the database's collation.
	names := []string{"In/Orders.csv", "in/Orders.csv", "in/it's.csv", "in/orders.csv", "in/ördérs.csv"}
	var read []state.LoadedFile
	for i, name := range names {
		read = append(read, file(name, int64(100+i), "a", int64(i)))
	}
	record("DW.stg.Orders", first, state.FilesLoaded{Replace: true, Read: read})
	record("dw.stg.other", first, state.FilesLoaded{Read: []state.LoadedFile{file("in/orders.csv", 7, "f", 1)}})
	var want []string
	for i, name := range names {
		want = append(want, fmt.Sprintf("%s %d a %d %s 1", name, 100+i, i, kept))
	}
	if got := list("p", "dw.stg.orders"); !reflect.DeepEqual(got, want) {
		t.Errorf("the list is\n  %s\nwant, in the order of the names byte by byte,\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
	// It is read by file name from SQL, exactly.
	rows, err := srv.Query(ctx, "SELECT run_id, rows_loaded FROM _scoot.loaded_files WHERE target = N'dw.stg.orders' AND file_name = N'in/Orders.csv'")
	if err != nil || len(rows) != 1 || mssql.Int(rows[0][1]) != 1 {
		t.Errorf("the rows of in/Orders.csv: %v, %v; want the one of that name, case included", rows, err)
	}

	// A later run adds a file, reads one again under its name, and records
	// the listing of one whose listing alone moved.
	later := at.Add(48 * time.Hour)
	relisted := state.LoadedFile{Name: "in/orders.csv", Size: 999, Modified: later}
	record("dw.stg.orders", second, state.FilesLoaded{
		Read:   []state.LoadedFile{file("in/new.csv", 5, "b", 50), file("in/Orders.csv", 6, "c", 60)},
		Listed: []state.LoadedFile{relisted},
	})
	want[1] = "in/Orders.csv 6 c 60 " + kept + " 2"
	want[3] = "in/orders.csv 999 a 3 2026-11-04T05:15:30.123456700Z 1"
	want = append(want[:3:3], append([]string{"in/new.csv 5 b 50 " + kept + " 2"}, want[3:]...)...)
	// SQL Server takes a name that differs only in a space at the end for the
	// same key. Such a file is refused, and never takes the other's place.
	spaced := state.FilesLoaded{Read: []state.LoadedFile{file("in/orders.csv ", 1, "9", 1)}}
	if err := state.RecordLoadedFiles(ctx, server, "p", "dw.stg.orders", "orders", second, spaced); err == nil || !strings.Contains(err.Error(), "pk_scoot_loaded_files") {
		t.Errorf("a name that differs in a space at the end: %v; want the key to refuse it", err)
	}
	if got := list("p", "dw.stg.orders"); !reflect.DeepEqual(got, want) {
		t.Errorf("after the later run the list is\n  %s\nwant\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}

	// Replacing it leaves the run's files alone, and another target's list
	// and another project's are as they were.
	record("dw.stg.orders", second, state.FilesLoaded{Replace: true, Read: []state.LoadedFile{file("in/only.csv", 1, "d", 1)}})
	if got, want := list("p", "dw.stg.orders"), []string{"in/only.csv 1 d 1 " + kept + " 2"}; !reflect.DeepEqual(got, want) {
		t.Errorf("the replaced list is %q, want %q", got, want)
	}
	if got, want := list("p", "dw.stg.other"), []string{"in/orders.csv 7 f 1 " + kept + " 1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("another target's list is %q, want %q", got, want)
	}
	if got := list("q", "dw.stg.orders"); got != nil {
		t.Errorf("another project's list is %q, want none", got)
	}
	// More files than one statement takes.
	var many []state.LoadedFile
	for i := range 1201 {
		many = append(many, file(fmt.Sprintf("in/day-%04d.csv", i), 1, "e", 1))
	}
	record("dw.stg.many", first, state.FilesLoaded{Replace: true, Read: many})
	if got := list("p", "dw.stg.many"); len(got) != 1201 {
		t.Errorf("%d of 1,201 files are listed", len(got))
	}
}

// The record beside the list is load state of its own kind: it is read
// beside a watermark, replaced with it, and damage when it cannot be read.
func TestTheRecordBesideTheListIsLoadStateOfItsOwnKind(t *testing.T) {
	t.Parallel()
	srv := testdb.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := migrate(t, srv); err != nil {
		t.Fatal(err)
	}
	server := srv.Server()
	const run = "01890000-0000-7000-8000-000000000001"
	files := &state.FilesSource{Kind: "local", Root: "/srv/drop", Reading: strings.Repeat("1", 64)}
	value := "7"
	watermark := &source.Watermark{Column: "id", Family: source.FamilyNumber, SourceType: "int", Value: &value, Source: "src", Reads: "dbo.orders"}
	if err := state.ReplaceLoadState(ctx, server, "p", "dw.stg.orders", "orders", run, watermark, files); err != nil {
		t.Fatal(err)
	}
	loaded, err := state.ReadAllLoadState(ctx, server, "p", "DW.stg.orders")
	if err != nil || loaded.Damage != "" || loaded.Files == nil || *loaded.Files != *files || loaded.Watermark == nil || *loaded.Watermark.Value != "7" {
		t.Errorf("the load state: %+v, %v; want the record of the files and the watermark", loaded, err)
	}
	if w, damage, err := state.ReadLoadState(ctx, server, "p", "dw.stg.orders"); err != nil || damage != "" || w == nil {
		t.Errorf("the watermark beside a list: %+v, %q, %v; want it, and no damage", w, damage, err)
	}
	row, err := srv.Query(ctx, "SELECT CONCAT(kind, N' ', format, N' ', pipeline, N' ', run_id) FROM _scoot.load_state WHERE kind = N'loaded_files'")
	if err != nil || len(row) != 1 || mssql.String(row[0][0]) != "loaded_files 1 orders "+run {
		t.Errorf("the record's row: %v, %v", row, err)
	}

	// A success that vouches for no list leaves none: the next run finds it
	// missing, not empty.
	if err := state.ReplaceLoadState(ctx, server, "p", "dw.stg.orders", "orders", run, watermark, nil); err != nil {
		t.Fatal(err)
	}
	if left, err := state.ReadAllLoadState(ctx, server, "p", "dw.stg.orders"); err != nil || left.Files != nil || left.Watermark == nil {
		t.Errorf("after a success with no list: %+v, %v; want the watermark alone", left, err)
	}

	if err := state.ReplaceLoadState(ctx, server, "p", "dw.stg.orders", "orders", run, nil, files); err != nil {
		t.Fatal(err)
	}
	if _, err := srv.Exec(ctx, "UPDATE _scoot.load_state SET document = N'{}' WHERE kind = N'loaded_files'"); err != nil {
		t.Fatal(err)
	}
	loaded, err = state.ReadAllLoadState(ctx, server, "p", "dw.stg.orders")
	if err != nil || loaded.Files != nil || !strings.Contains(loaded.Damage, "the record of its loaded files cannot be read: its document has no kind") {
		t.Errorf("a record that cannot be read: %+v, %v; want damage that says which record and why", loaded, err)
	}
}
