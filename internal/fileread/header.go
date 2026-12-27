package fileread

import (
	"fmt"
	"strings"
	"unicode"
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
		if r == '_' || r == '-' || r == '/' || unicode.IsSpace(r) {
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

// match finds each listed column in a data file's header, and returns the
// place of each, from 0. A column of the file that is not listed is passed
// over. The error is of a listed column the header lacks, or one that two of
// its columns have.
func match(file string, columns []Column, header []string) ([]int, error) {
	places := map[string][]int{}
	for i, name := range header {
		key := HeaderKey(name)
		places[key] = append(places[key], i)
	}
	at := make([]int, len(columns))
	var lacked []string
	for i, c := range columns {
		switch found := places[HeaderKey(c.Name)]; len(found) {
		case 0:
			lacked = append(lacked, c.Name)
		case 1:
			at[i] = found[0]
		default:
			return nil, fmt.Errorf("the data file %s has two columns for %s: %q, the %s, and %q, the %s; "+
				"a column is found by its header's name, whatever its case, and with a space, a line break, - and / read as _",
				file, c.Name, header[found[0]], ordinal(found[0]+1), header[found[1]], ordinal(found[1]+1))
		}
	}
	if lacked != nil {
		return nil, fmt.Errorf("the data file %s has no column %s: its header names %s", file, list(lacked, "or"), list(shown(header), "and"))
	}
	return at, nil
}

// shownNames is how many of a header's names a message gives.
const shownNames = 30

// shown are a header's names as a message gives them: a line break in one is
// a space, and past the first few the rest are counted.
func shown(header []string) []string {
	var out []string
	for i, name := range header {
		if i == shownNames {
			out = append(out, fmt.Sprintf("%d more", len(header)-shownNames))
			break
		}
		name = strings.Join(strings.Fields(name), " ")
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
