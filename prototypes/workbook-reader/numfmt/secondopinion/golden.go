package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"scoot-prototype/workbookreader/numfmt"
)

type check struct {
	agree, disagree, refused int
	samples                  []string
}

func (c *check) one(code string, v float64, want string) {
	f, err := numfmt.Parse(code)
	c.with(f, err, code, v, want)
}

func (c *check) with(f *numfmt.Format, err error, code string, v float64, want string) {
	var got []byte
	if err == nil {
		got, err = f.Render(nil, v, false)
	}
	switch {
	case err != nil:
		c.refused++
	case string(got) == want:
		c.agree++
	default:
		c.disagree++
		if len(c.samples) < 40 {
			c.samples = append(c.samples, fmt.Sprintf("%q of %v: ours %q, Excel %q", code, v, got, want))
		}
	}
}

func (c *check) print(name string) {
	fmt.Printf("%s: agree %d, disagree %d, refused %d\n", name, c.agree, c.disagree, c.refused)
	for _, s := range c.samples {
		fmt.Println("   ", s)
	}
}

// golden compares with SSF's tables: a value, a format, and what Excel showed.
func golden(dir string) {
	for _, name := range []string{"comma.tsv", "exp.tsv", "dates.tsv", "times.tsv"} {
		file, err := os.Open(filepath.Join(dir, name))
		if err != nil {
			fmt.Println(err)
			continue
		}
		var c check
		var codes []string
		var formats []*numfmt.Format
		var errs []error
		for lines := bufio.NewScanner(file); lines.Scan(); {
			cols := strings.Split(strings.TrimRight(lines.Text(), "\r"), "\t")
			if codes == nil {
				codes = cols
				for _, code := range codes {
					f, err := numfmt.Parse(code)
					formats, errs = append(formats, f), append(errs, err)
				}
				continue
			}
			v, err := strconv.ParseFloat(cols[0], 64)
			if err != nil {
				continue
			}
			for i := 1; i < len(cols); i++ {
				// Excel's ##### and the bar SSF puts where it differs itself.
				want := strings.TrimPrefix(cols[i], "|")
				if !strings.HasPrefix(want, "###") {
					c.with(formats[i], errs[i], codes[i], v, want)
				}
			}
		}
		file.Close()
		c.print(name)
	}

	read := func(name string) (rows [][]any) {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err == nil {
			err = json.Unmarshal(b, &rows)
		}
		if err != nil {
			fmt.Println(name, err)
		}
		return rows
	}
	var c check
	for _, row := range read("oddities.json") {
		code, ok := row[0].(string)
		for _, r := range row[1:] {
			pair := r.([]any)
			if v, num := pair[0].(float64); ok && num && len(pair) >= 2 {
				c.one(code, v, pair[1].(string))
			}
		}
	}
	c.print("oddities.json")

	var id, cell check
	for _, row := range read("implied.json") {
		v := row[0].(float64)
		byID, ok := row[len(row)-1].([]any)
		if !ok {
			cell.general(v, row[2].(string))
		}
		for _, r := range byID {
			pair := r.([]any)
			n, want := int(pair[0].(float64)), pair[1].(string)
			if code, ok := numfmt.Builtin(n); !ok || want == "" {
				id.refused++
			} else if n != 0 && n != 49 {
				id.one(code, v, want)
			} else {
				cell.general(v, want)
			}
		}
	}
	id.print("implied.json, all but General and @")
	for _, row := range read("general.json") {
		if v, ok := row[0].(float64); ok && row[1] == 0.0 {
			cell.general(v, row[2].(string))
		}
	}
	cell.print("implied.json and general.json, General as a cell shows it")
}

func (c *check) general(v float64, want string) {
	if got := string(numfmt.AppendGeneralInCell(nil, v)); got == want {
		c.agree++
	} else {
		c.disagree++
		c.samples = append(c.samples, fmt.Sprintf("General of %v: ours %q, Excel %q", v, got, want))
	}
}
