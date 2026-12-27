package ftpsource_test

// What the driver makes of a server's listing (issue #424): files alone, and
// nothing left out in silence. The listings are the answers of a server in
// this process, so these run without a container, on Windows too.

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/filesource"
	"github.com/druarnfield/scoot/internal/filesource/drivertest"
	"github.com/druarnfield/scoot/internal/ftpsource/ftptest"
)

func TestTheSuiteOfEveryKindAgainstTheServerOfTheTestsOwn(t *testing.T) {
	served := func(mlsd bool) drivertest.Root {
		return func(t *testing.T, files []drivertest.Seed) filesource.Driver {
			var put []ftptest.File
			for _, f := range files {
				put = append(put, ftptest.File(f))
			}
			return connect(t, (&ftptest.Fake{MLSD: mlsd}).Serve(t, put...).Config("."))
		}
	}
	t.Run("with MLSD", func(t *testing.T) { drivertest.Run(t, served(true)) })
	t.Run("without", func(t *testing.T) { drivertest.Run(t, served(false), ftptest.ListedToTheMinute) })
}

// listed is one listing of a root as the driver gives it, a file a line.
func listed(t *testing.T, mlsd bool, lines ...string) (string, error) {
	t.Helper()
	fake := &ftptest.Fake{MLSD: mlsd, Listing: func(folder string) (string, bool) {
		return strings.Join(lines, "\r\n") + "\r\n", folder == ftptest.Home
	}}
	files, err := connect(t, fake.Serve(t).Config(ftptest.Home)).List(context.Background(), "", false)
	var out []string
	for _, f := range files {
		out = append(out, fmt.Sprintf("%s %d %s", f.Name, f.Size, f.Modified.Format("2006-01-02T15:04:05.999Z07:00")))
	}
	return strings.Join(out, "\n"), err
}

func TestAListingKeepsOnlyFileEntries(t *testing.T) {
	for name, c := range map[string]struct {
		mlsd  bool
		lines []string
		want  string
	}{
		"MLSD, with the folder itself, the one above and a link": {true, []string{
			"Type=cdir;Modify=20261220093000; .",
			"Type=pdir;Modify=20261220093000; ..",
			"type=dir;modify=20261220093000; 2026",
			"Type=OS.unix=slink:/data/latest.csv;Size=9;Modify=20261220093000; latest.csv",
			"Size=4;TYPE=File;Modify=20261220093001;Perm=adfr;UNIX.mode=0644; orders 1.csv",
			"Type=file;Size=0;Modify=20261220093002.125; orders 2.csv",
			"",
		}, "orders 1.csv 4 2026-12-20T09:30:01Z\norders 2.csv 0 2026-12-20T09:30:02.125Z"},
		"ls, with a heading, links, a device and folders": {false, []string{
			"total 24",
			"drwxr-xr-x    2 1000     1000         4096 Nov 02  2024 .",
			"drwxr-xr-x    2 1000     1000         4096 Nov 02  2024 ..",
			"drwxr-xr-x    2 1000     1000         4096 Nov 02  2024 2026",
			"lrwxrwxrwx    1 1000     1000           15 Nov 02  2024 latest.csv -> orders 1.csv",
			"srwxr-xr-x    1 1000     1000            0 Nov 02  2024 socket",
			"-rw-r--r--    1 1000     1000            4 Nov 02  2024 orders 1.csv",
		}, "orders 1.csv 4 2024-11-02T00:00:00Z"},
		"MS-DOS, as IIS lists": {false, []string{
			"11-02-24  08:18AM       <DIR>          2026",
			"11-02-24  08:18PM                    4 orders 1.csv",
			"11-02-2024  20:19                 1204 orders 2.csv",
		}, "orders 1.csv 4 2024-11-02T20:18:00Z\norders 2.csv 1204 2024-11-02T20:19:00Z"},
		"nothing": {false, nil, ""},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := listed(t, c.mlsd, c.lines...)
			if err != nil || got != c.want {
				t.Errorf("the listing is\n%s\nwith %v, want\n%s", got, err, c.want)
			}
		})
	}
}

func TestAListingLineThatCannotBeReadFailsTheListingAndIsShown(t *testing.T) {
	const good = "-rw-r--r--    1 1000     1000            4 Nov 02  2024 orders-1.csv"
	const goodFacts = "Type=file;Size=4;Modify=20261220093001; orders-1.csv"
	for name, c := range map[string]struct {
		mlsd bool
		line string
		why  string
	}{
		"a form of its own":               {false, "orders-2.csv 4 bytes, yesterday", ""},
		"a size that is no number":        {false, "-rw-r--r--    1 1000     1000            x Nov 02  2024 orders-2.csv", ""},
		"a month in another language":     {false, "-rw-r--r--    1 1000     1000            4 Okt 02  2024 orders-2.csv", ""},
		"a name with a folder":            {false, "-rw-r--r--    1 1000     1000            4 Nov 02  2024 in/orders-2.csv", "names more than the entry"},
		"MLSD with a line of ls's":        {true, good, ""},
		"MLSD with no type":               {true, "Size=4;Modify=20261220093001; orders-2.csv", "gives no type"},
		"MLSD with no size":               {true, "Type=file;Modify=20261220093001; orders-2.csv", "gives no size"},
		"MLSD with a size of no number":   {true, "Type=file;Size=big;Modify=20261220093001; orders-2.csv", "gives no size"},
		"MLSD with no time":               {true, "Type=file;Size=4; orders-2.csv", "gives no time of its last change"},
		"MLSD with a time that is no day": {true, "Type=file;Size=4;Modify=20261320093001; orders-2.csv", "gives no time of its last change"},
	} {
		t.Run(name, func(t *testing.T) {
			first := good
			if c.mlsd {
				first = goodFacts
			}
			// Between two lines that can be read, as well as last.
			for _, lines := range [][]string{{first, c.line}, {first, c.line, first}} {
				got, err := listed(t, c.mlsd, lines...)
				if err == nil {
					t.Fatalf("the listing gave %q and no error", got)
				}
				for _, want := range []string{"has a line scoot cannot read", fmt.Sprintf("%q", c.line), c.why} {
					if !strings.Contains(err.Error(), want) {
						t.Errorf("the error lacks %q:\n  %v", want, err)
					}
				}
			}
		})
	}
}

// Some servers answer the listing of an empty folder with a no.
func TestAnEmptyFolderAServerAnswersWithANoIsEmpty(t *testing.T) {
	fake := &ftptest.Fake{Answer: func(command, _ string) (string, bool) { return "550 No files found.", command == "LIST" }}
	files, err := connect(t, fake.Serve(t).Config(ftptest.Home)).List(context.Background(), "", true)
	if err != nil || len(files) != 0 {
		t.Errorf("got %v and %v, want no file and no error", files, err)
	}
	fake = &ftptest.Fake{Answer: func(command, _ string) (string, bool) { return "550 No such file or directory.", command == "LIST" }}
	if files, err := connect(t, fake.Serve(t).Config(ftptest.Home)).List(context.Background(), "", true); err == nil {
		t.Errorf("a listing the server refused gave %v and no error", files)
	}
}

// A folder that is there and may not be read is an error, and never a folder
// with no file: a server says neither plainly.
func TestAFolderThatMayNotBeReadFailsTheListing(t *testing.T) {
	eachEncrypt(t, func(t *testing.T, server ftptest.Server) {
		for name, mode := range map[string]os.FileMode{"not entered": 0, "entered and not read": 0o111} {
			t.Run(name, func(t *testing.T) {
				root := ftptest.Root(t, ftptest.File{Name: "in/2026/orders.csv", Content: []byte("a\n")}, ftptest.File{Name: "out/orders.csv"})
				at := ftptest.Local(t, root, "in/2026")
				if err := os.Chmod(at, mode); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = os.Chmod(at, 0o755) })
				driver := connect(t, server.Config(root))
				for _, prefix := range []string{"", "in/2026/orders"} {
					files, err := driver.List(context.Background(), prefix, true)
					if err == nil || !strings.Contains(err.Error(), "the folder in/2026 cannot be listed") {
						t.Errorf("List(%q) gave %v and %v, want an error of the folder in/2026", prefix, files, err)
					}
				}
				if files, err := driver.List(context.Background(), "out/", true); err != nil || len(files) != 1 {
					t.Errorf("the folder beside it gave %v and %v", files, err)
				}
			})
		}
	})
}

// A link is no file entry, and what a listing says of it is not what it
// leads to.
func TestALinkIsNotListed(t *testing.T) {
	server := ftptest.Find(t, ftptest.Encryptions[0])
	root := ftptest.Root(t, ftptest.File{Name: "2026/orders.csv", Content: []byte("a\n")})
	for to, at := range map[string]string{"2026/orders.csv": "latest.csv", "2026": "this-year", "gone.csv": "broken.csv"} {
		if err := os.Symlink(to, ftptest.Local(t, root, at)); err != nil {
			t.Fatal(err)
		}
	}
	files, err := connect(t, server.Config(root)).List(context.Background(), "", true)
	if err != nil || len(files) != 1 || files[0].Name != "2026/orders.csv" {
		t.Errorf("got %v and %v, want 2026/orders.csv alone", files, err)
	}
}

// Names a server may take for something else are only ever sent inside a
// path, and a folder is listed from within.
func TestNamesThatLookLikeOptionsOrPatterns(t *testing.T) {
	eachEncrypt(t, func(t *testing.T, server ftptest.Server) {
		names := []string{"-a/-l.csv", "in [1]/orders {2}.csv", "in 1/orders 2.csv", "naïve/Zürich ☂.csv"}
		var files []ftptest.File
		for _, name := range names {
			files = append(files, ftptest.File{Name: name, Content: []byte(name)})
		}
		driver := connect(t, server.Config(ftptest.Root(t, files...)))
		for _, name := range names {
			found, err := driver.List(context.Background(), name, false)
			if err != nil || len(found) != 1 || found[0].Name != name {
				t.Errorf("List(%q) gave %v and %v", name, found, err)
			}
			var got strings.Builder
			if err := driver.Fetch(context.Background(), name, &got); err != nil || got.String() != name {
				t.Errorf("Fetch(%q) gave %q and %v", name, got.String(), err)
			}
		}
	})
}

// The driver asks for MLSD where the server offers it and for LIST where it
// does not, and for no file's time by itself.
func TestWhatTheServerIsAskedFor(t *testing.T) {
	for _, mlsd := range []bool{true, false} {
		fake := &ftptest.Fake{MLSD: mlsd}
		driver := connect(t, fake.Serve(t, ftptest.File{Name: "orders.csv", Content: []byte("a\n")}).Config("."))
		if driver.OffersMLSD() != mlsd {
			t.Errorf("a server with MLSD %v is said to offer it: %v", mlsd, driver.OffersMLSD())
		}
		if _, err := driver.List(context.Background(), "", true); err != nil {
			t.Fatal(err)
		}
		asked := fake.Commands()
		if slices.Contains(asked, "MLSD") != mlsd || slices.Contains(asked, "LIST") == mlsd || slices.Contains(asked, "MDTM") {
			t.Errorf("a server with MLSD %v was asked %v", mlsd, asked)
		}
	}
}
