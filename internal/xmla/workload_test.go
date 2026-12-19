package xmla_test

// The benchmark workloads of xmlatest (spec #123, section 15): generated
// rowsets of any length, held to the form SSAS sends.

import (
	"context"
	"io"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// A streamed reply is read as the same document held whole would be, and the
// connection answers the next statement.
func TestAStreamedReplyIsReadAsTheSameDocumentHeldWhole(t *testing.T) {
	document := fixture(t, "tabular-dax-table.xml")
	for name, opts := range map[string]xmlatest.Options{
		"frames as SSAS sends them": {},
		"a frame of one byte":       {FrameBytes: 1},
		"the whole in one frame":    {FrameBytes: 60_000},
		"split at every layer":      {FrameBytes: 700, RecordBytes: 64, WriteBytes: 50},
	} {
		t.Run(name, func(t *testing.T) {
			srv := xmlatest.Start(t, opts)
			srv.Reply("whole", document)
			srv.Stream("streamed", func(w io.Writer) error {
				// In pieces that meet no boundary of any layer.
				for rest := document; rest != ""; {
					n := min(len(rest), 333)
					if _, err := io.WriteString(w, rest[:n]); err != nil {
						return err
					}
					rest = rest[n:]
				}
				return nil
			})
			conn := open(t, srv)
			var read [][][]xmla.Value
			for _, statement := range []string{"whole", "streamed", "whole"} {
				rows, err := conn.Query(context.Background(), statement)
				if err != nil {
					t.Fatalf("Query %s: %v", statement, err)
				}
				read = append(read, readAll(t, rows))
			}
			wantRows(t, read[1], read[0])
			wantRows(t, read[2], read[0])
		})
	}
}

// generated is a workload's reply, written whole.
func generated(t *testing.T, w xmlatest.Workload, seed uint64, rows int) string {
	t.Helper()
	doc := w.Document(seed, rows)
	var b strings.Builder
	if err := doc.Write(&b); err != nil {
		t.Fatal(err)
	}
	if got := int64(b.Len()); got != doc.Len() {
		t.Errorf("%s of %d rows: Len is %d, and %d bytes were written", w.Name, rows, doc.Len(), got)
	}
	return b.String()
}

// form is the form of a rowset, with its values taken out: what a generator
// must get right for the client to do the work a server makes it do.
type form struct {
	// head is everything before the first row and tail everything after the
	// last: the envelope, the schema block and the end tags.
	head, tail string
	// cells are the forms the cells of each type were seen in: the cell's
	// attributes, and its text with every run of digits written as one 9.
	// A string's is only the references it holds.
	cells map[string]map[string]bool
	// missing names the columns some row leaves out, and filled those some
	// row has.
	missing, filled map[string]bool
	// rowBytes is the mean length of a row, and longest the longest text
	// of each column.
	rowBytes int
	longest  map[string]int
}

var (
	cellPattern = regexp.MustCompile(`^<([^ />]+)((?: [^ />]+)*)>([^<]*)</([^ />]+)>`)
	digits      = regexp.MustCompile(`[0-9]+`)
	references  = regexp.MustCompile(`&[^;]*;`)
	typeOnCell  = regexp.MustCompile(`xsi:type="([^"]*)"`)
)

func formOf(t *testing.T, fields []xmlatest.Field, document string) form {
	t.Helper()
	first, last := strings.Index(document, "<row>"), strings.LastIndex(document, "</row>")
	if first < 0 || last < 0 {
		t.Fatal("the document holds no row")
	}
	last += len("</row>")
	f := form{
		head: document[:first], tail: document[last:], cells: map[string]map[string]bool{},
		missing: map[string]bool{}, filled: map[string]bool{}, longest: map[string]int{},
	}
	rows := strings.Split(strings.TrimSuffix(strings.TrimPrefix(document[first:last], "<row>"), "</row>"), "</row><row>")
	f.rowBytes = (last - first) / len(rows)
	for n, row := range rows {
		for _, field := range fields {
			name := xmlatest.ElementName(field.Name)
			m := cellPattern.FindStringSubmatch(row)
			if m == nil || m[1] != name {
				f.missing[field.Name] = true
				continue
			}
			if m[4] != name {
				t.Fatalf("row %d: <%s> is closed by </%s>", n+1, name, m[4])
			}
			row = row[len(m[0]):]
			f.filled[field.Name] = true
			f.longest[field.Name] = max(f.longest[field.Name], len(m[3]))
			kind := field.Type
			if own := typeOnCell.FindStringSubmatch(m[2]); own != nil {
				kind = own[1]
			}
			seen := []string{m[2] + ">" + digits.ReplaceAllString(m[3], "9")}
			if kind == "xsd:string" || kind == "" {
				seen = []string{m[2] + ">"}
				for _, ref := range references.FindAllString(m[3], -1) {
					seen = append(seen, m[2]+">"+ref)
				}
			}
			if f.cells[kind] == nil {
				f.cells[kind] = map[string]bool{}
			}
			for _, s := range seen {
				f.cells[kind][s] = true
			}
		}
		if row != "" {
			t.Fatalf("row %d holds something after its cells, or a cell out of order: %.200s", n+1, row)
		}
	}
	return f
}

// wantForm fails unless a generated reply has the form of a server's.
func wantForm(t *testing.T, generated, server form) {
	t.Helper()
	if generated.head != server.head {
		t.Errorf("the head differs:\n got %s\nwant %s", generated.head, server.head)
	}
	if generated.tail != server.tail {
		t.Errorf("the tail differs:\n got %s\nwant %s", generated.tail, server.tail)
	}
	if !reflect.DeepEqual(generated.cells, server.cells) {
		t.Errorf("the forms of cells differ:\n got %v\nwant %v", generated.cells, server.cells)
	}
	if !reflect.DeepEqual(generated.missing, server.missing) || !reflect.DeepEqual(generated.filled, server.filled) {
		t.Errorf("columns left out: got %v, want %v;\ncolumns filled: got %v, want %v",
			generated.missing, server.missing, generated.filled, server.filled)
	}
	if g, s := generated.rowBytes, server.rowBytes; g < s*4/5 || g > s*5/4 {
		t.Errorf("a row is %d bytes on average, and the server's is %d", g, s)
	}
	for name, s := range server.longest {
		if g := generated.longest[name]; g > 2*s+8 || s > 2*g+8 {
			t.Errorf("the longest %s is %d bytes, and the server's is %d", name, g, s)
		}
	}
}

// Acceptance check 19 of #123: the generator writes XML in the form SSAS
// sends, shape by shape. The fixtures are the replies of Adventure Works to
// each workload's statement.
func TestEachWorkloadHasTheFormOfItsRecordedFixture(t *testing.T) {
	for _, w := range xmlatest.Workloads {
		t.Run(w.Name, func(t *testing.T) {
			recorded := formOf(t, w.Fields(), fixture(t, w.Fixture))
			wantForm(t, formOf(t, w.Fields(), generated(t, w, 1, 1000)), recorded)
		})
	}
}

// The shapes are the four of section 15.
func TestTheWorkloadsAreTheFourShapes(t *testing.T) {
	types := func(w xmlatest.Workload) map[string]int {
		count := map[string]int{}
		for _, f := range w.Fields() {
			count[f.Type]++
		}
		return count
	}
	for _, c := range []struct {
		w    xmlatest.Workload
		want map[string]int
	}{
		{xmlatest.NarrowTyped, map[string]int{"xsd:long": 3, "xsd:double": 3, "xsd:dateTime": 2}},
		{xmlatest.WideMixed, map[string]int{"xsd:string": 14, "xsd:long": 3, "xsd:decimal": 8, "xsd:dateTime": 5}},
		{xmlatest.LongStrings, map[string]int{"xsd:long": 1, "xsd:string": 3}},
		{xmlatest.UntypedMDX, map[string]int{"xsd:string": 2, "": 6}},
	} {
		if got := types(c.w); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s declares %v, want %v", c.w.Name, got, c.want)
		}
	}
}

// A workload is the same for the same seed, at any length: two runs of a
// benchmark read the same bytes.
func TestAWorkloadIsDecidedByItsSeed(t *testing.T) {
	for _, w := range xmlatest.Workloads {
		t.Run(w.Name, func(t *testing.T) {
			long := generated(t, w, 7, 2500)
			if generated(t, w, 7, 2500) != long {
				t.Error("one seed gave two replies")
			}
			if generated(t, w, 8, 2500) == long {
				t.Error("two seeds gave one reply")
			}
			if got := strings.Count(long, "<row>"); got != 2500 {
				t.Errorf("the reply holds %d rows, want 2500", got)
			}
			short := generated(t, w, 7, 30)
			if start := short[:strings.LastIndex(short, "</row>")]; !strings.HasPrefix(long, start) {
				t.Error("a shorter reply is not the start of a longer one")
			}
			rows := mustQuery(t, short)
			if got := len(readAll(t, rows)); got != 30 {
				t.Errorf("the client read %d rows, want 30", got)
			}
		})
	}
}

// recordVariable names a directory to write the fixtures to.
const recordVariable = "SCOOT_TEST_SSAS_RECORD"

// Each workload's statement is answered by Adventure Works in the form the
// generator writes. With SCOOT_TEST_SSAS_RECORD set to a directory the replies
// are recorded there, which is how the workloads' fixtures were made.
func TestLiveAWorkloadsStatementIsAnsweredInItsForm(t *testing.T) {
	for _, w := range xmlatest.Workloads {
		t.Run(w.Name, func(t *testing.T) {
			srv := live(t, w.Server)
			if srv.Database == "scoot" {
				t.Skip("the database is not Adventure Works")
			}
			cfg := liveConfig(srv, srv.Database)
			var rec xmlatest.Recorder
			record(&cfg, &rec)
			rows, err := openConfig(t, cfg).Query(context.Background(), w.Statement)
			if err != nil {
				t.Fatalf("Query: %v", err)
			}
			readAll(t, rows)
			reply := rec.Replies()[0]
			if dir := os.Getenv(recordVariable); dir != "" {
				if err := os.WriteFile(dir+"/"+w.Fixture, []byte(reply), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			wantForm(t, formOf(t, w.Fields(), generated(t, w, 1, 1000)), formOf(t, w.Fields(), reply))
		})
	}
}
