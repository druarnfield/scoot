// Throwaway spike for issue #349: how fast do excelize, thedatashed/xlsxreader,
// tealeg/xlsx and a rough reader of scoot's own read the cells of a workbook?
// Not part of scoot; never merged. The readers of scoot's own (own.go,
// tok.go) are measurement aids, not product code.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("usage: spike gen|read ...")
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "gen":
		err = gen(os.Args[2:])
	case "read":
		err = read(os.Args[2:])
	default:
		err = fmt.Errorf("unknown command %q", os.Args[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func gen(args []string) error {
	fs := flag.NewFlagSet("gen", flag.ExitOnError)
	rows := fs.Int("rows", 1000, "data rows")
	cols := fs.Int("cols", 30, "columns")
	uniq := fs.Int("unique-text", 3, "columns of text new on every row")
	out := fs.String("out", "out.xlsx", "output")
	fs.Parse(args)
	start := time.Now()
	if err := writeRawBook(*out, rawBook{sheets: []rawSheet{{name: "Data", body: bigBody(*rows, *cols, *uniq, 1)}}}); err != nil {
		return err
	}
	fi, _ := os.Stat(*out)
	fmt.Printf("wrote %s: %d rows x %d cols, %.1f MB, in %s\n", *out, *rows, *cols, float64(fi.Size())/1e6, time.Since(start).Round(time.Millisecond))
	return nil
}

// emit is called once for every cell that holds a value. row and col are
// 1-based. A reader that has no value for a cell does not call it.
type emit func(row, col int, v string)

type reader func(path, tmp string, e emit) error

var readers = map[string]reader{
	"excelize":             readExcelize,
	"xlsxreader":           readXlsxreader,
	"tealeg":               readTealeg,
	"own-xml":              readOwnXML,
	"own-tok":              readOwnTok,
	"excelize-meta":        readExcelizeMeta,
	"excelize-meta-tables": readExcelizeMetaTables,
}

func read(args []string) error {
	fs := flag.NewFlagSet("read", flag.ExitOnError)
	which := fs.String("reader", "excelize", "excelize | xlsxreader | tealeg | own-xml | own-tok")
	dump := fs.String("dump", "", "write every cell to this file, in a canonical form, for comparing readers")
	dateCols := fs.String("date-cols", "2,3", "columns holding date serials; in a dump, every reader but xlsxreader has them converted the way xlsxreader shows them")
	fs.StringVar(&sheetName, "sheet", "Data", "sheet to read")
	fs.Parse(args)
	path := fs.Arg(0)
	r, ok := readers[*which]
	if !ok {
		return fmt.Errorf("no reader %q", *which)
	}
	tmp, err := os.MkdirTemp("", "spike-tmp-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	os.Setenv("TMPDIR", tmp)

	var peakTmp atomic.Int64
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		t := time.NewTicker(50 * time.Millisecond)
		defer t.Stop()
		for {
			if n := dirSize(tmp); n > peakTmp.Load() {
				peakTmp.Store(n)
			}
			select {
			case <-stop:
				return
			case <-t.C:
			}
		}
	}()

	var cells, bytes int64
	maxRow := 0
	var e emit
	var w *bufio.Writer
	if *dump != "" {
		f, err := os.Create(*dump)
		if err != nil {
			return err
		}
		defer f.Close()
		w = bufio.NewWriterSize(f, 1<<20)
		dc := map[int]bool{}
		for _, s := range strings.Split(*dateCols, ",") {
			var n int
			fmt.Sscan(s, &n)
			dc[n] = true
		}
		conv := *which != "xlsxreader"
		e = func(row, col int, v string) {
			cells++
			if row > maxRow {
				maxRow = row
			}
			if conv && row > 1 && dc[col] {
				v = asXlsxreaderDate(v)
			}
			fmt.Fprintf(w, "%d\t%d\t%s\n", row, col, v)
		}
	} else {
		e = func(row, col int, v string) {
			cells++
			bytes += int64(len(v))
			if row > maxRow {
				maxRow = row
			}
		}
	}

	var ru0 syscall.Rusage
	syscall.Getrusage(syscall.RUSAGE_SELF, &ru0)
	start := time.Now()
	err = r(path, tmp, e)
	wall := time.Since(start)
	var ru1 syscall.Rusage
	syscall.Getrusage(syscall.RUSAGE_SELF, &ru1)
	close(stop)
	<-done
	if w != nil {
		w.Flush()
	}
	if err != nil {
		return err
	}
	cpu := tv(ru1.Utime) - tv(ru0.Utime) + tv(ru1.Stime) - tv(ru0.Stime)
	fmt.Printf("reader=%s file=%s rows=%d cells=%d wall=%.2fs cpu=%.2fs cpu%%=%.0f peakRSS=%dMB peakTmp=%dMB leftTmp=%dMB\n",
		*which, filepath.Base(path), maxRow, cells, wall.Seconds(), cpu.Seconds(), 100*cpu.Seconds()/wall.Seconds(),
		vmHWM()/1024, peakTmp.Load()>>20, dirSize(tmp)>>20)
	return nil
}

func tv(t syscall.Timeval) time.Duration {
	return time.Duration(t.Sec)*time.Second + time.Duration(t.Usec)*time.Microsecond
}

func dirSize(dir string) int64 {
	var n int64
	filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if fi, err := d.Info(); err == nil {
				n += fi.Size()
			}
		}
		return nil
	})
	return n
}

// vmHWM is the process's peak resident set, in kB.
func vmHWM() int64 {
	b, _ := os.ReadFile("/proc/self/status")
	for _, l := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(l, "VmHWM:") {
			var n int64
			fmt.Sscan(strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(l, "VmHWM:"), "kB")), &n)
			return n
		}
	}
	return 0
}
