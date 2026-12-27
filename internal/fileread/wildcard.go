package fileread

import (
	"unicode"
	"unicode/utf8"
)

// A text of a sheet's rules (sheet, drop_rows, ends_at) is a pattern in
// Excel's own wildcards (file sources spec #394, section 10): * is any run
// of characters, ? is one, and ~ before either, or before itself, makes it a
// character like any other. Case does not count, nor the spaces around a
// text, and a run of spaces inside it is one space.

// sign is one character of a pattern: a character, or a wildcard.
type sign struct {
	r    rune
	wild bool
}

// wildcard is a pattern, read once.
type wildcard struct {
	written string
	signs   []sign
}

func newWildcard(written string) wildcard {
	w := wildcard{written: written}
	escaped := false
	for _, r := range string(squashed(nil, []byte(written))) {
		wild := r == '*' || r == '?'
		switch {
		case r == '~' && !escaped:
			escaped = true
			continue
		case escaped && !wild && r != '~':
			w.signs = append(w.signs, sign{r: '~'})
		}
		w.signs = append(w.signs, sign{r, wild && !escaped})
		escaped = false
	}
	if escaped {
		w.signs = append(w.signs, sign{r: '~'})
	}
	return w
}

// squashed appends text as a pattern is compared with it: in lower case,
// with no space at either end and each run of spaces as one.
func squashed(to []rune, text []byte) []rune {
	gap := false
	for len(text) > 0 {
		r, size := utf8.DecodeRune(text)
		text = text[size:]
		if unicode.IsSpace(r) {
			gap = true
			continue
		}
		if gap && len(to) > 0 {
			to = append(to, ' ')
		}
		gap = false
		to = append(to, unicode.ToLower(r))
	}
	return to
}

// fits says whether squashed text reads like the pattern, the whole of it.
func (w wildcard) fits(text []rune) bool {
	// The usual match with one place to go back to: the last run met, and
	// how much of the text it has taken.
	p, t, run, taken := 0, 0, -1, 0
	for t < len(text) {
		switch {
		case p < len(w.signs) && w.signs[p] == sign{'*', true}:
			run, taken = p, t
			p++
		case p < len(w.signs) && (w.signs[p] == sign{'?', true} || w.signs[p] == sign{r: text[t]}):
			p, t = p+1, t+1
		case run < 0:
			return false
		default:
			taken++
			p, t = run+1, taken
		}
	}
	for p < len(w.signs) && w.signs[p] == (sign{'*', true}) {
		p++
	}
	return p == len(w.signs)
}

// like says whether text reads like a pattern.
func like(pattern, text string) bool {
	return newWildcard(pattern).fits(squashed(nil, []byte(text)))
}
