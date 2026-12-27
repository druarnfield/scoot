package extract_test

// A source that can be asked for a file exactly as it was listed (ADR 0020:
// "on S3 the fetch asks for the ETag that was listed"; issue #423), against
// a file source in this process whose files have ETags.

import (
	"context"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"

	"github.com/druarnfield/scoot/internal/extract"
	"github.com/druarnfield/scoot/internal/filesource"
	"github.com/druarnfield/scoot/internal/filesource/fakesource"
)

// tagged is a fake source whose every file has an ETag, of its version, and
// which refuses a fetch by another: as a bucket does.
type tagged struct {
	mu       sync.Mutex
	versions map[string]int
	// asked is each ETag a fetch asked for, by file name.
	asked map[string][]string
	// plain counts the fetches that asked for no file as listed.
	plain int
}

func (g *tagged) etag(name string) string {
	return fmt.Sprintf(`"version-%d-of-%s"`, g.versions[name], name)
}

type taggedDriver struct {
	filesource.Driver
	of *tagged
}

func (d taggedDriver) List(ctx context.Context, prefix string, deep bool) ([]filesource.File, error) {
	files, err := d.Driver.List(ctx, prefix, deep)
	d.of.mu.Lock()
	defer d.of.mu.Unlock()
	for i := range files {
		files[i].ETag = d.of.etag(files[i].Name)
	}
	return files, err
}

func (d taggedDriver) Fetch(ctx context.Context, name string, into io.Writer) error {
	d.of.mu.Lock()
	d.of.plain++
	d.of.mu.Unlock()
	return d.Driver.Fetch(ctx, name, into)
}

func (d taggedDriver) FetchListed(ctx context.Context, listed filesource.File, into io.Writer) error {
	d.of.mu.Lock()
	d.of.asked[listed.Name] = append(d.of.asked[listed.Name], listed.ETag)
	now := d.of.etag(listed.Name)
	d.of.mu.Unlock()
	if listed.ETag != now {
		return fmt.Errorf("%s changed while it was fetched: the object of that name is no longer the one that was listed", listed.Name)
	}
	return d.Driver.Fetch(ctx, listed.Name, into)
}

func openTagged(t *testing.T, server *fakesource.Server, of *tagged) *extract.SourceQuery {
	t.Helper()
	conn, err := extract.OverDriver(context.Background(), duckDB(t), func(ctx context.Context) (filesource.Driver, error) {
		driver, err := server.Connect(ctx)
		if err != nil {
			return nil, err
		}
		return taggedDriver{Driver: driver, of: of}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(conn.Close)
	query, err := conn.Open(context.Background(), extract.Query{Files: &extract.Files{
		Pattern: "*.csv", Format: "csv", Columns: []extract.FileColumn{{Name: "id", Type: "int", Nullable: true}},
	}}, extract.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return query
}

func TestAFetchAsksTheSourceForTheFileAsItWasListed(t *testing.T) {
	server := fakesource.New()
	server.Put("orders.csv", orders(3), listedAt)
	server.Put("returns.csv", orders(2), listedAt)
	of := &tagged{versions: map[string]int{"orders.csv": 4, "returns.csv": 1}, asked: map[string][]string{}}
	query := openTagged(t, server, of)
	rows, err := query.Extract(context.Background(), "stage")
	if err != nil || rows != 5 {
		t.Fatalf("the extract read %d rows and %v, want 5", rows, err)
	}
	if got, want := fmt.Sprint(of.asked), `map[orders.csv:["version-4-of-orders.csv"] returns.csv:["version-1-of-returns.csv"]]`; got != want {
		t.Errorf("the fetches asked for %s, want each file once by the ETag its listing gave: %s", got, want)
	}
	if of.plain != 0 {
		t.Errorf("%d fetches asked for a file by its name alone", of.plain)
	}
	for _, read := range query.FilesRead() {
		if want := fmt.Sprintf(`"version-%d-of-%s"`, of.versions[read.Name], read.Name); read.ETag != want {
			t.Errorf("%s was read under the ETag %s, want %s", read.Name, read.ETag, want)
		}
	}
}

// The object is replaced after it was listed: the store refuses the ETag,
// and that is a file that changed, failed at once and not fetched again.
func TestAStaleETagFailsAsAFileThatChangedAndIsNotTriedAgain(t *testing.T) {
	server := fakesource.New()
	server.Put("orders.csv", orders(3), listedAt)
	of := &tagged{versions: map[string]int{"orders.csv": 1}, asked: map[string][]string{}}
	query := openTagged(t, server, of)
	of.mu.Lock()
	of.versions["orders.csv"] = 2
	of.mu.Unlock()
	rows, err := query.Extract(context.Background(), "stage")
	if err == nil {
		t.Fatalf("the extract read %d rows of an object that was replaced after it was listed", rows)
	}
	if want := "the data file orders.csv changed while it was fetched"; !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "attempts") {
		t.Errorf("the extract failed with %q, want it to say %q and nothing of attempts", err, want)
	}
	if got := of.asked["orders.csv"]; len(got) != 1 {
		t.Errorf("orders.csv was asked for %d times, want once: %v", len(got), got)
	}
	if got := server.Fetches("orders.csv"); got != 0 {
		t.Errorf("%d fetches of orders.csv reached its bytes", got)
	}
}
