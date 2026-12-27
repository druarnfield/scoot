package csvtokenizer

import (
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/fileread"
)

// The awkward cases of the ticket: each file is read by the read as #430
// left it, which is DuckDB's reader, and by the spike with ranges of several
// sizes, the smallest a few bytes so that a range starts inside every kind
// of value. The two tables must be the same by count and checksum, or both
// reads must fail.

var awkward = []struct {
	name, text string
	// fails says both reads refuse the file; differs that they are known
	// to differ, with the reason in the report.
	fails, differs bool
	// columns are the columns listed, where they are not a, b and c.
	columns []fileread.Column
}{
	{name: "plain", text: "a,b,c\n1,x,y\n2,z,w\n"},
	{name: "quoted line breaks", text: "a,b,c\n1,\"one\ntwo\",y\n2,\"three\n\nfour\n\",w\n3,\"\n\",v\n"},
	{name: "quoted line breaks, crlf inside", text: "a,b,c\n1,\"one\r\ntwo\",y\n2,z,w\n"},
	{name: "quoted delimiters", text: "a,b,c\n1,\"x,y\",\",\"\n2,\",,,\",w\n"},
	{name: "doubled quotes", text: "a,b,c\n1,\"say \"\"hi\"\"\",\"\"\"\"\n2,\"\"\"\"\"\",\"a\"\"\"\n"},
	{name: "doubled quotes and line breaks", text: "a,b,c\n1,\"\"\"\n\"\"\",\"x\"\"\n,\"\"y\"\n2,z,w\n"},
	{name: "empty and quoted empty", text: "a,b,c\n1,,\"\"\n,\"\",\n\"\",,\n"},
	{name: "last record with no line end", text: "a,b,c\n1,x,y\n2,z,w"},
	{name: "last record quoted with no line end", text: "a,b,c\n1,x,y\n2,z,\"w\nw\""},
	{name: "last field empty with no line end", text: "a,b,c\n1,x,y\n2,z,"},
	{name: "crlf", text: "a,b,c\r\n1,x,y\r\n2,\"z\"\r\n3,,\r\n", fails: true},
	{name: "crlf well formed", text: "a,b,c\r\n1,x,y\r\n2,\"z\",\"w\"\r\n3,,\r\n"},
	{name: "crlf with no last line end", text: "a,b,c\r\n1,x,y\r\n2,z,w"},
	{name: "byte-order mark", text: "\xef\xbb\xbfa,b,c\n1,x,y\n"},
	{name: "header only", text: "a,b,c\n"},
	{name: "header only with no line end", text: "a,b,c"},
	{name: "blank lines", text: "a,b,c\n1,x,y\n\n2,z,w\n\n\n"},
	{name: "non-ascii", text: "a,b,c\n1,Zürich,\"日本, 語\"\n2,é,\"ü\n\"\n"},
	{name: "spaces kept", text: "a,b,c\n 1 ,  x, y  \n2,\" z \",w\n"},
	{name: "too few fields", text: "a,b,c\n1,x,y\n2,z\n3,p,q\n", fails: true},
	{name: "too few fields in the last record", text: "a,b,c\n1,x,y\n2,z", fails: true},
	{name: "too many fields", text: "a,b,c\n1,x,y\n2,z,w,v\n3,p,q\n", fails: true},
	{name: "empty fields beyond the header", text: "a,b,c\n1,x,y,\n2,z,w,,\n"},
	{name: "unterminated quote", text: "a,b,c\n1,x,y\n2,\"z,w\n3,p,q\n", fails: true},
	{name: "text after a closing quote", text: "a,b,c\n1,x,y\n2,\"z\"z,w\n3,p,q\n", fails: true},
	{name: "quote inside an unquoted value", text: "a,b,c\n1,x,y\n2,z\"z,w\n3,p,q\n"},
	{name: "quotes inside unquoted values, before line ends", text: "a,b,c\n1,x,y\"\n2,z\",w\n3,p\",\"q\nq\"\n4,5\" nail,\"r\"\n"},
	{name: "quote in the middle after a space", text: "a,b,c\n1,x,y\n2,z \"z\" z,\"w\"\n"},
	// DuckDB drops spaces before an opening quote and after a closing one.
	// The spike keeps the first as text, quotes and all, and refuses the
	// second.
	{name: "space before an opening quote", text: "a,b,c\n1, \"x\",y\n2,z,w\n", differs: true},
	{name: "space after a closing quote", text: "a,b,c\n1,\"x\" ,y\n2,z,w\n", differs: true},
	{name: "mixed line ends", text: "a,b,c\n1,x,y\r\n2,z,w\n3,p,q\r\n", fails: true},
	{name: "mixed line ends, crlf first", text: "a,b,c\r\n1,x,y\r\n2,z,w\n3,p,q\r\n", fails: true},
	{name: "lone carriage return in a value", text: "a,b,c\n1,x\ry,z\n2,z,w\n", fails: true},
	{name: "carriage return in a quoted value", text: "a,b,c\n1,\"x\ry\",z\n2,z,w\n"},
	{name: "a record of empty values", text: "a,b,c\n1,x,y\n,,\n2,z,w\n"},
	{name: "quoted empty field beyond the header", text: "a,b,c\n1,x,y,\"\"\n2,z,w\n", fails: true},
	{name: "a line of one space", text: "a,b,c\n1,x,y\n \n2,z,w\n", fails: true},
	{name: "byte that is not utf-8", text: "a,b,c\n1,x,y\n2,z\xff,w\n", fails: true},
	{name: "one column and blank lines", text: "a\n1\n\n2\n\"\"\n3\n\n", columns: awkwardColumns[:1]},
}

var awkwardColumns = []fileread.Column{
	{Name: "a", Type: "nvarchar(100)", Nullable: true},
	{Name: "b", Type: "nvarchar(100)", Nullable: true},
	{Name: "c", Type: "nvarchar(100)", Nullable: true},
}

// tableSum is a table's row count and a checksum of every row's content and
// place. A NULL and empty text hash apart.
func tableSum(t *testing.T, db *duck.DB, table string) string {
	t.Helper()
	var count int64
	var sum string
	err := db.QueryRowContext(context.Background(),
		"SELECT count(*), COALESCE(CAST(sum(CAST(hash(e) % 1000000007 AS HUGEINT) * (rowid % 1000003 + 1)) AS VARCHAR), '') FROM "+table+" e").Scan(&count, &sum)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%d rows, sum %s", count, sum)
}

// both reads a file by the current read and by the spike, once for each
// size of range, and returns what each made of it: a table's sum, or
// "fails: " and the error.
func both(t *testing.T, path string, columns []fileread.Column, ranges ...int) (current string, spike []string) {
	t.Helper()
	ctx := context.Background()
	db, err := duck.Open(ctx, duck.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	file := fileread.DataFile{Name: filepath.Base(path), Path: path, Size: info.Size()}
	if _, err := (fileread.Read{Format: fileread.CSV, Columns: columns, Files: []fileread.DataFile{file}}).Into(ctx, db, "current"); err != nil {
		current = "fails: " + err.Error()
	} else {
		current = tableSum(t, db, "current")
	}
	for _, size := range ranges {
		if _, err := (Read{Columns: columns, File: file, Range: size, Workers: 4}).Into(ctx, db, "spike"); err != nil {
			spike = append(spike, "fails: "+err.Error())
			continue
		}
		sum := tableSum(t, db, "spike")
		spike = append(spike, sum)
		if _, err := db.ExecContext(ctx, "DROP TABLE spike"); err != nil {
			t.Fatal(err)
		}
		// And by the hand-back that writes DuckDB's chunks itself.
		if _, err := (Read{Columns: columns, File: file, Range: size, Workers: 4}).IntoDirect(ctx, db, "direct"); err != nil {
			t.Errorf("ranges of %d bytes: the direct read fails: %v", size, err)
			continue
		}
		if direct := tableSum(t, db, "direct"); direct != sum {
			t.Errorf("ranges of %d bytes: the direct read made %s, and the spike %s", size, direct, sum)
		}
		if _, err := db.ExecContext(ctx, "DROP TABLE direct"); err != nil {
			t.Fatal(err)
		}
	}
	return current, spike
}

func TestAwkwardFilesReadAsDuckDBReadsThem(t *testing.T) {
	sizes := []int{1, 2, 3, 5, 7, 64, defaultRange}
	for _, c := range awkward {
		t.Run(c.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "awkward.csv")
			if err := os.WriteFile(path, []byte(c.text), 0o600); err != nil {
				t.Fatal(err)
			}
			columns := c.columns
			if columns == nil {
				columns = awkwardColumns
			}
			current, spikes := both(t, path, columns, sizes...)
			t.Logf("current: %s", current)
			t.Logf("spike:   %s", spikes[0])
			for i, spike := range spikes {
				failed := strings.HasPrefix(current, "fails") || strings.HasPrefix(spike, "fails")
				switch {
				case spike != spikes[0]:
					t.Errorf("ranges of %d bytes: the spike reads the file otherwise than with ranges of 1: %s", sizes[i], spike)
				case c.differs:
					if current == spike {
						t.Errorf("ranges of %d bytes: the reads are the same, and the case says they differ", sizes[i])
					}
				case strings.HasPrefix(current, "fails") != strings.HasPrefix(spike, "fails"):
					t.Errorf("ranges of %d bytes: one read fails and the other does not", sizes[i])
				case !failed && current != spike:
					t.Errorf("ranges of %d bytes: the tables differ", sizes[i])
				case failed != c.fails:
					t.Errorf("ranges of %d bytes: fails is %v, and the case says %v", sizes[i], failed, c.fails)
				}
			}
		})
	}
}

// A file of many records made at random from the awkward pieces, read with
// ranges far shorter than a record and with ranges that hold a few.
func TestARandomFileReadsAsDuckDBReadsIt(t *testing.T) {
	pieces := []string{"x", `5" nail`, `a"`, "", `""`, `"a,b"`, "\"one\ntwo\"", `"say ""hi"""`, `""""`, "Zürich", " spaced ", "\"\r\n\"", `","`, "\"\n\"\"\n\"", "12.5", `"plain"`}
	random := rand.New(rand.NewPCG(431, 1))
	var text strings.Builder
	text.WriteString("a,b,c\n")
	for range 20000 {
		for i := range 3 {
			if i > 0 {
				text.WriteByte(',')
			}
			text.WriteString(pieces[random.IntN(len(pieces))])
		}
		text.WriteByte('\n')
	}
	path := filepath.Join(t.TempDir(), "random.csv")
	if err := os.WriteFile(path, []byte(strings.ReplaceAll(text.String(), "\n,,\n", "\nx,,\n")), 0o600); err != nil {
		t.Fatal(err)
	}
	sizes := []int{3, 11, 100, 4096, defaultRange}
	current, spikes := both(t, path, awkwardColumns, sizes...)
	for i, spike := range spikes {
		if current != spike || strings.HasPrefix(current, "fails") {
			t.Errorf("ranges of %d bytes:\ncurrent: %s\nspike:   %s", sizes[i], current, spike)
		}
	}
}

// A value that does not fit is named by its record's number in the file,
// whatever range it is in, and a malformed record by its own.
func TestARecordIsNumberedAcrossRanges(t *testing.T) {
	var text strings.Builder
	text.WriteString("n,note\n")
	for i := 1; i <= 500; i++ {
		switch i {
		case 137, 420:
			fmt.Fprintf(&text, "x%d,\"a\nnote\"\n", i)
		default:
			fmt.Fprintf(&text, "%d,\"a\nnote\"\n", i)
		}
	}
	path := filepath.Join(t.TempDir(), "numbered.csv")
	if err := os.WriteFile(path, []byte(text.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	columns := []fileread.Column{{Name: "n", Type: "int", Nullable: true}, {Name: "note", Type: "nvarchar(20)", Nullable: true}}
	sizes := []int{9, 100, defaultRange}
	current, spikes := both(t, path, columns, sizes...)
	for i, spike := range spikes {
		for _, want := range []string{"record 137", "record 420", "x137", "x420"} {
			if !strings.Contains(spike, want) || !strings.Contains(current, want) {
				t.Errorf("ranges of %d bytes: no %q\ncurrent: %s\nspike:   %s", sizes[i], want, current, spike)
			}
		}
	}

	bad := strings.Replace(text.String(), "\n300,", "\n300,extra,", 1)
	if err := os.WriteFile(path, []byte(bad), 0o600); err != nil {
		t.Fatal(err)
	}
	_, spikes = both(t, path, columns, sizes...)
	for i, spike := range spikes {
		if !strings.Contains(spike, "record 300:") {
			t.Errorf("ranges of %d bytes: the malformed record is not numbered 300: %s", sizes[i], spike)
		}
	}
}

// The read by a table function on several threads lands the same rows, in
// no order, and numbers a record as the ordered read does.
func TestTheUnorderedReadLandsTheSameRows(t *testing.T) {
	ctx := context.Background()
	var text strings.Builder
	text.WriteString("n,note\n")
	for i := 1; i <= 30000; i++ {
		switch i {
		case 137, 20420:
			fmt.Fprintf(&text, "x%d,\"a\nnote\"\n", i)
		default:
			fmt.Fprintf(&text, "%d,\"a\nnote, %d\"\n", i, i)
		}
	}
	columns := []fileread.Column{{Name: "n", Type: "nvarchar(10)", Nullable: true}, {Name: "note", Type: "nvarchar(20)", Nullable: true}}
	path := filepath.Join(t.TempDir(), "unordered.csv")
	if err := os.WriteFile(path, []byte(text.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	file := fileread.DataFile{Name: "unordered.csv", Path: path, Size: int64(text.Len())}
	db, err := duck.Open(ctx, duck.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, "SET preserve_insertion_order = false"); err != nil {
		t.Fatal(err)
	}
	content := func(table string) string {
		var sum string
		if err := db.QueryRowContext(ctx, "SELECT CAST(count(*) AS VARCHAR) || ' rows, ' || CAST(sum(CAST(hash(e) % 1000000007 AS HUGEINT)) AS VARCHAR) FROM "+table+" e").Scan(&sum); err != nil {
			t.Fatal(err)
		}
		return sum
	}
	if _, err := (fileread.Read{Format: fileread.CSV, Columns: columns, Files: []fileread.DataFile{file}}).Into(ctx, db, "current"); err != nil {
		t.Fatal(err)
	}
	for _, size := range []int{50, 1000, 1 << 16} {
		table := fmt.Sprintf("unordered_%d", size)
		if _, err := (Read{Columns: columns, File: file, Range: size, Workers: 4}).IntoUnordered(ctx, db, table); err != nil {
			t.Fatal(err)
		}
		if got, want := content(table), content("current"); got != want {
			t.Errorf("ranges of %d bytes: %s, and the current read has %s", size, got, want)
		}
	}

	columns[0].Type = "int"
	for _, size := range []int{50, 1000, 1 << 16} {
		_, err := (Read{Columns: columns, File: file, Range: size, Workers: 4}).IntoUnordered(ctx, db, "misfit")
		for _, want := range []string{"record 137", "record 20420", "2 values"} {
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("ranges of %d bytes: no %q in %v", size, want, err)
			}
		}
	}
}
