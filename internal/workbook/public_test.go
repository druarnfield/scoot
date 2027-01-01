package workbook

// public_test.go: the reader's half of the proof ADR 0027 asks for outside
// the pull-request suite. The public workbooks of proof/files.tsv are
// fetched against their checksums into a folder outside the repo and are
// never committed; this test writes what the reader makes of each, and
// proof/compare.py holds that to a parser that shares no code with any Go
// reader. scripts/workbook-proof.sh runs the three steps.

import (
	"bufio"
	"context"
	"crypto/sha256"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// dumpKinds are a cell's kind and a sheet's as the two dumps write them.
var (
	dumpKinds  = [...]string{"blank", "number", "text", "boolean", "error", "isodate", "formula"}
	dumpSheets = [...]string{"worksheet", "chartsheet", "dialogsheet", "macrosheet", "other"}
)

// jsonText writes s as Python's json.dumps writes a string, so that the
// reader's dump and the arbiter's can be compared byte for byte.
func jsonText(b []byte, s []byte) []byte {
	b = append(b, '"')
	for _, r := range string(s) {
		switch {
		case r == '"':
			b = append(b, `\"`...)
		case r == '\\':
			b = append(b, `\\`...)
		case r == '\n':
			b = append(b, `\n`...)
		case r == '\r':
			b = append(b, `\r`...)
		case r == '\t':
			b = append(b, `\t`...)
		case r == '\b':
			b = append(b, `\b`...)
		case r == '\f':
			b = append(b, `\f`...)
		case r >= 0x10000:
			r -= 0x10000
			b = fmt.Appendf(b, `\u%04x\u%04x`, 0xd800+(r>>10), 0xdc00+(r&0x3ff))
		case r < 0x20 || r > 0x7f:
			b = fmt.Appendf(b, `\u%04x`, r)
		default:
			b = append(b, byte(r))
		}
	}
	return append(b, '"')
}

// dump writes every fact the reader gives of a workbook, one to a line, in
// the form proof/arbiter.py writes. Why a workbook or a sheet was refused
// goes to the dump and not to same, which is what two readings are held to
// agree on.
func dump(file string, how reading, out io.Writer, same hash.Hash) (cells int, err error) {
	w := bufio.NewWriterSize(io.MultiWriter(out, same), 1<<20)
	refused := func(line string, why error) error {
		if _, err := w.WriteString(line); err != nil {
			return err
		}
		if err := w.Flush(); err != nil {
			return err
		}
		_, err := fmt.Fprintf(out, "\t%s\n", jsonText(nil, []byte(why.Error())))
		same.Write([]byte{'\n'})
		return err
	}
	f, err := os.Open(file)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return 0, err
	}
	// The arbiter refuses an encrypted workbook, for Python's own library
	// has no AES, and so does this dump, even of one that opens under
	// Excel's fixed password: an encrypted workbook's proof is the hash it
	// decrypts to (encrypted_public_test.go).
	if compound, _ := sniff(f, st.Size()); compound {
		return 0, refused("X", ErrEncrypted)
	}
	b, err := readThrough(filepath.Base(file), f, st.Size(), Options{}, how)
	if err != nil {
		return 0, refused("X", err)
	}
	var line []byte
	put := func() {
		line = append(line, '\n')
		_, _ = w.Write(line) // a failed write is kept by w and given by its Flush
		line = line[:0]
	}
	system := "1900"
	if b.Date1904 {
		system = "1904"
	}
	fmt.Fprintf(w, "B\t%s\n", system)
	for i, s := range b.Sheets {
		line = jsonText(fmt.Appendf(line, "S\t%d\t", i), []byte(s.Name))
		line = fmt.Appendf(line, "\t%s\t%s", s.State, dumpSheets[s.Kind])
		put()
	}
	for _, n := range b.Names {
		line = jsonText(append(line, "N\t"...), []byte(n.Name))
		line = jsonText(fmt.Appendf(line, "\t%d\t%t\t", n.Sheet, n.Hidden), []byte(n.Refers))
		put()
	}
	for i, s := range b.Sheets {
		for _, t := range s.Tables {
			line = jsonText(fmt.Appendf(line, "T\t%d\t", i), []byte(t.Name))
			line = jsonText(append(line, '\t'), []byte(t.DisplayName))
			line = fmt.Appendf(line, "\t%d\t%d\t%d\t%d\t%d\t%d", t.Ref.Row1, t.Ref.Col1, t.Ref.Row2, t.Ref.Col2, t.HeaderRows, t.TotalsRows)
			for _, c := range t.Columns {
				line = jsonText(append(line, '\t'), []byte(c))
			}
			put()
		}
	}
	for i, s := range b.Sheets {
		if s.Kind != SheetOfCells {
			continue
		}
		lay, err := b.Rows(context.Background(), i, func(r *Row) error {
			if r.Hidden {
				fmt.Fprintf(w, "R\t%d\t%d\n", i, r.N)
			}
			for _, c := range r.Cells {
				cells++
				line = append(line, "C\t"...)
				line = strconv.AppendInt(line, int64(i), 10)
				line = append(line, '\t')
				line = strconv.AppendInt(line, int64(r.N), 10)
				line = append(line, '\t')
				line = strconv.AppendInt(line, int64(c.Col), 10)
				line = append(line, '\t')
				line = append(line, dumpKinds[c.Kind]...)
				line = append(line, '\t')
				line = strconv.AppendInt(line, int64(c.Format.ID), 10)
				line = jsonText(append(line, '\t'), []byte(c.Format.Code))
				line = jsonText(append(line, '\t'), c.Raw)
				put()
			}
			return nil
		})
		if err != nil {
			if err := refused(fmt.Sprintf("E\t%d", i), err); err != nil {
				return cells, err
			}
			continue
		}
		for _, h := range lay.HiddenColumns {
			fmt.Fprintf(w, "HC\t%d\t%d\t%d\n", i, h.First, h.Last)
		}
		for _, m := range lay.Merged {
			fmt.Fprintf(w, "M\t%d\t%d\t%d\t%d\t%d\n", i, m.Row1, m.Col1, m.Row2, m.Col2)
		}
	}
	return cells, w.Flush()
}

// The made-up workbook is dumped as the arbiter's lines are written, so
// that the form of the dump is held by a test that always runs.
func TestTheDumpOfAWorkbookIsOneLineForEachFact(t *testing.T) {
	file := filepath.Join(t.TempDir(), madeUp)
	if err := os.WriteFile(file, pack(t, ledger(), packing{}), 0o600); err != nil {
		t.Fatal(err)
	}
	var got strings.Builder
	cells, err := dump(file, tokenizer{}, &got, sha256.New())
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Join([]string{
		"B\t1904",
		"S\t0\t\"Stock\"\tvisible\tworksheet",
		"S\t1\t\"Old stock\"\thidden\tworksheet",
		"S\t2\t\"Workings\"\tveryHidden\tworksheet",
		"S\t3\t\"Trend\"\tvisible\tchartsheet",
		"S\t4\t\"Macro1\"\tvisible\tmacrosheet",
		"N\t\"Reorder\"\t-1\tfalse\t\"Stock!$B$2:$B$3\"",
		"N\t\"_xlnm.Print_Area\"\t1\ttrue\t\"'Old stock'!$A$1:$C$9\"",
		"T\t0\t\"Table_Bins\"\t\"Bins\"\t1\t5\t4\t5\t0\t0\t\"Bin\"",
		"T\t0\t\"Table_Stock\"\t\"StockList\"\t1\t1\t3\t3\t1\t1\t\"Item\"\t\"Qty\\non hand\"\t\"Counted\"",
		"C\t0\t1\t1\ttext\t0\t\"General\"\t\"Item\"",
		"C\t0\t1\t2\ttext\t0\t\"General\"\t\"Qty\"",
		"C\t0\t2\t1\ttext\t0\t\"General\"\t\"Bolt\"",
		"C\t0\t2\t2\tnumber\t2\t\"0.00\"\t\"12.5\"",
		"C\t0\t2\t3\tnumber\t164\t\"dd/mm/yyyy\"\t\"46383\"",
		"R\t0\t3",
		"C\t0\t3\t1\ttext\t0\t\"General\"\t\"Nut\"",
		"C\t0\t3\t2\tboolean\t0\t\"General\"\t\"1\"",
		"C\t0\t3\t3\terror\t0\t\"General\"\t\"#N/A\"",
		"C\t0\t3\t4\tformula\t0\t\"General\"\t\"\"",
		"C\t0\t3\t5\ttext\t0\t\"General\"\t\"\"",
		"HC\t0\t2\t2",
		"M\t0\t5\t1\t6\t2",
		"",
	}, "\n")
	if got.String() != want || cells != 10 {
		t.Errorf("%d cells, dumped as\n%s\nwant\n%s", cells, got.String(), want)
	}
}

// SCOOT_WORKBOOKS is the folder of the fetched workbooks and
// SCOOT_WORKBOOK_DUMPS where the reader's dump of each goes. Without them
// the test does not run: it needs files that are never in the repo.
func TestThePublicWorkbooksReadTheSameByTheTokenizerAndThroughEncodingXML(t *testing.T) {
	files, dumps := os.Getenv("SCOOT_WORKBOOKS"), os.Getenv("SCOOT_WORKBOOK_DUMPS")
	if files == "" || dumps == "" {
		t.Skip("SCOOT_WORKBOOKS and SCOOT_WORKBOOK_DUMPS are not set: run scripts/workbook-proof.sh")
	}
	books, cells := 0, 0
	err := filepath.WalkDir(files, func(file string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if end := strings.ToLower(filepath.Ext(file)); end != ".xlsx" && end != ".xlsm" {
			return nil
		}
		rel, err := filepath.Rel(files, file)
		if err != nil {
			return err
		}
		to := filepath.Join(dumps, rel+".dump")
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		out, err := os.Create(to)
		if err != nil {
			return err
		}
		defer out.Close()
		tok, xml := sha256.New(), sha256.New()
		n, err := dump(file, tokenizer{}, out, tok)
		if err != nil {
			return fmt.Errorf("%s: %w", rel, err)
		}
		if _, err := dump(file, viaXML{}, io.Discard, xml); err != nil {
			return fmt.Errorf("%s through encoding/xml: %w", rel, err)
		}
		if string(tok.Sum(nil)) != string(xml.Sum(nil)) {
			t.Errorf("%s: the tokenizer and encoding/xml read it differently", rel)
		}
		books++
		cells += n
		return out.Close()
	})
	if err != nil {
		t.Fatal(err)
	}
	if books == 0 {
		t.Fatalf("no workbook under %s: nothing was read", files)
	}
	t.Logf("%d workbooks, %d cells, each read by the tokenizer and through encoding/xml", books, cells)
}
