// Throwaway spike for issue #335: what excelize does with large and messy
// workbooks. Not part of scoot; never merged.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"strings"
	"sync/atomic"
	"time"

	"github.com/xuri/excelize/v2"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("usage: spike gen-big|read|messy ...")
		os.Exit(2)
	}
	cmd, args := os.Args[1], os.Args[2:]
	var err error
	switch cmd {
	case "gen-big":
		err = genBig(args)
	case "read":
		err = read(args)
	case "messy":
		err = messy(args)
	default:
		err = fmt.Errorf("unknown command %q", cmd)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func genBig(args []string) error {
	fs := flag.NewFlagSet("gen-big", flag.ExitOnError)
	rows := fs.Int("rows", 300000, "data rows")
	cols := fs.Int("cols", 30, "columns")
	uniq := fs.Int("unique-text", 3, "columns of text new on every row")
	out := fs.String("out", "big.xlsx", "output")
	fs.Parse(args)
	start := time.Now()
	err := writeRawBook(*out, rawBook{sheets: []rawSheet{{name: "Data", body: bigBody(*rows, *cols, *uniq, 1)}}})
	if err != nil {
		return err
	}
	fi, _ := os.Stat(*out)
	fmt.Printf("wrote %s: %d rows x %d cols, %.1f MB, in %s\n", *out, *rows, *cols, float64(fi.Size())/1e6, time.Since(start).Round(time.Millisecond))
	return nil
}

// peak samples the Go heap while a read runs.
type peak struct{ heap atomic.Uint64 }

func (p *peak) run(stop <-chan struct{}) {
	var ms runtime.MemStats
	t := time.NewTicker(20 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			runtime.ReadMemStats(&ms)
			if ms.HeapInuse > p.heap.Load() {
				p.heap.Store(ms.HeapInuse)
			}
		}
	}
}

func vmHWM() string {
	f, err := os.Open("/proc/self/status")
	if err != nil {
		return "?"
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		if strings.HasPrefix(s.Text(), "VmHWM:") {
			return strings.TrimSpace(strings.TrimPrefix(s.Text(), "VmHWM:"))
		}
	}
	return "?"
}

func dirSize(dir string) (int64, int) {
	var n int64
	var c int
	filepath.Walk(dir, func(_ string, fi os.FileInfo, err error) error {
		if err == nil && !fi.IsDir() {
			n += fi.Size()
			c++
		}
		return nil
	})
	return n, c
}

func read(args []string) error {
	fs := flag.NewFlagSet("read", flag.ExitOnError)
	mode := fs.String("mode", "iter", "iter | getrows | cellvalue | celltype")
	raw := fs.Bool("raw", false, "RawCellValue")
	xmlLimit := fs.Int64("xml-limit", 0, "UnzipXMLSizeLimit (0 = default 16 MB)")
	sheet := fs.String("sheet", "", "sheet (default first)")
	prof := fs.String("cpuprofile", "", "write a CPU profile")
	fs.Parse(args)
	if *prof != "" {
		pf, _ := os.Create(*prof)
		pprof.StartCPUProfile(pf)
		defer pprof.StopCPUProfile()
	}
	path := fs.Arg(0)
	tmp, _ := os.MkdirTemp("", "excelize-spike-")
	defer os.RemoveAll(tmp)

	stop := make(chan struct{})
	var p peak
	go p.run(stop)
	start := time.Now()
	f, err := excelize.OpenFile(path, excelize.Options{TmpDir: tmp, UnzipXMLSizeLimit: *xmlLimit, RawCellValue: *raw})
	if err != nil {
		return err
	}
	openT := time.Since(start)
	tmpBytes, tmpFiles := dirSize(tmp)
	name := *sheet
	if name == "" {
		name = f.GetSheetList()[0]
	}
	var rowsN, cells int
	var last []string
	switch *mode {
	case "iter":
		rows, err := f.Rows(name)
		if err != nil {
			return err
		}
		for rows.Next() {
			cols, err := rows.Columns()
			if err != nil {
				return err
			}
			rowsN++
			cells += len(cols)
			last = cols
		}
		if err := rows.Error(); err != nil {
			return fmt.Errorf("rows.Error: %w", err)
		}
		if err := rows.Close(); err != nil {
			return err
		}
	case "getrows":
		all, err := f.GetRows(name)
		if err != nil {
			return err
		}
		rowsN = len(all)
		for _, r := range all {
			cells += len(r)
		}
		last = all[len(all)-1]
	case "cellvalue", "celltype":
		// one cell lookup, which parses the whole sheet into memory
		v, err := f.GetCellValue(name, "B2")
		if err != nil {
			return err
		}
		last = []string{v}
		if *mode == "celltype" {
			t, err := f.GetCellType(name, "B2")
			if err != nil {
				return err
			}
			last = append(last, fmt.Sprint(t))
		}
	}
	readT := time.Since(start)
	tmpBytes2, tmpFiles2 := dirSize(tmp)
	if tmpBytes2 > tmpBytes {
		tmpBytes, tmpFiles = tmpBytes2, tmpFiles2
	}
	close(stop)
	if err := f.Close(); err != nil {
		return err
	}
	if len(last) > 6 {
		last = last[:6]
	}
	fmt.Printf("mode=%s raw=%v open=%s total=%s rows=%d cells=%d peakHeapInuse=%.0fMB VmHWM=%s tmp=%.0fMB in %d files last=%q\n",
		*mode, *raw, openT.Round(time.Millisecond), readT.Round(time.Millisecond), rowsN, cells,
		float64(p.heap.Load())/1e6, vmHWM(), float64(tmpBytes)/1e6, tmpFiles, last)
	return nil
}
