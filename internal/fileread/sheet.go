package fileread

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/druarnfield/scoot/internal/workbook"
)

// Which sheet of a workbook a pipeline reads (file sources spec #394,
// section 10).

// pickSheet finds the one sheet the excel block's sheet key means, by its
// place among the workbook's sheets. A text that is a sheet's name is that
// sheet, hidden or not; any other is a pattern, which passes over hidden
// sheets and over chart and macro sheets, and must fit exactly one. With no
// text the workbook must hold exactly one sheet a pipeline can read that is
// not hidden, or none of those and exactly one that is. The error is worded
// to follow the data file's name.
func pickSheet(sheets []workbook.Sheet, want string) (int, error) {
	if strings.TrimSpace(want) == "" {
		// The sheet a person sees: hidden ones are not counted, as a
		// pattern does not count them, unless the only one is hidden.
		var seen, hidden []int
		for i, s := range sheets {
			switch {
			case s.Kind != workbook.SheetOfCells:
			case s.Hidden():
				hidden = append(hidden, i)
			default:
				seen = append(seen, i)
			}
		}
		switch {
		case len(seen) == 1:
			return seen[0], nil
		case len(seen) == 0 && len(hidden) == 1:
			return hidden[0], nil
		case len(seen) == 0 && len(hidden) == 0:
			return 0, fmt.Errorf("holds no sheet a pipeline can read: it has %s", sheetList(sheets))
		case len(seen) == 0:
			return 0, fmt.Errorf("holds no sheet a pipeline can read that is not hidden, and %d that are, and the excel block gives no sheet to say which: it has %s", len(hidden), sheetList(sheets))
		}
		return 0, fmt.Errorf("holds %d sheets a pipeline can read that are not hidden, and the excel block gives no sheet to say which: it has %s", len(seen), sheetList(sheets))
	}
	for i, s := range sheets {
		if !sameSheetName(s.Name, want) {
			continue
		}
		if s.Kind != workbook.SheetOfCells {
			return 0, fmt.Errorf("has %q as a %s, which is not a sheet a pipeline can read: it holds no cells", s.Name, s.Kind)
		}
		return i, nil
	}
	pattern := newTextPattern(want)
	var fit []int
	var passed []string
	for i, s := range sheets {
		if !pattern.fits(squashed(nil, []byte(s.Name))) {
			continue
		}
		switch {
		case s.Kind != workbook.SheetOfCells:
			passed = append(passed, fmt.Sprintf("%q is a %s", s.Name, s.Kind))
		case s.Hidden():
			passed = append(passed, fmt.Sprintf("%q is hidden", s.Name))
		default:
			fit = append(fit, i)
		}
	}
	switch len(fit) {
	case 1:
		return fit[0], nil
	case 0:
		over := ""
		if len(passed) > 0 {
			over = fmt.Sprintf("; a pattern passes over a sheet that is hidden or holds no cells, and %s: a hidden sheet is read by its exact name", list(passed, "and"))
		}
		return 0, fmt.Errorf("has no sheet that sheet: %s fits: it has %s%s", strconv.Quote(want), sheetList(sheets), over)
	}
	names := make([]string, len(fit))
	for i, at := range fit {
		names[i] = strconv.Quote(sheets[at].Name)
	}
	return 0, fmt.Errorf("has %d sheets that sheet: %s fits, %s, and a pipeline reads exactly one", len(fit), strconv.Quote(want), list(names, "and"))
}

// sameSheetName says a text is a sheet's name: Excel tells two names apart
// by neither their case nor the spaces around them.
func sameSheetName(name, want string) bool {
	return strings.EqualFold(strings.TrimSpace(name), strings.TrimSpace(want))
}

// sheetList are a workbook's sheets as a message lists them.
func sheetList(sheets []workbook.Sheet) string {
	if len(sheets) == 0 {
		return "no sheet"
	}
	names := make([]string, len(sheets))
	for i, s := range sheets {
		names[i] = strconv.Quote(s.Name)
		switch {
		case s.Kind != workbook.SheetOfCells:
			names[i] += " (a " + s.Kind.String() + ")"
		case s.Hidden():
			names[i] += " (hidden)"
		}
	}
	return list(names, "and")
}

// isTimeFormat says a number format is a time format and no date's: it has
// an hour, a second or an elapsed time, and no day and no year. A number
// under one is a stored duration (ADR 0026).
func isTimeFormat(code string) bool {
	clock, date := false, false
	for i := 0; i < len(code); i++ {
		switch ch := code[i]; ch {
		case '"':
			for i++; i < len(code) && code[i] != '"'; i++ {
			}
		case '\\', '_', '*':
			i++
		case '[':
			end := strings.IndexByte(code[i:], ']')
			if end < 0 {
				return false
			}
			inside := strings.ToLower(code[i+1 : i+end])
			if inside != "" && strings.Trim(inside, "h") == "" || strings.Trim(inside, "m") == "" && inside != "" || strings.Trim(inside, "s") == "" && inside != "" {
				clock = true
			}
			i += end
		case 'h', 'H', 's', 'S':
			clock = true
		case 'd', 'D', 'y', 'Y':
			date = true
		}
	}
	return clock && !date
}
