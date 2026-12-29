package filepattern

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
)

// The pattern of the sheets a pipeline reads, and the block of cells it
// looks in (file sources spec #394, sections 5 and 10). A sheet pattern is
// written in Excel's own wildcards: * is any run of characters, ? is one,
// and ~ before one of them makes it literal. Neither case counts nor the
// spaces around a name, and a run of spaces is one. It takes name parts as
// a file pattern does: {month} matches as * does but takes at least one
// character, and the text it takes is a value.

// SheetPattern is a sheet pattern, read. It may be used by several
// goroutines.
type SheetPattern struct {
	written string
	tokens  []sheetToken
	parts   []string
}

type sheetToken struct {
	kind kind // literal (one character), one, run or part
	r    rune
}

// sheetSigns are the characters ~ makes literal in a sheet pattern.
const sheetSigns = "*?~{}"

// ParseSheets reads a sheet pattern. The error says what is wrong with it,
// and is worded to follow the key the pattern was written under.
func ParseSheets(text string) (*SheetPattern, error) {
	if strings.TrimSpace(text) == "" {
		return nil, errors.New("must not be empty")
	}
	p := &SheetPattern{written: text}
	runes := []rune(strings.Join(strings.Fields(text), " "))
	lastPart := false
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		switch {
		case r == '~' && i+1 < len(runes) && strings.ContainsRune(sheetSigns, runes[i+1]):
			i++
			p.tokens = append(p.tokens, sheetToken{literal, unicode.ToLower(runes[i])})
		case r == '*':
			p.tokens = append(p.tokens, sheetToken{kind: run})
		case r == '?':
			p.tokens = append(p.tokens, sheetToken{kind: one})
		case r == '{':
			name, err := partName(string(runes[i:]))
			if err != nil {
				return nil, fmt.Errorf("%q %w", text, err)
			}
			if lastPart {
				return nil, fmt.Errorf("%q has nothing between the name parts %s and %s, so nothing says where one ends", text, p.parts[len(p.parts)-1], name)
			}
			if slices.ContainsFunc(p.parts, func(had string) bool { return strings.EqualFold(had, name) }) {
				return nil, fmt.Errorf("%q has two name parts called %s: each is a column, and columns match ignoring case", text, name)
			}
			p.parts = append(p.parts, name)
			p.tokens = append(p.tokens, sheetToken{kind: part})
			i += len([]rune(name)) + 1
			lastPart = true
			continue
		case r == '}':
			return nil, fmt.Errorf("%q holds a } with no { before it: write ~} for the character itself", text)
		default:
			p.tokens = append(p.tokens, sheetToken{literal, unicode.ToLower(r)})
		}
		lastPart = false
	}
	return p, nil
}

// String is the pattern as it was written.
func (p *SheetPattern) String() string { return p.written }

// Parts are the names of the pattern's name parts, in its order.
func (p *SheetPattern) Parts() []string { return p.parts }

// Plain says the pattern holds neither a wildcard nor a name part, so that
// it can be a sheet's own name.
func (p *SheetPattern) Plain() bool {
	return !slices.ContainsFunc(p.tokens, func(t sheetToken) bool { return t.kind != literal })
}

// Readings are the ways a sheet's name fits the pattern: none where it does
// not, one where it does, and two of them where its name parts can take
// their texts in more than one way. Each is the texts of the name parts in
// the pattern's order, as the name has them.
func (p *SheetPattern) Readings(name string) [][]string {
	m := sheetMatcher{tokens: p.tokens, shown: []rune(strings.Join(strings.Fields(name), " "))}
	m.folded = make([]rune, len(m.shown))
	for i, r := range m.shown {
		m.folded[i] = unicode.ToLower(r)
	}
	m.taken = make([][2]int, 0, len(p.parts))
	m.work(0, 0)
	return m.found
}

type sheetMatcher struct {
	tokens        []sheetToken
	shown, folded []rune
	taken         [][2]int
	found         [][]string
}

// work matches the tokens from one on against the name from a place on, and
// keeps the first two readings that differ.
func (m *sheetMatcher) work(token, at int) {
	if len(m.found) == 2 {
		return
	}
	if token == len(m.tokens) {
		if at != len(m.folded) {
			return
		}
		reading := make([]string, len(m.taken))
		for i, span := range m.taken {
			reading[i] = string(m.shown[span[0]:span[1]])
		}
		if len(m.found) == 0 || !slices.Equal(m.found[0], reading) {
			m.found = append(m.found, reading)
		}
		return
	}
	switch t := m.tokens[token]; t.kind {
	case literal:
		if at < len(m.folded) && m.folded[at] == t.r {
			m.work(token+1, at+1)
		}
	case one:
		if at < len(m.folded) {
			m.work(token+1, at+1)
		}
	case run:
		for end := at; end <= len(m.folded); end++ {
			m.work(token+1, end)
			if cap(m.taken) == 0 && len(m.found) > 0 {
				return // with no name part, one way is every way
			}
		}
	case part:
		for end := at + 1; end <= len(m.folded); end++ {
			m.taken = append(m.taken, [2]int{at, end})
			m.work(token+1, end)
			m.taken = m.taken[:len(m.taken)-1]
		}
	}
}

// Range is a block of a sheet's cells, its corners included, with rows and
// columns counted from 1. A range of whole columns has every row, and one of
// whole rows every column.
type Range struct{ Row1, Col1, Row2, Col2 int }

// The last row and column a sheet can have.
const (
	MaxRow    = 1 << 20
	MaxColumn = 1 << 14
)

// ParseRange reads a range as a sheet writes one: columns, B:J; rows, 4:20;
// or cells, B4:J20, and one of any for a range of one. A $ is passed over.
// The error is worded to follow the key the range was written under.
func ParseRange(text string) (Range, error) {
	clean := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(text), "$", ""))
	first, last, two := strings.Cut(clean, ":")
	if !two {
		last = first
	}
	c1, r1, ok1 := cellOf(first)
	c2, r2, ok2 := cellOf(last)
	wrong := fmt.Errorf("%q is not a range of a sheet: it is columns, as B:J, rows, as 4:20, or cells, as B4:J20", text)
	switch {
	case !ok1 || !ok2 || (c1 == 0) != (c2 == 0) || (r1 == 0) != (r2 == 0):
		return Range{}, wrong
	case c1 == 0:
		c1, c2 = 1, MaxColumn
	}
	if r1 == 0 {
		r1, r2 = 1, MaxRow
	}
	if c2 < c1 || r2 < r1 {
		return Range{}, fmt.Errorf("%q ends before it starts: a range is written from its top left to its bottom right", text)
	}
	return Range{Row1: r1, Col1: c1, Row2: r2, Col2: c2}, nil
}

// cellOf reads letters, digits or both as a column and a row, 0 for the one
// that is not given.
func cellOf(text string) (col, row int, ok bool) {
	i := 0
	for ; i < len(text) && text[i] >= 'A' && text[i] <= 'Z'; i++ {
		if col = col*26 + int(text[i]-'A') + 1; col > MaxColumn {
			return 0, 0, false
		}
	}
	digits := text[i:]
	for _, d := range []byte(digits) {
		if d < '0' || d > '9' {
			return 0, 0, false
		}
		if row = row*10 + int(d-'0'); row > MaxRow {
			return 0, 0, false
		}
	}
	return col, row, text != "" && (digits == "" || row > 0)
}

// ColumnLetters reads a column as Excel names it, A or AB, whatever its
// case, and gives its place from 1.
func ColumnLetters(text string) (int, bool) {
	col, row, ok := cellOf(strings.ToUpper(strings.TrimSpace(text)))
	if !ok || col == 0 || row != 0 || strings.ContainsAny(text, "0123456789") {
		return 0, false
	}
	return col, true
}

// RefersTo reads what a defined name refers to where that is one block of
// one sheet's cells: Rates!$B$4:$D$8, or 'Budget - IT'!$A$5:$P$17.
func RefersTo(refers string) (sheet string, cells Range, err error) {
	text := strings.TrimPrefix(strings.TrimSpace(refers), "=")
	wrong := fmt.Errorf("it refers to %s, which is not one block of one sheet's cells", refers)
	if strings.HasPrefix(text, "'") {
		rest := text[1:]
		var name strings.Builder
		for {
			end := strings.IndexByte(rest, '\'')
			if end < 0 {
				return "", Range{}, wrong
			}
			name.WriteString(rest[:end])
			rest = rest[end+1:]
			if !strings.HasPrefix(rest, "'") {
				break
			}
			name.WriteByte('\'')
			rest = rest[1:]
		}
		sheet, text = name.String(), rest
	} else if at := strings.IndexByte(text, '!'); at > 0 {
		sheet, text = text[:at], text[at:]
	}
	if sheet == "" || !strings.HasPrefix(text, "!") {
		return "", Range{}, wrong
	}
	if cells, err = ParseRange(text[1:]); err != nil {
		return "", Range{}, wrong
	}
	return sheet, cells, nil
}
