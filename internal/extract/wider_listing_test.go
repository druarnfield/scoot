package extract_test

// The listing made wider than a file pattern asks for, so that a name that
// fits but for its case can be said, is no reason for a run to fail (issue
// #464): over a local source, and over a file source in this process.

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/extract"
	"github.com/druarnfield/scoot/internal/filesource"
	"github.com/druarnfield/scoot/internal/filesource/fakesource"
	"github.com/druarnfield/scoot/internal/project"
)

// openLocal opens the files a pattern picks from a root that holds these
// files, and these links, each of which leads to itself: no user can look at
// what such a link leads to, and the error is not that it does not exist.
func openLocal(t *testing.T, pattern string, files, unreadable []string) (*extract.SourceQuery, error) {
	t.Helper()
	root := t.TempDir()
	at := func(name string) string {
		where := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(where), 0o755); err != nil {
			t.Fatal(err)
		}
		return where
	}
	for _, name := range files {
		if err := os.WriteFile(at(name), []byte("id\n1\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range unreadable {
		if err := os.Symlink(at(name), at(name)); err != nil {
			t.Skipf("this user cannot make a link: %v", err)
		}
	}
	src := &project.Source{Name: "share", Type: project.SourceLocal, Local: &project.LocalSource{Root: literal(root)}}
	conn, err := extract.Connect(context.Background(), duckDB(t), src, noVariables, extract.ConnectOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(conn.Close)
	return conn.Open(context.Background(), ordersOf(pattern), extract.Options{})
}

func ordersOf(pattern string) extract.Query {
	return extract.Query{Files: &extract.Files{
		Pattern: pattern, Format: "csv", Columns: []extract.FileColumn{{Name: "id", Type: "int", Nullable: true}},
	}}
}

func TestALinkThePatternDoesNotAskForThatCannotBeLookedAtFailsNothing(t *testing.T) {
	query, err := openLocal(t, "in/sales-*.csv", []string{"in/sales-1.csv"}, []string{"in/archive"})
	if err != nil {
		t.Fatalf("the source query was not opened: %v", err)
	}
	if set := query.Files().FileSet; len(set) != 1 || set[0].Name != "in/sales-1.csv" {
		t.Errorf("the file set is %+v, want in/sales-1.csv alone", set)
	}
}

// The names that could be compared are not all of them, so none is said: not
// even one that begins as the pattern does.
func TestNoNameIsSaidToFitButForItsCaseWhereTheFolderCannotBeListedWhole(t *testing.T) {
	files := []string{"in/sales-1.csv", "in/sales-2.CSV"}
	query, err := openLocal(t, "in/sales-*.csv", files, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := query.Files(); got.CaseOnly != 1 {
		t.Fatalf("of a folder listed whole %d names fit but for their case, want 1", got.CaseOnly)
	}
	query, err = openLocal(t, "in/sales-*.csv", files, []string{"in/archive"})
	if err != nil {
		t.Fatal(err)
	}
	if got := query.Files(); got.CaseOnly != 0 || got.CaseOnlyNames != nil {
		t.Errorf("%d names are said to fit but for their case, %v, want none", got.CaseOnly, got.CaseOnlyNames)
	}
}

// One that begins as the pattern does may be a data file: the run would load
// less than the folder holds and say nothing.
func TestALinkThatBeginsAsThePatternDoesAndCannotBeLookedAtFailsTheListing(t *testing.T) {
	_, err := openLocal(t, "in/sales-*.csv", []string{"in/sales-1.csv"}, []string{"in/archive", "in/sales-2.csv"})
	if err == nil || !strings.Contains(err.Error(), "in/sales-2.csv cannot be read") {
		t.Errorf("got %v, want an error that says in/sales-2.csv cannot be read", err)
	}
}

// losing is a driver whose listings fail with the errors given, one each in
// order, and which keeps the start of each listing asked of it. The listings
// after those answer, as no lost connection does: one asked on the connection
// that was lost would hide the loss.
type losing struct {
	filesource.Driver
	fails []error
	asked []string
}

func (l *losing) List(ctx context.Context, prefix string, deep bool) ([]filesource.File, error) {
	if l.asked = append(l.asked, prefix); len(l.asked) <= len(l.fails) {
		return nil, l.fails[len(l.asked)-1]
	}
	return l.Driver.List(ctx, prefix, deep)
}

// A connection lost is no reason to list less: the same listing is asked for
// again on a new one, and what it finds is told as of any whole listing.
func TestAConnectionLostInTheWiderListingIsMadeAgainForTheSameListing(t *testing.T) {
	lost, unreadable := filesource.Lost(errors.New("the connection to fake.example was lost")), errors.New("in/other cannot be read")
	for name, c := range map[string]struct {
		fails []error
		asked []string
	}{
		"lost in the wider listing": {[]error{lost}, []string{"in/", "in/"}},
		// Begun again from the wider one, so that what is counted is not of
		// the part of the names the narrower one lists.
		"lost in the narrower one after it": {[]error{unreadable, lost}, []string{"in/", "in/sales-", "in/"}},
	} {
		t.Run(name, func(t *testing.T) {
			server := fakesource.New()
			server.Put("in/sales-1.csv", orders(1), listedAt)
			server.Put("in/Sales-2.csv", orders(1), listedAt)
			driver := &losing{fails: c.fails}
			conn, err := extract.OverDriver(context.Background(), duckDB(t), func(ctx context.Context) (filesource.Driver, error) {
				var err error
				driver.Driver, err = server.Connect(ctx)
				return driver, err
			})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(conn.Close)
			query, err := conn.Open(context.Background(), ordersOf("in/sales-*.csv"), extract.Options{})
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(driver.asked, c.asked) {
				t.Errorf("the listings asked for start with %q, want %q", driver.asked, c.asked)
			}
			if got := server.Connections(); got != 2 {
				t.Errorf("the server was connected to %d times, want 2", got)
			}
			if found := query.Files(); found.Matched != 1 || found.CaseOnly != 1 {
				t.Errorf("%d files matched and %d fit but for their case, want 1 and 1", found.Matched, found.CaseOnly)
			}
		})
	}
}
