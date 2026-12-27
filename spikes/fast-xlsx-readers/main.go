// Throwaway spike for issue #379: what are the techniques of the fastest
// spreadsheet readers worth to a rough reader in Go? Not part of scoot; never
// merged. own.go, tok.go and rawxlsx.go are copied from
// spikes/xlsx-reader-speed on branch research/xlsx-reader-speed.
package main

import (
	"archive/zip"
	"flag"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"runtime/pprof"
	"strconv"
	"strings"
	"syscall"
	"time"

	kflate "github.com/klauspost/compress/flate"
)

var sheetName = "Data"

type emit func(row, col int, v string)

func die(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("usage: spike gen|read|inflate|float ...")
		os.Exit(2)
	}
	fs := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
	rows := fs.Int("rows", 1000, "")
	cols := fs.Int("cols", 30, "")
	uniq := fs.Int("unique-text", 3, "")
	out := fs.String("out", "out.xlsx", "")
	how := fs.String("how", "tok", "tok | win, then any of +kp +ahead +sst +parse +w4 (blocks of rows on 4 goroutines)")
	prof := fs.String("prof", "", "write a CPU profile")
	hash := fs.Bool("hash", false, "hash every cell, to compare readers")
	fs.StringVar(&sheetName, "sheet", "Data", "")
	fs.Parse(os.Args[2:])
	switch os.Args[1] {
	case "gen":
		die(writeRawBook(*out, rawBook{sheets: []rawSheet{{name: "Data", body: bigBody(*rows, *cols, *uniq, 1)}}}))
	case "inflate":
		inflate(fs.Arg(0))
	case "float":
		float()
	case "read":
		if *prof != "" {
			f, err := os.Create(*prof)
			die(err)
			die(pprof.StartCPUProfile(f))
			defer pprof.StopCPUProfile()
		}
		read(fs.Arg(0), *how, *hash)
	}
}

func read(p, how string, hash bool) {
	o := opts{kp: strings.Contains(how, "+kp"), ahead: strings.Contains(how, "+ahead"),
		sstPar: strings.Contains(how, "+sst"), parse: strings.Contains(how, "+parse")}
	if _, a, ok := strings.Cut(how, "+w"); ok {
		o.workers = int(a[0] - '0')
	}
	var cells, n int64
	var sum uint64
	start := time.Now()
	var err error
	h := func(row, col int, c uint32) { sum += uint64(c)*31 + uint64(row)*1000003 + uint64(col)*7919*uint64(c|1) }
	if strings.HasPrefix(how, "tok") {
		err = readOwnTok(p, "", func(row, col int, v string) {
			cells++
			n += int64(len(v))
			if hash {
				h(row, col, crc32.ChecksumIEEE([]byte(v)))
			}
		})
	} else {
		err = readFast(p, o, func(row, col int, v []byte) {
			cells++
			n += int64(len(v))
			if hash {
				h(row, col, crc32.ChecksumIEEE(v))
			}
		})
	}
	el := time.Since(start)
	var ru syscall.Rusage
	syscall.Getrusage(syscall.RUSAGE_SELF, &ru)
	cpu := time.Duration(ru.Utime.Nano() + ru.Stime.Nano())
	hs := ""
	if hash {
		hs = fmt.Sprintf(" hash %x", sum)
	}
	fmt.Printf("%-24s %6.2f s  cpu %6.2f s  %5.2f M cells/s  peak %4d MB  %d cells %d bytes%s\n",
		how, el.Seconds(), cpu.Seconds(), float64(cells)/el.Seconds()/1e6, ru.Maxrss/1024, cells, n, hs)
	die(err)
}

func inflate(p string) {
	for _, kp := range []bool{false, true, false, true} {
		z, err := zip.OpenReader(p)
		die(err)
		if kp {
			z.RegisterDecompressor(zip.Deflate, func(r io.Reader) io.ReadCloser { return kflate.NewReader(r) })
		}
		for _, f := range z.File {
			if f.UncompressedSize64 < 5<<20 {
				continue
			}
			rc, err := f.Open()
			die(err)
			start := time.Now()
			n, err := io.CopyBuffer(struct{ io.Writer }{io.Discard}, rc, make([]byte, 256<<10))
			die(err)
			el := time.Since(start).Seconds()
			fmt.Printf("klauspost=%-5v %-28s %4d MB from %3d MB in %5.2f s, %4.0f MB/s\n", kp, f.Name, n>>20, f.CompressedSize64>>20, el, float64(n)/el/1e6)
		}
		z.Close()
	}
}

func float() {
	for _, v := range []string{"17", "45292", "1234.56", "98765.4321", "0.1", "106.82999999999998", "45292.604166666664"} {
		const n = 10_000_000
		start := time.Now()
		for range n {
			f, _ := strconv.ParseFloat(v, 64)
			sink += f
		}
		a := time.Since(start)
		start = time.Now()
		var ok bool
		for range n {
			var f float64
			f, ok = shortFloat([]byte(v))
			sink += f
		}
		fmt.Printf("%-20s strconv.ParseFloat %5.1f ns, shortFloat %5.1f ns (took it: %v)\n", v, float64(a.Nanoseconds())/n, float64(time.Since(start).Nanoseconds())/n, ok)
	}
}
