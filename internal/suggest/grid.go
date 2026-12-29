package suggest

import (
	"regexp"
	"slices"
	"strings"

	"github.com/druarnfield/scoot/internal/filepattern"
)

// grid is one sheet's cells, and the cells of it the guess looks in.
type grid struct {
	sheet  *Sheet
	cells  map[int]map[int]*Cell
	within Cells
	// last is the last row that holds a cell.
	last int
	// key is the run's rule for a header's key: a header whose key is empty
	// is no header to a run.
	key func(string) string
}

func newGrid(sheet *Sheet, key func(string) string) *grid {
	g := &grid{key: key, sheet: sheet, cells: map[int]map[int]*Cell{}, within: Cells{Row1: 1, Col1: 1, Row2: filepattern.MaxRow, Col2: filepattern.MaxColumn}}
	for i := range sheet.Rows {
		row := &sheet.Rows[i]
		at := map[int]*Cell{}
		for j := range row.Cells {
			at[row.Cells[j].Col] = &row.Cells[j]
		}
		g.cells[row.N] = at
		g.last = max(g.last, row.N)
	}
	return g
}

// bound narrows the cells looked in to those of both.
func (g *grid) bound(to Cells) {
	g.within = Cells{
		Row1: max(g.within.Row1, to.Row1), Col1: max(g.within.Col1, to.Col1),
		Row2: min(g.within.Row2, to.Row2), Col2: min(g.within.Col2, to.Col2),
	}
}

// bottom is the last row looked in that holds a cell.
func (g *grid) bottom() int { return min(g.last, g.within.Row2) }

// at is the cell of a row and a column; nil where there is none, and
// outside the cells looked in.
func (g *grid) at(row, col int) *Cell {
	if row < g.within.Row1 || row > g.within.Row2 || col < g.within.Col1 || col > g.within.Col2 {
		return nil
	}
	return g.cells[row][col]
}

// show is a cell as a person reads it, with the spaces around it dropped;
// empty for a cell that is not there.
func (g *grid) show(row, col int) string {
	if cell := g.at(row, col); cell != nil {
		return strings.TrimSpace(cell.Shown)
	}
	return ""
}

// columns are the columns of a row that hold something to read, in order.
func (g *grid) columns(row int) []int {
	var out []int
	for col := range g.cells[row] {
		if g.show(row, col) != "" {
			out = append(out, col)
		}
	}
	slices.Sort(out)
	return out
}

// headText is what a header cell reads, which is the run's own reading of
// it: the format reader fills it in.
func (g *grid) headText(row, col int) string {
	cell := g.at(row, col)
	if cell == nil {
		return ""
	}
	return cell.Head
}

// merged is the merged cell that covers a cell; nil where none does.
func (g *grid) merged(row, col int) *Cells {
	for i := range g.sheet.Merged {
		if m := &g.sheet.Merged[i]; row >= m.Row1 && row <= m.Row2 && col >= m.Col1 && col <= m.Col2 {
			return m
		}
	}
	return nil
}

// headers are the header texts of depth rows from top, by column, as the
// run's read joins them: a header of one row is its cells, and a deeper one
// is each column's cells from top to bottom with " / " between, a merged
// cell counting once for every column it covers.
func (g *grid) headers(top, depth int) map[int]string {
	parts := map[int][]string{}
	add := func(col int, text string) {
		if text != "" && col >= g.within.Col1 && col <= g.within.Col2 {
			parts[col] = append(parts[col], text)
		}
	}
	for row := top; row < top+depth; row++ {
		if depth > 1 {
			for _, m := range g.sheet.Merged {
				if row != max(m.Row1, top) || m.Row2 < row {
					continue
				}
				text := ""
				if m.Row1 >= top {
					text = g.headText(m.Row1, m.Col1)
				}
				for col := m.Col1; col <= m.Col2; col++ {
					add(col, text)
				}
			}
		}
		for _, col := range g.columns(row) {
			if depth == 1 || g.merged(row, col) == nil {
				add(col, g.headText(row, col))
			}
		}
	}
	out := map[int]string{}
	for col, texts := range parts {
		// A header of nothing but what a run reads as _ is none to a run.
		if text := strings.Join(texts, " / "); g.key(text) != "" {
			out[col] = text
		}
	}
	return out
}

// What a value read off a sheet looks like.
var (
	numeric  = regexp.MustCompile(`^[-(£$€]*[\d][\d,. ]*[%)-]*$`)
	dateish  = regexp.MustCompile(`^(\d{1,4}[/-]\d{1,2}[/-]\d{1,4}|\d{1,2}[ -][A-Za-z]{3,9}([ -]\d{2,4})?)( \d{1,2}:\d\d(:\d\d)?)?$`)
	elapsed  = regexp.MustCompile(`^\d+:\d\d(:\d\d)?$`)
	totalish = regexp.MustCompile(`(?i)^(grand |sub-?|sub )?totals?\b`)
	// unit is a unit of money in thousands, as a header gives one: £000.
	unit = regexp.MustCompile(`^[£$€]0+$`)
)

// looksText says a value reads as words: it is there, and is no number, no
// date and no time.
func looksText(s string) bool {
	return s != "" && (unit.MatchString(s) || !numeric.MatchString(s) && !dateish.MatchString(s) && !elapsed.MatchString(s))
}

// found is a header the guess settled on: its first row, how many rows deep
// it is, and how many names it gives.
type found struct {
	g                 *grid
	row, depth, names int
}

// findHeader looks for the rows that read most like a header: one to three
// rows of words that give the most different names, with a value that is no
// word somewhere in the three rows below. A row more costs a name.
func (g *grid) findHeader() (found, bool) {
	best := found{g: g}
	for row := g.within.Row1; row <= g.bottom(); row++ {
		for depth := 1; depth <= 3 && g.wordsOnly(row+depth-1); depth++ {
			heads := g.headers(row, depth)
			names := map[string]bool{}
			below := false
			for col, head := range heads {
				names[head] = true
				for under := row + depth; under < row+depth+3; under++ {
					below = below || g.show(under, col) != "" && !looksText(g.show(under, col))
				}
			}
			score := len(names) - (depth - 1)
			if below && len(names) > 1 && (score > best.names || score == best.names && depth < best.depth) {
				best.row, best.depth, best.names = row, depth, score
			}
		}
	}
	return best, best.names > 0
}

// wordsOnly says a row holds a value, and none that is not words.
func (g *grid) wordsOnly(row int) bool {
	columns := g.columns(row)
	for _, col := range columns {
		if !looksText(g.show(row, col)) {
			return false
		}
	}
	return len(columns) > 0
}

// like says a name fits a pattern in Excel's wildcards, whatever its case.
func like(pattern, name string) bool {
	var b strings.Builder
	b.WriteString("(?is)^")
	runes := []rune(strings.TrimSpace(pattern))
	for i := 0; i < len(runes); i++ {
		switch r := runes[i]; {
		case r == '~' && i+1 < len(runes):
			i++
			b.WriteString(regexp.QuoteMeta(string(runes[i])))
		case r == '*':
			b.WriteString(".*")
		case r == '?':
			b.WriteString(".")
		default:
			b.WriteString(regexp.QuoteMeta(string(r)))
		}
	}
	b.WriteString("$")
	re, err := regexp.Compile(b.String())
	return err == nil && re.MatchString(strings.TrimSpace(name))
}
