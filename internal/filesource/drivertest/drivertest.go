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
	// some kinds keep.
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

// Option says what Run cannot ask of a kind.
type Option func(*asked)

type asked struct{ sourceSetsTimes bool }

// TheSourceSetsTheTimes says a root of the kind cannot give a file the
// modified time of its seed: an S3 object's is when it was put, and nothing
// changes it. The listing's time is then held to be near this machine's
// now, and the same in a second listing.
func TheSourceSetsTheTimes() Option { return func(a *asked) { a.sourceSetsTimes = true } }

// timesOfTheSource holds the modified times of a listing of the whole root,
// which the source set itself, to be near now and the same when listed
// again.
func timesOfTheSource(t *testing.T, driver filesource.Driver, files []filesource.File) {
	t.Helper()
	again, err := driver.List(context.Background(), "", true)
	if err != nil || len(again) != len(files) {
		t.Fatalf("a second List: %v, %v", again, err)
	}
	for i, f := range files {
		if age := time.Since(f.Modified); age < -5*time.Minute || age > 5*time.Minute {
			t.Errorf("the listing gives %s the modified time %s, which is not near now, when it was put", f.Name, f.Modified)
		}
		if !again[i].Modified.Equal(f.Modified) {
			t.Errorf("two listings give %s the modified times %s and %s", f.Name, f.Modified, again[i].Modified)
		}
	}
}

// Run runs every case against roots of one kind.
func Run(t *testing.T, root Root, options ...Option) {
	var kind asked
	for _, option := range options {
		option(&kind)
	}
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
			// A folder that is not there holds no name.
			{"2027/orders.csv", false, ""},
			{"2027/", true, ""},
		} {
			files, err := driver.List(context.Background(), c.prefix, c.deep)
			if err != nil {
				t.Errorf("List(%q, %v): %v", c.prefix, c.deep, err)
				continue
			}
			if got := names(files); got != c.want {
				t.Errorf("List(%q, %v) = %s, want %s", c.prefix, c.deep, got, c.want)
			}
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
		if kind.sourceSetsTimes {
			timesOfTheSource(t, driver, files)
			// The rest of the case holds the time each was to be given.
			files[0].Modified, files[1].Modified = modified, stamp
		}
		if f := files[0]; f.Name != "2026/orders.csv" || f.Size != 6 || !f.Modified.Equal(modified) {
			t.Errorf("the listing gives %+v, want 2026/orders.csv of 6 bytes modified at %s", f, modified)
		}
		if f := files[1]; f.Name != "empty.csv" || f.Size != 0 || !f.Modified.Equal(stamp) {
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
