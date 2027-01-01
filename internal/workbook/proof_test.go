package workbook

// proof_test.go: the proof ADR 0027 asks of the pull-request suite beside
// the fault workbooks: the limits, a workbook cut at every byte, and a
// workbook changed at random, each read by the tokenizer and through
// encoding/xml.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math/rand"
	"reflect"
	"strings"
	"testing"
)

func TestAWorkbookOverALimitIsRefusedWithTheLimitAndTheSizeFound(t *testing.T) {
	p := base()
	data := pack(t, p, packing{})
	sheetSize, stringsSize := len(p[sheet1]), len(p[sst])
	for _, c := range []struct {
		name string
		lim  Limits
		want string
	}{
		{"the sheet", Limits{Sheet: 100},
			fmt.Sprintf(`%s: the sheet would unpack to %d bytes, over the limit of 100`, inSheet[:len(inSheet)-2], sheetSize)},
		{"the shared strings", Limits{SharedStrings: 100},
			fmt.Sprintf(`%s: the shared strings would unpack to %d bytes, over the limit of 100`, inStrings[:len(inStrings)-2], stringsSize)},
	} {
		_, err := both(t, madeUp, data, c.lim)
		if err == nil || err.Error() != c.want || !errors.Is(err, ErrOverLimit) {
			t.Errorf("%s over its limit failed with\n  %v\nwant\n  %s", c.name, err, c.want)
		}
	}
	if _, err := both(t, madeUp, data, Limits{Sheet: uint64(sheetSize), SharedStrings: uint64(stringsSize)}); err != nil {
		t.Errorf("a workbook at its limits did not read: %v", err)
	}
}

// 64 MB of spaces makes a workbook of a few kilobytes: the size of the file
// says nothing, and the size the zip declares for the part does.
func TestAWorkbookThatUnpacksFarPastItsSizeIsRefusedByWhatItUnpacksTo(t *testing.T) {
	big := base()
	rep(sheet1, "<sheetData>", "<sheetData>"+strings.Repeat(" ", 64<<20))(big)
	data := pack(t, big, packing{})
	if len(data) > 1<<20 {
		t.Fatalf("the fixture is %d bytes, which is no small file", len(data))
	}
	_, err := both(t, madeUp, data, Limits{Sheet: 32 << 20})
	if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("the sheet would unpack to %d bytes, over the limit of %d", len(big[sheet1]), 32<<20)) {
		t.Errorf("failed with %v", err)
	}
}

func TestTheLimitsAreWellAboveTheDesignSize(t *testing.T) {
	// The design size is a workbook of about 100 MB (spec section 1), whose
	// one sheet of 400,000 rows by 30 columns unpacks to about 0.5 GB.
	const designSheet = 512 << 20
	if DefaultLimits.Sheet < 4*designSheet || DefaultLimits.SharedStrings < 2*designSheet {
		t.Errorf("the limits are %+v, which is not well above a sheet of %d bytes", DefaultLimits, designSheet)
	}
}

// A part that lies about its size in the zip's directory is not read to the
// size it gives: it fails where the lie is found.
func TestAPartThatUnpacksToAnotherSizeThanTheZipDeclaresFails(t *testing.T) {
	for _, c := range []struct {
		name  string
		delta int
		want  string
	}{
		{"more", -10, "the part unpacks to more than the"},
		{"less", +10, "bytes, where the zip declares"},
	} {
		data := pack(t, base(), packing{resize: sheet1, by: c.delta})
		_, err := both(t, madeUp, data, Limits{})
		if err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), `sheet "Stock" (part xl/worksheets/sheet1.xml)`) {
			t.Errorf("a part that unpacks to %s failed with %v, which does not say %q", c.name, err, c.want)
		}
	}
}

// The sheet's XML and the shared strings' are cut at every byte, with the
// zip itself left whole and its checksum right, as a writer that stopped
// would leave it. Every cut must fail; none may give fewer rows and no
// failure.
func TestASheetOrSharedStringsCutAtEveryByteFailsEveryTime(t *testing.T) {
	cuts := 0
	for _, part := range []string{sheet1, sst} {
		whole := base()[part]
		for n := 0; n < len(whole); n++ {
			p := base()
			p[part] = whole[:n]
			data := pack(t, p, packing{store: true})
			for name, how := range map[string]reading{"the tokenizer": tokenizer{}, "encoding/xml": viaXML{}} {
				got, err := read(madeUp, data, how, Limits{})
				if err == nil {
					t.Fatalf("%s cut at byte %d of %d was read by %s without failing: %s", part, n, len(whole), name, got)
				}
				if !strings.Contains(err.Error(), "part "+part) {
					t.Fatalf("%s cut at byte %d of %d failed by %s without naming the part: %v", part, n, len(whole), name, err)
				}
			}
			cuts++
		}
	}
	t.Logf("%d cuts, each read by the tokenizer and through encoding/xml: every one failed", cuts)
}

// The layout read ahead of the rows steps over the cells, and must fail on
// a cut sheet as the full pass does.
func TestTheLayoutReadAheadOfASheetCutAtEveryByteFailsEveryTime(t *testing.T) {
	whole := base()[sheet1]
	for n := 0; n < len(whole); n++ {
		p := base()
		p[sheet1] = whole[:n]
		data := pack(t, p, packing{store: true})
		b, err := Read(madeUp, bytes.NewReader(data), int64(len(data)), Options{})
		if err != nil {
			t.Fatal(err)
		}
		if lay, err := b.Layout(context.Background(), 0); err == nil {
			t.Fatalf("the sheet cut at byte %d of %d gave a layout without failing: %+v", n, len(whole), lay)
		}
	}
}

// The data file itself is cut at every byte, as a copy still under way
// would look.
func TestAWorkbookCutAtEveryByteFailsEveryTime(t *testing.T) {
	whole := pack(t, base(), packing{})
	for n := 0; n < len(whole); n++ {
		for name, how := range map[string]reading{"the tokenizer": tokenizer{}, "encoding/xml": viaXML{}} {
			if got, err := read(madeUp, whole[:n], how, Limits{}); err == nil {
				t.Fatalf("the workbook cut at byte %d of %d was read by %s without failing: %s", n, len(whole), name, got)
			}
		}
	}
	t.Logf("%d cuts of the data file, each read both ways: every one failed", len(whole))
}

// One or two bytes of the sheet or of the shared strings are changed at
// random, with the checksum made right again. The two readings must never
// give different cells. Where one refuses and the other reads, that is
// counted and not failed: the tokenizer checks the XML it reads and no more
// (ADR 0027), so it may read what encoding/xml refuses over an element it
// has no use for.
func TestAWorkbookChangedAtRandomNeverReadsTwoWays(t *testing.T) {
	rng := rand.New(rand.NewSource(413))
	n := 4000
	if testing.Short() {
		n = 400
	}
	var refused, same, tokenizerAlone, xmlAlone int
	var samples []string
	for i := range n {
		p := base()
		part := sheet1
		if i%3 == 0 {
			part = sst
		}
		p[part] = string(change(rng, []byte(p[part])))
		data := pack(t, p, packing{store: true})
		d1, e1 := read(madeUp, data, tokenizer{}, Limits{})
		d2, e2 := read(madeUp, data, viaXML{}, Limits{})
		switch {
		case e1 != nil && e2 != nil:
			refused++
		case e1 == nil && e2 == nil:
			same++
			if d1 != d2 {
				t.Fatalf("change %d of %s: different cells\n tokenizer:    %s\n encoding/xml: %s\n%s", i, part, d1, d2, p[part])
			}
		case e1 == nil:
			tokenizerAlone++
			if len(samples) < 8 {
				samples = append(samples, fmt.Sprintf("encoding/xml alone refused: %v", e2))
			}
		default:
			xmlAlone++
			if len(samples) < 8 {
				samples = append(samples, fmt.Sprintf("the tokenizer alone refused: %v", e1))
			}
		}
	}
	t.Logf("%d random changes: %d refused by both, %d read the same by both, %d read by the tokenizer alone, %d read by encoding/xml alone",
		n, refused, same, tokenizerAlone, xmlAlone)
	for _, s := range samples {
		t.Log("  ", s)
	}
	if same == 0 || refused == 0 {
		t.Errorf("the changes were all read or all refused, which tests nothing")
	}
}

// change makes one or two random changes to b.
func change(rng *rand.Rand, b []byte) []byte {
	for range 1 + rng.Intn(2) {
		at := rng.Intn(len(b))
		switch rng.Intn(4) {
		case 0:
			b[at] = byte(rng.Intn(256))
		case 1:
			b[at] = `<>/"= &;`[rng.Intn(8)]
		case 2:
			b = append(b[:at], b[at+1:]...)
		case 3:
			b = append(b[:at], append([]byte{b[rng.Intn(len(b))]}, b[at:]...)...)
		}
	}
	return b
}

// Merged cells stand after the rows in a sheet's part. A read that needs
// them first takes the layout ahead, and the pass over the rows then fails
// if it finds other merges (spec section 11).
func TestTheLayoutReadAheadIsWhatThePassOverTheRowsFinds(t *testing.T) {
	data := pack(t, base(), packing{})
	b, err := Read(madeUp, bytes.NewReader(data), int64(len(data)), Options{})
	if err != nil {
		t.Fatal(err)
	}
	ahead, err := b.Layout(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	want := &Layout{HiddenColumns: []Columns{{2, 2}}, Merged: []Range{{5, 1, 6, 2}}}
	if !reflect.DeepEqual(ahead, want) {
		t.Errorf("the layout read ahead is %+v, want %+v", ahead, want)
	}
	full, err := b.Rows(context.Background(), 0, func(*Row) error { return nil })
	if err != nil {
		t.Fatalf("the pass over the rows after the layout: %v", err)
	}
	if !reflect.DeepEqual(full, want) {
		t.Errorf("the layout the pass over the rows found is %+v, want %+v", full, want)
	}
}

// The layout read ahead steps over the cells without reading them, so a
// comment that holds the cells' end tag stops it early. Here that hides a
// merged cell from it or shows it one that is not there, and the pass over
// the rows fails.
func TestThePassOverTheRowsFailsWhereItFindsOtherMergesThanTheLayoutReadAhead(t *testing.T) {
	p := base()
	rep(sheet1, `<row r="2">`, `<!-- </sheetData><mergeCells><mergeCell ref="A1:C1"/></mergeCells><sheetData> --><row r="2">`)(p)
	data := pack(t, p, packing{})
	b, err := Read(madeUp, bytes.NewReader(data), int64(len(data)), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.Layout(context.Background(), 0); err != nil {
		// Refusing the sheet outright is as good as failing later.
		return
	}
	_, err = b.Rows(context.Background(), 0, func(*Row) error { return nil })
	want := inSheet[:len(inSheet)-2] + ": the merged cells and hidden columns read ahead of the rows are not those found after them"
	if err == nil || err.Error() != want {
		t.Errorf("failed with\n  %v\nwant\n  %s", err, want)
	}
}

// A cell's text may hold the words of the cells' end tag: only a tag ends
// the cells.
func TestTheLayoutReadAheadIsNotStoppedByACellsText(t *testing.T) {
	p := base()
	rep(sheet1, `<is><t>Qty</t></is>`, `<is><t>see sheetData> and /sheetData> and :sheetData></t></is>`)(p)
	data := pack(t, p, packing{})
	b, err := Read(madeUp, bytes.NewReader(data), int64(len(data)), Options{})
	if err != nil {
		t.Fatal(err)
	}
	lay, err := b.Layout(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if want := (&Layout{HiddenColumns: []Columns{{2, 2}}, Merged: []Range{{5, 1, 6, 2}}}); !reflect.DeepEqual(lay, want) {
		t.Errorf("the layout read ahead is %+v, want %+v", lay, want)
	}
	if _, err := b.Rows(context.Background(), 0, func(*Row) error { return nil }); err != nil {
		t.Errorf("the pass over the rows after it: %v", err)
	}
}

// A sheet far longer than the tokenizer's window, with a prefix on every
// element, is stepped over whole.
func TestTheLayoutReadAheadStepsOverASheetLongerThanTheWindow(t *testing.T) {
	var sb strings.Builder
	sb.WriteString(head + `<x:worksheet xmlns:x="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><x:sheetData>`)
	for r := 1; r <= 40000; r++ {
		fmt.Fprintf(&sb, `<x:row r="%d"><x:c r="A%d"><x:v>%d</x:v></x:c><x:c r="B%d" t="inlineStr"><x:is><x:t>bin %d</x:t></x:is></x:c></x:row>`, r, r, r, r, r)
	}
	sb.WriteString(`</x:sheetData><x:mergeCells><x:mergeCell ref="A40001:B40002"/></x:mergeCells></x:worksheet>`)
	p := base()
	p[sheet1] = sb.String()
	data := pack(t, p, packing{})
	for name, how := range map[string]reading{"the tokenizer": tokenizer{}, "encoding/xml": viaXML{}} {
		b, err := readThrough(madeUp, bytes.NewReader(data), int64(len(data)), Options{}, how)
		if err != nil {
			t.Fatal(err)
		}
		lay, err := b.Layout(context.Background(), 0)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if want := (&Layout{Merged: []Range{{40001, 1, 40002, 2}}}); !reflect.DeepEqual(lay, want) {
			t.Errorf("%s: the layout read ahead is %+v, want %+v", name, lay, want)
		}
		rows, last := 0, ""
		if _, err := b.Rows(context.Background(), 0, func(r *Row) error {
			rows++
			last = string(r.Cells[1].Raw)
			return nil
		}); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if rows != 40000 || last != "bin 40000" {
			t.Errorf("%s: read %d rows, the last holding %q", name, rows, last)
		}
	}
}
