package fileread

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/druarnfield/scoot/internal/numtext"
)

// HeaderKey is what a column's name and a header are compared by: a name
// matches its header but for case, spaces, line breaks, - and / (file
// sources spec #394, section 7). Each run of those, and of _, is one _, and
// none counts at either end. The rule is the same for a CSV header and an
// Excel one.
func HeaderKey(name string) string {
	var b strings.Builder
	gap := false
	for _, r := range name {
		if isGap(r) {
			gap = true
			continue
		}
		if gap && b.Len() > 0 {
			b.WriteByte('_')
		}
		gap = false
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

// isGap says that a character stands between two words of a name.
func isGap(r rune) bool { return r == '_' || r == '-' || r == '/' || unicode.IsSpace(r) }

// absent is the place of an optional column its data file lacks.
const absent = -1

// match finds each listed column in a data file by its header, and returns
// the place of each, from 0, or absent. A column of the file that is not
// listed is passed over. The error, worded to follow the file's name, is of
// a listed column the file lacks, one that two of its columns fit, or one
// that is not where its entry says.
func match(columns []Column, header []field) ([]int, error) {
	keys := make([]string, len(header))
	for i, h := range header {
		keys[i] = HeaderKey(h.text)
	}
	places := make([]int, len(columns))
	// kept is lacked as scoot's records have it, with no header of the file.
	var lacked, kept []string
	for i, c := range columns {
		var found []int
		for at, key := range keys {
			if key != "" && c.fits(key) {
				found = append(found, at)
			}
		}
		at := c.Position - 1
		switch {
		case c.Position == 0 && len(found) == 1:
			places[i] = found[0]
		case c.Position == 0 && len(found) > 1:
			one, other := found[0], found[1]
			const rule = "a column is found by its header, whatever its case, and with a space, a line break, - and / read as _: give the entry column: to say which of them it is"
			return nil, &shapeError{
				said: fmt.Sprintf("has two columns for %s: %q, the %s, and %q, the %s; %s",
					c.shown(), header[one].text, ordinal(one+1), header[other].text, ordinal(other+1), rule),
				recorded: fmt.Sprintf("has two columns for %s, the %s and the %s; %s", c.shown(), ordinal(one+1), ordinal(other+1), rule),
			}
		case c.Position > 0 && slices.Contains(found, at):
			places[i] = at
		case c.Position > 0 && len(found) > 0:
			has := fmt.Sprintf("has %s as its %s column", c.shown(), ordinal(found[0]+1))
			says := fmt.Sprintf(", and the entry says column: %d: both must hold", c.Position)
			return nil, &shapeError{said: fmt.Sprintf("%s, %q%s", has, header[found[0]].text, says), recorded: has + says}
		case c.Position > 0 && len(c.Header) == 0 && at < len(keys) && keys[at] == "":
			// A column with no header is found by its position alone.
			places[i] = at
		case c.Optional:
			places[i] = absent
		case c.Position > 0 && at < len(keys):
			stands, keeps := "which has no header", "which has no header"
			if keys[at] != "" {
				stands, keeps = "which is headed "+strconv.Quote(header[at].text), "which has another header"
			}
			lacked = append(lacked, fmt.Sprintf("%s at column: %d (%s)", c.shown(), c.Position, stands))
			kept = append(kept, fmt.Sprintf("%s at column: %d (%s)", c.shown(), c.Position, keeps))
		default:
			lacked, kept = append(lacked, c.shown()), append(kept, c.shown())
		}
	}
	if lacked != nil {
		return nil, &shapeError{
			said:     fmt.Sprintf("has no column %s: its header names %s", list(lacked, "or"), list(shown(texts(header)), "and")),
			recorded: fmt.Sprintf("has no column %s: its header names %s", list(kept, "or"), numtext.Count(int64(len(header)), "column")),
		}
	}
	return places, nil
}

// matchPlaces finds each listed column of a data file with no header, whose
// records have width fields, by its position.
func matchPlaces(columns []Column, width int) ([]int, error) {
	places := make([]int, len(columns))
	for i, c := range columns {
		switch {
		case c.Position == 0:
			return nil, fmt.Errorf("is read with no header, and %s gives no column: the position it is found by", c.Name)
		case c.Position <= width:
			places[i] = c.Position - 1
		case c.Optional:
			places[i] = absent
		default:
			return nil, fmt.Errorf("has no %s column, which is %s: its first record has %s", ordinal(c.Position), c.Name, numtext.Count(int64(width), "field"))
		}
	}
	return places, nil
}

// fits says whether a header, by its key, is the column's: one its entry's
// header fits, or its name where the entry gives none.
func (c Column) fits(key string) bool {
	if len(c.Header) == 0 {
		return key == HeaderKey(c.Name)
	}
	return slices.ContainsFunc(c.Header, func(pattern string) bool { return headerFits(pattern, key) })
}

// shown is the column as a message names it: with its header, where its
// entry gives one.
func (c Column) shown() string {
	if len(c.Header) == 0 {
		return c.Name
	}
	quoted := make([]string, len(c.Header))
	for i, h := range c.Header {
		quoted[i] = strconv.Quote(h)
	}
	return fmt.Sprintf("%s (header: %s)", c.Name, list(quoted, "or"))
}

// sign is one character of an entry's header: a character of a header's
// key, or a wildcard.
type sign struct {
	r    rune
	wild bool
}

// signsOf reads an entry's header:, which is a text or a pattern in Excel's
// wildcards: * is any run of characters, ? is one, and ~ before either, or
// before itself, makes it a character like any other. The text around the
// wildcards is made a key as a name is.
func signsOf(pattern string) []sign {
	var out []sign
	gap, escaped := false, false
	add := func(s sign) {
		if !s.wild && isGap(s.r) {
			gap = true
			return
		}
		if gap && len(out) > 0 {
			out = append(out, sign{r: '_'})
		}
		gap = false
		out = append(out, sign{unicode.ToLower(s.r), s.wild})
	}
	for _, r := range pattern {
		wild := r == '*' || r == '?'
		switch {
		case r == '~' && !escaped:
			escaped = true
			continue
		case escaped && !wild && r != '~':
			add(sign{r: '~'})
		}
		add(sign{r, wild && !escaped})
		escaped = false
	}
	if escaped {
		add(sign{r: '~'})
	}
	return out
}

// headerFits says whether a header, by its key, fits an entry's header:.
func headerFits(pattern, key string) bool {
	want, got := signsOf(pattern), []rune(key)
	// The usual match with one place to go back to: the last run met, and
	// how much of the header it has taken.
	w, g, run, taken := 0, 0, -1, 0
	for g < len(got) {
		switch {
		case w < len(want) && want[w] == sign{'*', true}:
			run, taken = w, g
			w++
		case w < len(want) && (want[w] == sign{'?', true} || want[w] == sign{r: got[g]}):
			w, g = w+1, g+1
		case run < 0:
			return false
		default:
			taken++
			w, g = run+1, taken
		}
	}
	for w < len(want) && want[w] == (sign{'*', true}) {
		w++
	}
	return w == len(want)
}

// shownNames is how many of a header's names a message gives.
const shownNames = 30

// texts are the texts of a header's fields.
func texts(header []field) []string {
	out := make([]string, len(header))
	for i, h := range header {
		out[i] = h.text
	}
	return out
}

// shown are a header's names as a message gives them: a line break in one is
// a space, and past the first few the rest are counted.
func shown(header []string) []string {
	var out []string
	for i, h := range header {
		if i == shownNames {
			out = append(out, fmt.Sprintf("%d more", len(header)-shownNames))
			break
		}
		name := strings.Join(strings.Fields(h), " ")
		if name == "" {
			name = "a column with no name"
		}
		out = append(out, name)
	}
	return out
}

// list joins words as a sentence does: a, b and c.
func list(words []string, last string) string {
	switch len(words) {
	case 0:
		return "nothing"
	case 1:
		return words[0]
	}
	return strings.Join(words[:len(words)-1], ", ") + " " + last + " " + words[len(words)-1]
}

// ordinal is a count as a place: 1st, 2nd, 3rd, 11th.
func ordinal(n int) string {
	suffix := "th"
	if n%100 < 11 || n%100 > 13 {
		switch n % 10 {
		case 1:
			suffix = "st"
		case 2:
			suffix = "nd"
		case 3:
			suffix = "rd"
		}
	}
	return fmt.Sprintf("%d%s", n, suffix)
}
