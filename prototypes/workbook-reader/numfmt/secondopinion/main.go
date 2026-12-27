// Command secondopinion compares numfmt with excelize on every number cell of
// the workbooks it is given, and (-ssf) with the tables of Excel's own output
// that the authors of SheetJS SSF recorded. Prototype for issue #381.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"scoot-prototype/workbookreader/numfmt"

	"github.com/xuri/excelize/v2"
)

type sample struct{ Raw, Ours, Theirs, File string }

type tally struct {
	Cells, Agree, Disagree, Refused int
	SpacesOnly                      int `json:",omitempty"` // of Disagree: the same but for spaces
	Narrow                          int `json:",omitempty"` // General cells that a cell shows shorter than AppendGeneral
	Viewer                          int `json:",omitempty"` // cells whose format is LocaleDependent
	Edges                           int `json:",omitempty"` // cells rendered with a space first or last
	InCell                          int `json:",omitempty"` // of Disagree: excelize gives AppendGeneralInCell's form
	Files                           int
	Why                             map[string]int `json:",omitempty"`
	Samples                         []sample       `json:",omitempty"`
	RefusedSamples                  []sample       `json:",omitempty"`
}

type result map[string]*tally

func main() {
	one := flag.String("one", "", "walk one workbook and print its tallies as JSON")
	ssf := flag.String("ssf", "", "directory of SheetJS SSF's test tables")
	skipName := flag.String("skip", "", "file name to leave out")
	timeout := flag.Duration("timeout", 2*time.Minute, "limit for one workbook")
	flag.Parse()
	switch {
	case *one != "":
		res, err := walk(*one)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		json.NewEncoder(os.Stdout).Encode(res)
	case *ssf != "":
		golden(*ssf)
	default:
		all(flag.Args(), *skipName, *timeout)
	}
}

// all walks every workbook under the roots, each in a process of its own.
func all(roots []string, skip string, timeout time.Duration) {
	var paths []string
	same := map[[32]byte]bool{} // the corpora share files
	for _, root := range roots {
		filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if ext := strings.ToLower(filepath.Ext(p)); d.Type().IsRegular() && d.Name() != skip && (ext == ".xlsx" || ext == ".xlsm") {
				b, err := os.ReadFile(p)
				if sum := sha256.Sum256(b); err == nil && !same[sum] {
					same[sum] = true
					paths = append(paths, p)
				}
			}
			return nil
		})
	}
	self, err := os.Executable()
	if err != nil {
		panic(err)
	}
	var mu sync.Mutex
	total, opened := result{}, 0
	failed := map[string]int{}
	var wg sync.WaitGroup
	slots := make(chan struct{}, max(1, runtime.NumCPU()/4))
	for _, p := range paths {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			ctx, cancel := context.WithTimeout(context.Background(), timeout)
			defer cancel()
			var out, stderr bytes.Buffer
			cmd := exec.CommandContext(ctx, self, "-one", p)
			cmd.Stdout, cmd.Stderr = &out, &stderr
			err := cmd.Run()
			res := result{}
			if err == nil {
				err = json.Unmarshal(out.Bytes(), &res)
			}
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				why, _, _ := strings.Cut(stderr.String(), "\n")
				if ctx.Err() != nil {
					why = "timeout"
				}
				failed[why]++
				fmt.Fprintf(os.Stderr, "skipped %s: %s\n", p, why)
				return
			}
			opened++
			total.add(res)
		})
	}
	wg.Wait()
	total.print(len(paths), opened, failed)
}

func (r result) at(code string) *tally {
	t := r[code]
	if t == nil {
		t = &tally{Why: map[string]int{}}
		r[code] = t
	}
	return t
}

func (r result) add(other result) {
	for code, o := range other {
		t := r.at(code)
		t.Cells += o.Cells
		t.Agree += o.Agree
		t.Disagree += o.Disagree
		t.Refused += o.Refused
		t.SpacesOnly += o.SpacesOnly
		t.Narrow += o.Narrow
		t.Viewer += o.Viewer
		t.Edges += o.Edges
		t.InCell += o.InCell
		t.Files++
		for k, n := range o.Why {
			t.Why[k] += n
		}
		t.Samples = append(t.Samples, o.Samples...)
		t.Samples = t.Samples[:min(3, len(t.Samples))]
		t.RefusedSamples = append(t.RefusedSamples, o.RefusedSamples...)
		t.RefusedSamples = t.RefusedSamples[:min(3, len(t.RefusedSamples))]
	}
}

func (r result) print(files, opened int, failed map[string]int) {
	var sum tally
	why := map[string]int{}
	whyCodes := map[string]int{}
	codes := make([]string, 0, len(r))
	clean := 0
	for code, t := range r {
		codes = append(codes, code)
		sum.Cells += t.Cells
		sum.Agree += t.Agree
		sum.Disagree += t.Disagree
		sum.Refused += t.Refused
		sum.SpacesOnly += t.SpacesOnly
		sum.Narrow += t.Narrow
		sum.Viewer += t.Viewer
		sum.Edges += t.Edges
		sum.InCell += t.InCell
		if t.Refused == 0 {
			clean++
		}
		for k, n := range t.Why {
			why[k] += n
			whyCodes[k]++
		}
	}
	sort.Slice(codes, func(i, j int) bool {
		a, b := r[codes[i]], r[codes[j]]
		if a.Cells != b.Cells {
			return a.Cells > b.Cells
		}
		return codes[i] < codes[j]
	})
	fmt.Printf("different files %d, opened by excelize %d, not: %v\n", files, opened, failed)
	fmt.Printf("codes %d (%d with no refused cell), number cells %d: agree %d, disagree %d (%d by spaces only, %d General as in a cell), refused %d; General shown shorter in a cell %d, viewer's settings %d, space at an edge %d\n",
		len(r), clean, sum.Cells, sum.Agree, sum.Disagree, sum.SpacesOnly, sum.InCell, sum.Refused, sum.Narrow, sum.Viewer, sum.Edges)
	fmt.Println("\nrefused, by construct (cells, codes)")
	for k, n := range why {
		fmt.Printf("%8d %3d  %s\n", n, whyCodes[k], k)
	}
	fmt.Println("\n   cells    agree disagree  refused files  code")
	for _, code := range codes {
		t := r[code]
		fmt.Printf("%8d %8d %8d %8d %5d  %s\n", t.Cells, t.Agree, t.Disagree, t.Refused, t.Files, code)
		for _, s := range t.Samples {
			fmt.Printf("%14s raw %s ours %q excelize %q (%s)\n", "differ:", s.Raw, s.Ours, s.Theirs, s.File)
		}
		for _, s := range t.RefusedSamples {
			fmt.Printf("%14s raw %s: %s; excelize %q (%s)\n", "refused:", s.Raw, s.Ours, s.Theirs, s.File)
		}
	}
}

// walk compares every number cell of one workbook. excelize keeps a loaded
// sheet in f.Sheet under a type it does not export, so the stored values are
// read from there by reflection: its public calls give a cell the style of its
// column where the cell itself has none.
func walk(path string) (result, error) {
	debug.SetMemoryLimit(4 << 30)
	go func() { // a workbook that needs more than this is given up
		for ; ; time.Sleep(200 * time.Millisecond) {
			var m runtime.MemStats
			if runtime.ReadMemStats(&m); m.HeapAlloc > 8<<30 {
				fmt.Fprintln(os.Stderr, "over 8 GB")
				os.Exit(1)
			}
		}
	}()
	f, err := excelize.OpenFile(path, excelize.Options{UnzipSizeLimit: 2 << 30, UnzipXMLSizeLimit: 2 << 30})
	if err != nil {
		return nil, err
	}
	defer f.Close()
	date1904 := false
	if props, err := f.GetWorkbookProps(); err == nil && props.Date1904 != nil {
		date1904 = *props.Date1904
	}
	if _, err := f.GetStyle(0); err != nil && f.Styles == nil {
		return nil, err
	}
	res := result{}
	parsed := map[string]*numfmt.Format{}
	refused := map[string]error{}
	seen := map[any]bool{}
	for _, name := range f.GetSheetList() {
		if _, err := f.GetCellValue(name, "A1"); err != nil {
			continue // a chart sheet, or one that does not read
		}
		var ws reflect.Value
		f.Sheet.Range(func(k, v any) bool {
			if seen[k] {
				return true
			}
			seen[k] = true
			ws = reflect.ValueOf(v).Elem()
			return false
		})
		if !ws.IsValid() {
			continue
		}
		rows := ws.FieldByName("SheetData").FieldByName("Row")
		for i := range rows.Len() {
			cells := rows.Index(i).FieldByName("C")
			for j := range cells.Len() {
				c := cells.Index(j)
				raw, typ := c.FieldByName("V").String(), c.FieldByName("T").String()
				if raw == "" || typ != "" && typ != "n" {
					continue
				}
				v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
				if err != nil {
					continue
				}
				id, code, known := format(f, int(c.FieldByName("S").Int()))
				key := code
				if known && id < 164 && id != 0 {
					key = fmt.Sprintf("%s  (id %d)", code, id)
				} else if !known {
					key = fmt.Sprintf("(id %d, no code)", id)
				}
				t := res.at(key)
				t.Cells++
				t.Files = 1
				theirs, err := f.GetCellValue(name, c.FieldByName("R").String())
				if err != nil {
					theirs = "error: " + err.Error()
				}
				var ours []byte
				if !known {
					err = &numfmt.RefusedError{Construct: "built-in id with no code for all languages"}
				} else {
					p, ok := parsed[code]
					if err = refused[code]; !ok && err == nil {
						if p, err = numfmt.Parse(code); err != nil {
							refused[code] = err
						} else {
							parsed[code] = p
						}
					}
					if err == nil {
						if p.LocaleDependent() {
							t.Viewer++
						}
						ours, err = p.Render(nil, v, date1904)
					}
				}
				s := sample{Raw: raw, Ours: string(ours), Theirs: theirs, File: filepath.Base(path)}
				if s.Ours != strings.TrimSpace(s.Ours) {
					t.Edges++
				}
				var why *numfmt.RefusedError
				switch {
				case errors.As(err, &why):
					t.Refused++
					t.Why[why.Construct]++
					s.Ours = why.Construct
					if len(t.RefusedSamples) < 3 {
						t.RefusedSamples = append(t.RefusedSamples, s)
					}
				case s.Ours == theirs:
					t.Agree++
				default:
					t.Disagree++
					if strings.ReplaceAll(s.Ours, " ", "") == strings.ReplaceAll(theirs, " ", "") {
						t.SpacesOnly++
					}
					if strings.EqualFold(code, "General") && string(numfmt.AppendGeneralInCell(nil, v)) == theirs {
						t.InCell++
					}
					if len(t.Samples) < 3 {
						t.Samples = append(t.Samples, s)
					}
				}
				if strings.EqualFold(code, "General") && string(numfmt.AppendGeneralInCell(nil, v)) != s.Ours {
					t.Narrow++
				}
			}
		}
	}
	return res, nil
}

// format resolves a cell's style to its number format.
func format(f *excelize.File, style int) (id int, code string, known bool) {
	if f.Styles == nil || f.Styles.CellXfs == nil || style < 0 || style >= len(f.Styles.CellXfs.Xf) {
		return 0, "General", true
	}
	if p := f.Styles.CellXfs.Xf[style].NumFmtID; p != nil {
		id = *p
	}
	if f.Styles.NumFmts != nil {
		for _, n := range f.Styles.NumFmts.NumFmt {
			if n.NumFmtID == id {
				return id, n.FormatCode, true
			}
		}
	}
	code, known = numfmt.Builtin(id)
	return id, code, known
}
