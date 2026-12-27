// PROTOTYPE for issue #381. Throwaway code, not product code.
//
// wbr drives the prototype reader:
//
//	wbr dump [-password P] [-xml] FILE     every fact the reader gives, one line each, for compare.py
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"scoot-prototype/workbookreader/ooxmlcrypt"
	"scoot-prototype/workbookreader/xlsx"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: wbr dump|bench|cat ...")
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "dump":
		err = dump(os.Args[2:])
	case "bench":
		err = bench(os.Args[2:])
	case "convert":
		err = convert(os.Args[2:])
	default:
		err = fmt.Errorf("no command %q", os.Args[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// js writes s as Python's json.dumps writes a string, so that the reader's
// dump and the arbiter's can be compared byte for byte.
func js(b []byte, s []byte) []byte {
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
		case r < 0x20 || (r > 0x7e && r < 0x10000):
			if r == 0x7f {
				b = append(b, 0x7f)
				continue
			}
			b = append(b, fmt.Sprintf(`\u%04x`, r)...)
		case r >= 0x10000:
			r -= 0x10000
			b = append(b, fmt.Sprintf(`\u%04x\u%04x`, 0xd800+(r>>10), 0xdc00+(r&0x3ff))...)
		default:
			b = append(b, byte(r))
		}
	}
	return append(b, '"')
}

func dump(args []string) error {
	fs := flag.NewFlagSet("dump", flag.ExitOnError)
	pw := fs.String("password", "", "")
	viaXML := fs.Bool("xml", false, "read through encoding/xml")
	fs.Parse(args)
	out := bufio.NewWriterSize(os.Stdout, 1<<20)
	defer out.Flush()
	var line []byte
	put := func() { line = append(line, '\n'); out.Write(line); line = line[:0] }
	b, err := xlsx.Open(fs.Arg(0), xlsx.Options{Password: *pw, Decrypt: ooxmlcrypt.Decrypt, ViaXML: *viaXML})
	if err != nil {
		line = js(append(line, "X\t"...), []byte(err.Error()))
		put()
		return nil
	}
	defer b.Close()
	sys := "1900"
	if b.Date1904 {
		sys = "1904"
	}
	fmt.Fprintf(out, "B\t%s\n", sys)
	for i, s := range b.Sheets {
		line = fmt.Appendf(line, "S\t%d\t", i)
		line = js(line, []byte(s.Name))
		line = fmt.Appendf(line, "\t%s\t%s", s.State, s.Kind)
		put()
	}
	for _, n := range b.Names {
		line = js(append(line, "N\t"...), []byte(n.Name))
		line = fmt.Appendf(line, "\t%d\t%t\t", n.Sheet, n.Hidden)
		line = js(line, []byte(n.Refers))
		put()
	}
	for i, s := range b.Sheets {
		ts := s.Tables
		sort.Slice(ts, func(a, b int) bool { return ts[a].Name < ts[b].Name })
		for _, t := range ts {
			line = fmt.Appendf(line, "T\t%d\t", i)
			line = js(line, []byte(t.Name))
			line = append(line, '\t')
			line = js(line, []byte(t.DisplayName))
			line = fmt.Appendf(line, "\t%s\t%d\t%d", t.Ref, t.HeaderRows, t.TotalsRows)
			for _, c := range t.Columns {
				line = js(append(line, '\t'), []byte(c))
			}
			put()
		}
	}
	for i, s := range b.Sheets {
		if s.Kind != xlsx.Worksheet {
			continue
		}
		lay, err := b.ReadSheet(i, func(r *xlsx.Row) error {
			if r.Hidden {
				fmt.Fprintf(out, "R\t%d\t%d\n", i, r.N)
			}
			for _, c := range r.Cells {
				line = append(line, "C\t"...)
				line = strconv.AppendInt(line, int64(i), 10)
				line = append(line, '\t')
				line = strconv.AppendInt(line, int64(r.N), 10)
				line = append(line, '\t')
				line = strconv.AppendInt(line, int64(c.Col), 10)
				line = append(line, '\t')
				line = append(line, c.Kind.String()...)
				line = append(line, '\t')
				line = js(line, []byte(b.Format(c.Style)))
				line = append(line, '\t')
				line = js(line, c.Raw)
				put()
			}
			return nil
		})
		if err != nil {
			line = fmt.Appendf(line, "E\t%d\t", i)
			line = js(line, []byte(err.Error()))
			put()
			continue
		}
		for _, h := range lay.HiddenCols {
			fmt.Fprintf(out, "HC\t%d\t%d\t%d\n", i, h[0], h[1])
		}
		for _, m := range lay.Merges {
			fmt.Fprintf(out, "M\t%d\t%d\t%d\t%d\t%d\n", i, m.Row1, m.Col1, m.Row2, m.Col2)
		}
	}
	return nil
}

// bench reads a workbook as a pipeline would and says what it cost.
func bench(args []string) error {
	fs := flag.NewFlagSet("bench", flag.ExitOnError)
	pw := fs.String("password", "", "")
	viaXML := fs.Bool("xml", false, "read through encoding/xml")
	std := fs.Bool("std", false, "Go's own inflate")
	verify := fs.Bool("verify", false, "check every part's checksum before a row is read")
	layout := fs.Bool("layout", false, "pass over each sheet once more first, for its merged cells")
	sheet := fs.Int("sheet", -1, "one sheet only, from 0")
	fs.Parse(args)
	t0 := time.Now()
	b, err := xlsx.Open(fs.Arg(0), xlsx.Options{Password: *pw, Decrypt: ooxmlcrypt.Decrypt, ViaXML: *viaXML, StdInflate: *std})
	if err != nil {
		return err
	}
	defer b.Close()
	tOpen := time.Since(t0)
	var tVerify, tLayout time.Duration
	if *verify {
		t := time.Now()
		if err := b.Verify(); err != nil {
			return err
		}
		tVerify = time.Since(t)
	}
	var cells, bytes int64
	var rows int64
	t1 := time.Now()
	for i, s := range b.Sheets {
		if s.Kind != xlsx.Worksheet || (*sheet >= 0 && i != *sheet) {
			continue
		}
		var ahead *xlsx.Layout
		if *layout {
			t := time.Now()
			var err error
			if ahead, err = b.ReadSheet(i, nil); err != nil {
				return err
			}
			tLayout += time.Since(t)
		}
		full, err := b.ReadSheet(i, func(r *xlsx.Row) error {
			rows++
			cells += int64(len(r.Cells))
			for _, c := range r.Cells {
				bytes += int64(len(c.Raw))
			}
			return nil
		})
		if err != nil {
			return err
		}
		if ahead != nil {
			if err := b.CheckLayout(i, ahead, full); err != nil {
				return err
			}
		}
	}
	tRead := time.Since(t1) - tLayout
	total := time.Since(t0)
	fmt.Printf("open %.2fs verify %.2fs layout %.2fs cells %.2fs total %.2fs | %d rows %d cells %d value bytes | %.2f M cells/s overall | peak %d MB\n",
		tOpen.Seconds(), tVerify.Seconds(), tLayout.Seconds(), tRead.Seconds(), total.Seconds(), rows, cells, bytes, float64(cells)/total.Seconds()/1e6, peakMB())
	return nil
}

func peakMB() int {
	b, _ := os.ReadFile("/proc/self/status")
	for _, l := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(l, "VmHWM:") {
			f := strings.Fields(l)
			n, _ := strconv.Atoi(f[1])
			return n >> 10
		}
	}
	return 0
}
