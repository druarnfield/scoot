// Package drivertest is the one suite of list-and-fetch cases every file
// source kind passes (file sources spec #394, Testing Decisions): local on a
// temp folder, and each remote kind against its container. A kind's test
// gives Run a way to make a root that holds some files, and nothing else.
//
// What goes wrong in a fetch (a stall, a cut connection, a file that grows)
// is not here: a container cannot stop at an exact byte, so those run against
// in-process fakes. Only tests import this package.
package drivertest

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/filesource"
)

// Seed is one file a root holds before a case begins.
type Seed struct {
	// Name is the file's name under the root, with / between folders.
	Name    string
	Content []byte
	// Modified is when it was last modified: a whole second, which is all
	// some kinds keep. SameTime is for one that keeps less.
	Modified time.Time
}

// Root makes a root that holds exactly the files given and returns a driver
// of it, connected. It closes the driver and removes the files when the test
// ends.
type Root func(t *testing.T, files []Seed) filesource.Driver

// stamp is the modified time of a seed that does not care for one.
var stamp = time.Date(2026, 12, 20, 9, 30, 0, 0, time.UTC)

func seeds(names ...string) []Seed {
	var out []Seed
	for _, name := range names {
		out = append(out, Seed{Name: name, Content: []byte("a\n" + name + "\n"), Modified: stamp})
	}
	return out
}

func names(files []filesource.File) string {
	var out []string
	for _, f := range files {
		out = append(out, f.Name)
	}
	return strings.Join(out, " ")
}

// SameTime says the modified time a listing gives is what a kind lists of a
// file seeded with another. Most kinds list the time itself; a kind whose
// listing has it more coarsely gives Run its own.
type SameTime func(listed, seeded time.Time) bool

// NoFolders says a kind has no folders, only names: a prefix that names a
// folder which is not there lists as empty, where every other kind fails.
type NoFolders struct{}

// listsAs checks one listing: the names it gives, or, for a want of "no
// folder NAME", the failure of a folder that is not there, which a kind
// with no folders lists as empty.
func listsAs(t *testing.T, driver filesource.Driver, prefix string, deep bool, want string, folders bool) {
	t.Helper()
	files, err := driver.List(context.Background(), prefix, deep)
	if folder, missing := strings.CutPrefix(want, "no folder "); missing && folders {
		if !errors.Is(err, filesource.ErrNoFolder) || !strings.Contains(fmt.Sprint(err), "the folder "+folder+" does not exist") {
			t.Errorf("List(%q, %v) = %s, %v; want the failure of a folder that is not there, naming %s", prefix, deep, names(files), err, folder)
		}
		return
	} else if missing {
		want = ""
	}
	if err != nil {
		t.Errorf("List(%q, %v): %v", prefix, deep, err)
		return
	}
	if got := names(files); got != want {
		t.Errorf("List(%q, %v) = %s, want %s", prefix, deep, got, want)
	}
}

// optionsOf reads the options of a suite: how a kind's times compare, and
// whether it has folders.
func optionsOf(t *testing.T, options []any) (same SameTime, folders bool) {
	same, folders = SameTime(time.Time.Equal), true
	for _, option := range options {
		switch o := option.(type) {
		case SameTime:
			same = o
		case func(listed, seeded time.Time) bool:
			same = o
		case NoFolders:
			folders = false
		default:
			t.Fatalf("%T is no option of the suite", option)
		}
	}
	return same, folders
}

// Run runs every case against roots of one kind. An option is the kind's
// SameTime or NoFolders.
func Run(t *testing.T, root Root, options ...any) {
	same, folders := optionsOf(t, options)
	t.Run("a listing gives the names under a prefix in name order", func(t *testing.T) {
		driver := root(t, seeds("orders.csv", "orders.csv.part", "returns.csv",
			"2026/orders-11.csv", "2026/orders-12.csv", "2026/Orders-01.csv", "2026/q4/orders-10.csv"))
		for _, c := range []struct {
			prefix string
			deep   bool
			want   string
		}{
			{"orders.csv", false, "orders.csv orders.csv.part"},
			{"", false, "orders.csv orders.csv.part returns.csv"},
			{"", true, "2026/Orders-01.csv 2026/orders-11.csv 2026/orders-12.csv 2026/q4/orders-10.csv orders.csv orders.csv.part returns.csv"},
			// Byte by byte, so a capital sorts first; a folder below is not
			// listed unless asked for.
			{"2026/", false, "2026/Orders-01.csv 2026/orders-11.csv 2026/orders-12.csv"},
			{"2026/orders-", false, "2026/orders-11.csv 2026/orders-12.csv"},
			{"2026/", true, "2026/Orders-01.csv 2026/orders-11.csv 2026/orders-12.csv 2026/q4/orders-10.csv"},
			{"2026/q", true, "2026/q4/orders-10.csv"},
			{"missing.csv", false, ""},
			// A folder the prefix names that is not there fails the listing
			// (spec section 5), on a kind that has folders.
			{"2027/orders.csv", false, "no folder 2027"},
			{"2027/", true, "no folder 2027"},
			{"2026/q9/orders", false, "no folder 2026/q9"},
			{"2027/q1/", true, "no folder 2027/q1"},
			// A file where a folder is named is no folder either.
			{"orders.csv/x", false, "no folder orders.csv"},
		} {
			listsAs(t, driver, c.prefix, c.deep, c.want, folders)
		}
	})

	t.Run("a listing gives each file's size and modified time", func(t *testing.T) {
		modified := time.Date(2026, 11, 30, 23, 59, 58, 0, time.UTC)
		driver := root(t, []Seed{
			{Name: "2026/orders.csv", Content: []byte("a\n1\n2\n"), Modified: modified},
			{Name: "empty.csv", Modified: stamp},
		})
		files, err := driver.List(context.Background(), "", true)
		if err != nil || len(files) != 2 {
			t.Fatalf("List: %v, %v", files, err)
		}
		if f := files[0]; f.Name != "2026/orders.csv" || f.Size != 6 || !same(f.Modified, modified) {
			t.Errorf("the listing gives %+v, want 2026/orders.csv of 6 bytes modified at %s", f, modified)
		}
		if f := files[1]; f.Name != "empty.csv" || f.Size != 0 || !same(f.Modified, stamp) {
			t.Errorf("the listing gives %+v, want empty.csv of no bytes modified at %s", f, stamp)
		}
	})

	t.Run("a root is checked by listing it", func(t *testing.T) {
		if err := root(t, seeds("orders.csv")).Check(context.Background()); err != nil {
			t.Errorf("a root that holds a file: %v", err)
		}
		if err := root(t, nil).Check(context.Background()); err != nil {
			t.Errorf("a root that holds nothing: %v", err)
		}
	})

	t.Run("a fetch gives a file's bytes, first to last", func(t *testing.T) {
		// Larger than any one packet or buffer of a kind, and not a round
		// number of them; no two parts of it are alike.
		large := make([]byte, 5<<20+12345)
		for i := range large {
			large[i] = byte(i*7 + i>>8 + i>>16)
		}
		driver := root(t, []Seed{
			{Name: "2026/q4/large.bin", Content: large, Modified: stamp},
			{Name: "empty.csv", Modified: stamp},
			{Name: "small.csv", Content: []byte("id,name\n1,alpha\n"), Modified: stamp},
		})
		for name, want := range map[string][]byte{"2026/q4/large.bin": large, "empty.csv": nil, "small.csv": []byte("id,name\n1,alpha\n")} {
			var got bytes.Buffer
			if err := driver.Fetch(context.Background(), name, &got); err != nil {
				t.Errorf("Fetch(%s): %v", name, err)
				continue
			}
			if !bytes.Equal(got.Bytes(), want) {
				t.Errorf("Fetch(%s) gave %d bytes with SHA-256 %x, want %d bytes with %x", name, got.Len(), sha256.Sum256(got.Bytes()), len(want), sha256.Sum256(want))
			}
		}
		// One file after another on one driver, and the first again.
		var again bytes.Buffer
		if err := driver.Fetch(context.Background(), "small.csv", &again); err != nil || again.String() != "id,name\n1,alpha\n" {
			t.Errorf("a second fetch of small.csv gave %q and %v", again.String(), err)
		}
	})

	t.Run("a fetch of a file that is not there fails and names it", func(t *testing.T) {
		driver := root(t, seeds("orders.csv"))
		var got bytes.Buffer
		err := driver.Fetch(context.Background(), "2026/gone.csv", &got)
		if err == nil || !strings.Contains(err.Error(), "2026/gone.csv") {
			t.Errorf("got %v, want an error that names 2026/gone.csv", err)
		}
		if got.Len() != 0 {
			t.Errorf("%d bytes were written of a file that is not there", got.Len())
		}
	})

	t.Run("a listing and a fetch stop when their context has ended", func(t *testing.T) {
		driver := root(t, seeds("orders.csv"))
		ctx, cancel := context.WithCancelCause(context.Background())
		why := fmt.Errorf("the test stopped it")
		cancel(why)
		if _, err := driver.List(ctx, "", true); err == nil {
			t.Error("a listing under an ended context gave no error")
		}
		if err := driver.Fetch(ctx, "orders.csv", &bytes.Buffer{}); err == nil {
			t.Error("a fetch under an ended context gave no error")
		}
	})

	t.Run("a closed driver fails, and closing it again does nothing", func(t *testing.T) {
		driver := root(t, seeds("orders.csv"))
		if err := driver.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
		if err := driver.Close(); err != nil {
			t.Errorf("a second Close: %v", err)
		}
	})
}
