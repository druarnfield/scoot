// Package filepattern matches the names of data files against a file pattern
// (ADR 0023; file sources spec #394, section 5). It is pure: a pattern and a
// name in, and what comes of the two out. It lists nothing and imports the
// standard library only.
//
// A pattern is matched against the whole name under the root, with / between
// folders, and case counts. * is any run of characters within one folder, ?
// one character, ** any number of folders, and ~ before one of these makes
// it literal. A name part, {month}, matches as * does but takes at least one
// character, and the text it takes is a value.
package filepattern

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// Pattern is a file pattern, read. It may be used by several goroutines.
type Pattern struct {
	tokens []token
	parts  []string
	// prefix and deep are what From gives.
	prefix string
	deep   bool
}

// kind is what one token of a pattern matches.
type kind int

const (
	// literal is its text.
	literal kind = iota
	// slash is the / between two folders.
	slash
	// one is one character.
	one
	// run is any run of characters within one folder.
	run
	// part is a name part: a run of at least one.
	part
	// folders is any number of whole folders, each with the / after it.
	folders
)

type token struct {
	kind kind
	text string // of a literal
}

// signs are the characters ~ makes literal. A ~ before any other character
// stands for itself.
const signs = "*?~{}"

// folderSign is what stands for any number of folders.
const folderSign = "**"

// Literal is the pattern that fits one name and no other: the name with ~
// before each character that is a sign in a pattern.
func Literal(name string) string {
	var b strings.Builder
	for i := 0; i < len(name); i++ {
		if strings.IndexByte(signs, name[i]) >= 0 {
			b.WriteByte('~')
		}
		b.WriteByte(name[i])
	}
	return b.String()
}

// Parse reads a file pattern. The error says what is wrong with it, and is
// worded to follow the key the pattern was written under.
func Parse(text string) (*Pattern, error) {
	switch {
	case strings.TrimSpace(text) == "":
		return nil, errors.New("must not be empty")
	case strings.HasPrefix(text, "/"):
		return nil, fmt.Errorf("%q starts with /: a file's name is written from the source's root", text)
	case strings.HasSuffix(text, "/"):
		return nil, fmt.Errorf("%q ends in /, and so names a folder: say which files in it, as in %q", text, text+"*")
	}
	p := &Pattern{}
	segments := strings.Split(text, "/")
	if slices.Contains(segments, "..") {
		return nil, fmt.Errorf("%q holds ..: a file's name is written from the source's root, and never leaves it", text)
	}
	for i, segment := range segments {
		last := i == len(segments)-1
		if segment == folderSign && !last {
			// Its token takes the / after each folder, so none follows it.
			p.tokens = append(p.tokens, token{kind: folders})
			continue
		}
		if err := p.segment(segment); err != nil {
			return nil, fmt.Errorf("%q %w", text, err)
		}
		if !last {
			p.tokens = append(p.tokens, token{kind: slash})
		}
	}
	p.from()
	return p, nil
}

// segment reads the part of a pattern that is one folder's or the file's own
// name.
func (p *Pattern) segment(text string) error {
	var written strings.Builder
	flush := func() {
		if written.Len() > 0 {
			p.tokens = append(p.tokens, token{kind: literal, text: written.String()})
			written.Reset()
		}
	}
	// lastPart says the token before this one is a name part.
	lastPart := false
	for i := 0; i < len(text); i++ {
		rest := text[i:]
		switch {
		case strings.HasPrefix(rest, "~"+folderSign):
			return errors.New("holds ~**, which could be two stars or a star and a wildcard: write ~*~* for two stars")
		case rest[0] == '~' && len(rest) > 1 && strings.IndexByte(signs, rest[1]) >= 0:
			written.WriteByte(rest[1])
			i++
		case strings.HasPrefix(rest, folderSign):
			return errors.New("holds ** beside other characters or at its end: ** stands for whole folders, and a file's name follows it, as in 2026/**/*.csv")
		case rest[0] == '*':
			flush()
			p.tokens = append(p.tokens, token{kind: run})
		case rest[0] == '?':
			flush()
			p.tokens = append(p.tokens, token{kind: one})
		case rest[0] == '{':
			name, err := partName(rest)
			if err != nil {
				return err
			}
			flush()
			if lastPart {
				return fmt.Errorf("has nothing between the name parts %s and %s, so nothing says where one ends", p.parts[len(p.parts)-1], name)
			}
			if slices.ContainsFunc(p.parts, func(had string) bool { return strings.EqualFold(had, name) }) {
				return fmt.Errorf("has two name parts called %s: each is a column, and columns match ignoring case", name)
			}
			p.parts = append(p.parts, name)
			p.tokens = append(p.tokens, token{kind: part})
			i += len(name) + 1
			lastPart = true
			continue
		case rest[0] == '}':
			return errors.New("holds a } with no { before it: write ~} for the character itself")
		default:
			written.WriteByte(rest[0])
		}
		lastPart = false
	}
	flush()
	return nil
}

// partName is the name of the name part the text starts with.
func partName(text string) (string, error) {
	end := strings.IndexAny(text[1:], "{}")
	if end < 0 || text[1+end] == '{' {
		return "", errors.New("holds a { that is not closed within the one name: a name part is written {month}, and ~{ is the character itself")
	}
	name := text[1 : 1+end]
	if strings.TrimSpace(name) == "" {
		return "", errors.New("holds a name part with no name: the name is its column's, as in {month}")
	}
	if sign := strings.IndexAny(name, signs); sign >= 0 {
		return "", fmt.Errorf("holds %q in the name part {%s}: a name part is a column's name alone, and matches as * does", name[sign:sign+1], name)
	}
	return name, nil
}

// from works out what From gives.
func (p *Pattern) from() {
	at := slices.IndexFunc(p.tokens, func(t token) bool { return t.kind != literal && t.kind != slash })
	if at < 0 {
		// It names one file: its folder is listed.
		at = 1 + lastIndex(p.tokens, slash)
	}
	for _, t := range p.tokens[:at] {
		if t.kind == slash {
			p.prefix += "/"
		}
		p.prefix += t.text
	}
	p.deep = slices.ContainsFunc(p.tokens[at:], func(t token) bool { return t.kind == slash || t.kind == folders })
}

func lastIndex(tokens []token, of kind) int {
	for i := len(tokens) - 1; i >= 0; i-- {
		if tokens[i].kind == of {
			return i
		}
	}
	return -1
}

// Parts are the names of the pattern's name parts, in its order.
func (p *Pattern) Parts() []string { return p.parts }

// From is where to list the names the pattern can match: the start they all
// have, which is the pattern's text before its first wildcard or name part,
// and whether some may lie in folders below that start's own. A pattern with
// neither names one file, and is listed from its folder.
func (p *Pattern) From() (prefix string, deep bool) { return p.prefix, p.deep }

// Fit is what comes of matching a name against a pattern.
type Fit int

const (
	// No is a name that does not match.
	No Fit = iota
	// Hidden is a name that would match, but that a wildcard or a name part
	// would have to match a name or a folder starting with . or ~$, which
	// none does.
	Hidden
	// Fits is a name that matches in one way, or in several that give every
	// name part the same text.
	Fits
	// Ambiguous is a name that fits in more than one way, which give the
	// name parts different texts.
	Ambiguous
)

// Match is one name matched against a pattern.
type Match struct {
	Fit Fit
	// Values are the texts the name parts take, in the order of Parts, when
	// the name fits. Of an ambiguous name they are one reading, and Other is
	// another.
	Values, Other []string
}

// Match matches a data file's whole name under the root.
func (p *Pattern) Match(name string) Match {
	readings := p.readings(name, false)
	switch {
	case len(readings) > 1:
		return Match{Fit: Ambiguous, Values: readings[0], Other: readings[1]}
	case len(readings) == 1:
		return Match{Fit: Fits, Values: readings[0]}
	case hides(name) && len(p.readings(name, true)) > 0:
		return Match{Fit: Hidden}
	}
	return Match{}
}

// hiddenStarts are how a name or a folder that no wildcard matches starts.
var hiddenStarts = []string{".", "~$"}

// hides says the name, or a folder it is in, starts as one no wildcard
// matches.
func hides(name string) bool {
	for _, start := range hiddenStarts {
		if strings.HasPrefix(name, start) || strings.Contains(name, "/"+start) {
			return true
		}
	}
	return false
}

// readings are the ways the name fits, by the texts they give the name
// parts: none, the one, or two that differ. With seeHidden a wildcard matches
// a hidden name as it does any other.
func (p *Pattern) readings(name string, seeHidden bool) [][]string {
	m := matcher{tokens: p.tokens, name: name, seeHidden: seeHidden, width: len(name) + 1}
	m.known = make([]known, len(p.tokens)*m.width)
	return m.from(0, 0)
}

// matcher matches one name. What the tokens from one on make of the name
// from one byte on is worked out once and known from then on, so that the
// work is bounded by the two lengths whatever the wildcards.
type matcher struct {
	tokens    []token
	name      string
	seeHidden bool
	width     int
	known     []known
}

type known struct {
	is       bool
	readings [][]string
}

// oneReading is a fit with no name part left to give a text.
var oneReading = [][]string{nil}

// from gives the readings of the name from a byte on by the tokens from one
// on: at most two, since a third says no more than the second.
func (m *matcher) from(at, byteAt int) [][]string {
	if at == len(m.tokens) {
		if byteAt == len(m.name) {
			return oneReading
		}
		return nil
	}
	k := &m.known[at*m.width+byteAt]
	if !k.is {
		k.readings, k.is = m.work(at, byteAt), true
	}
	return k.readings
}

func (m *matcher) work(at, byteAt int) [][]string {
	t, rest := m.tokens[at], m.name[byteAt:]
	if t.kind != folders && m.hidden(t, byteAt) {
		return nil
	}
	switch t.kind {
	case literal:
		if strings.HasPrefix(rest, t.text) {
			return m.from(at+1, byteAt+len(t.text))
		}
		return nil
	case slash:
		if strings.HasPrefix(rest, "/") {
			return m.from(at+1, byteAt+1)
		}
		return nil
	case one:
		if n := character(rest); n > 0 {
			return m.from(at+1, byteAt+n)
		}
		return nil
	case run:
		out := m.from(at+1, byteAt)
		if n := character(rest); n > 0 && len(out) < 2 {
			out = either(out, m.from(at, byteAt+n))
		}
		return out
	case folders:
		out := m.from(at+1, byteAt)
		if end := strings.IndexByte(rest, '/'); end >= 0 && len(out) < 2 && (m.seeHidden || hiddenStart(rest) == "") {
			out = either(out, m.from(at, byteAt+end+1))
		}
		return out
	case part:
		var out [][]string
		for end := character(rest); end > 0 && len(out) < 2; {
			for _, after := range m.from(at+1, byteAt+end) {
				out = either(out, [][]string{append([]string{rest[:end]}, after...)})
			}
			n := character(rest[end:])
			if n == 0 {
				break
			}
			end += n
		}
		return out
	}
	panic(fmt.Sprintf("filepattern: a token of kind %d", t.kind))
}

// hidden says that the name or the folder that starts at the byte is hidden
// from the token: it starts as one no wildcard matches, and the token does
// not write that start out.
func (m *matcher) hidden(t token, byteAt int) bool {
	if m.seeHidden || byteAt > 0 && m.name[byteAt-1] != '/' {
		return false
	}
	start := hiddenStart(m.name[byteAt:])
	return start != "" && (t.kind != literal || !strings.HasPrefix(t.text, start))
}

// hiddenStart is which of the hidden starts the text has, or nothing.
func hiddenStart(text string) string {
	for _, start := range hiddenStarts {
		if strings.HasPrefix(text, start) {
			return start
		}
	}
	return ""
}

// character is how many bytes the text's first character takes, and 0 where
// there is none or it is the / between folders.
func character(text string) int {
	if text == "" || text[0] == '/' {
		return 0
	}
	_, n := utf8.DecodeRuneInString(text)
	return n
}

// either is two lists of readings as one: no reading twice, and two at most.
func either(a, b [][]string) [][]string {
	if len(a) == 0 {
		return b
	}
	for _, reading := range b {
		if len(a) >= 2 {
			break
		}
		if !slices.ContainsFunc(a, func(had []string) bool { return slices.Equal(had, reading) }) {
			a = append(a[:len(a):len(a)], reading)
		}
	}
	return a
}
