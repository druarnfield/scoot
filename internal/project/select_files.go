package project

import (
	"fmt"
	"slices"

	"github.com/druarnfield/scoot/internal/filepattern"
)

// SelectFiles picks data files by what --file of `scoot files` was given
// (file sources spec #394, section 21): each value is the exact name of one
// of the files, or else a file pattern. The names picked are in the order
// they came in, each once, and unmatched are the values that picked none.
//
// A pattern here is an operator's own: it also takes a name that the
// pipeline's pattern would pass over as hidden, and one that a name part can
// be read from in more than one way. The error is of a value that is neither
// a name nor a pattern.
func SelectFiles(asked, names []string) (picked, unmatched []string, err error) {
	taken := map[string]bool{}
	for _, value := range asked {
		if slices.Contains(names, value) {
			taken[value] = true
			continue
		}
		pattern, err := filepattern.Parse(value)
		if err != nil {
			return nil, nil, fmt.Errorf("--file %w", err)
		}
		found := false
		for _, name := range names {
			if pattern.Match(name).Fit != filepattern.No {
				taken[name], found = true, true
			}
		}
		if !found {
			unmatched = append(unmatched, value)
		}
	}
	for _, name := range names {
		if taken[name] {
			picked = append(picked, name)
		}
	}
	return picked, unmatched, nil
}
