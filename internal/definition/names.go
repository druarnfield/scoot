package definition

import (
	"fmt"
	"strings"
	"unicode/utf16"
)

// InvalidNames is the error for extract column names no target can take.
type InvalidNames struct {
	// SameIgnoringCase are the sets of names that differ only by case, each
	// in the extract's order.
	SameIgnoringCase [][]string
	// TooLong are the names over 128 characters.
	TooLong []string
}

func (e *InvalidNames) Error() string {
	var parts []string
	for _, set := range e.SameIgnoringCase {
		parts = append(parts, fmt.Sprintf("the columns %s differ only by case", list(set)))
	}
	for _, name := range e.TooLong {
		parts = append(parts, fmt.Sprintf("the column name %s… is %d characters, and SQL Server takes at most %d",
			string([]rune(name)[:24]), nameLength(name), maxName))
	}
	return strings.Join(parts, "; ")
}

// CheckNames checks the extract's column names: no two may differ only by
// case, since a target's columns are matched ignoring case, and none may be
// longer than a SQL Server column name.
func CheckNames(names []string) error {
	var invalid InvalidNames
	sets := map[string]int{}
	var order [][]string
	for _, name := range names {
		key := strings.ToLower(name)
		i, seen := sets[key]
		if !seen {
			i = len(order)
			sets[key] = i
			order = append(order, nil)
		}
		order[i] = append(order[i], name)
		if nameLength(name) > maxName {
			invalid.TooLong = append(invalid.TooLong, name)
		}
	}
	for _, set := range order {
		if len(set) > 1 {
			invalid.SameIgnoringCase = append(invalid.SameIgnoringCase, set)
		}
	}
	if invalid.SameIgnoringCase == nil && invalid.TooLong == nil {
		return nil
	}
	return &invalid
}

// nameLength is a name's length as SQL Server counts it: UTF-16 units.
func nameLength(name string) int { return len(utf16.Encode([]rune(name))) }

// list writes names as "a, b and c".
func list(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}
