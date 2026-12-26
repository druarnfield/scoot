package definition

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// memberCaption is the member property that is the member's own name: its
// column takes the level's name alone.
const memberCaption = "MEMBER_CAPTION"

// ShortSSASName is the target column name of a server's column name, by the
// fixed rule of the SSAS spec #123, section 10. It is computed from that
// name alone, so a column keeps its name whatever else a statement returns.
// A name that fits none of the rule's forms is kept as it is.
func ShortSSASName(server string) string {
	open := strings.IndexByte(server, '[')
	if open < 0 {
		return server
	}
	parts, ok := bracketed(server[open:])
	if !ok {
		return server
	}
	switch {
	case len(parts) == 1 && !strings.Contains(server[:open], "]"):
		// [alias] or Table[Column].
		return parts[0]
	case open > 0:
		return server
	case len(parts) == 2 && parts[0] == "Measures":
		return parts[1]
	case len(parts) == 4 && parts[3] == memberCaption:
		return parts[2]
	case len(parts) == 4:
		return parts[2] + " " + parts[3]
	}
	return server
}

// ServerSSASName is a server's column name whose target column name is this one
// with no rename: the name itself, or the measure of that name when the rule
// would shorten it.
func ServerSSASName(target string) string {
	if ShortSSASName(target) == target {
		return target
	}
	return "[Measures].[" + strings.ReplaceAll(target, "]", "]]") + "]"
}

// bracketed splits "[a].[b]" into its parts, in each of which a doubled
// closing bracket stands for one. It reports false for text that is not
// wholly such parts, or has an empty one.
func bracketed(s string) ([]string, bool) {
	var parts []string
	for {
		if !strings.HasPrefix(s, "[") {
			return nil, false
		}
		var part strings.Builder
		for s = s[1:]; ; {
			end := strings.IndexByte(s, ']')
			if end < 0 {
				return nil, false
			}
			part.WriteString(s[:end])
			s = s[end+1:]
			if !strings.HasPrefix(s, "]") {
				break
			}
			part.WriteByte(']')
			s = s[1:]
		}
		if part.Len() == 0 {
			return nil, false
		}
		parts = append(parts, part.String())
		if s == "" {
			return parts, true
		}
		if !strings.HasPrefix(s, ".") {
			return nil, false
		}
		s = s[1:]
	}
}

// MissingRenameColumns is the error for rename keys that are the name of no
// column the server returned.
type MissingRenameColumns struct {
	// Columns are the keys, as the file writes them, in name order.
	Columns []string
}

func (e *MissingRenameColumns) Error() string {
	return fmt.Sprintf("rename names %s, which the server does not return", list(e.Columns))
}

// NameCollision is one target column name that several server columns came
// to have.
type NameCollision struct {
	// Target is the name, as the first of the columns has it.
	Target string
	// Server are the columns' server names, in the server's order.
	Server []string
}

// NameCollisions is the error for server columns whose target column names
// are the same.
type NameCollisions struct {
	Names []NameCollision
}

func (e *NameCollisions) Error() string {
	parts := make([]string, len(e.Names))
	for i, c := range e.Names {
		parts[i] = fmt.Sprintf("%s would each be the column %s", list(c.Server), c.Target)
	}
	return strings.Join(parts, "; ")
}

// NameSSASColumns gives each server column its target column name, in the
// server's order: the one rename holds for the server's name, which a key
// matches exactly, or else the short name. The error is a
// *MissingRenameColumns when a key matches no column, and otherwise a
// *NameCollisions when columns come to have one name. A target's columns are
// matched ignoring case, so names that differ only by case are one. No
// longer name is made up to part them: it would rename a target's column
// when its statement gains another. Server names that are alike already and
// were not changed here are left to CheckNames.
func NameSSASColumns(server []string, rename map[string]string) ([]string, error) {
	var missing []string
	for _, key := range slices.Sorted(maps.Keys(rename)) {
		if !slices.Contains(server, key) {
			missing = append(missing, key)
		}
	}
	if missing != nil {
		return nil, &MissingRenameColumns{Columns: missing}
	}

	names := make([]string, len(server))
	sets := map[string][]int{} // the columns of each name, its case folded
	var order []string
	for i, from := range server {
		to, renamed := rename[from]
		if !renamed {
			to = ShortSSASName(from)
		}
		names[i] = to
		key := strings.ToLower(to)
		if sets[key] == nil {
			order = append(order, key)
		}
		sets[key] = append(sets[key], i)
	}

	var collisions []NameCollision
	for _, key := range order {
		set := sets[key]
		changed := slices.ContainsFunc(set, func(i int) bool { return names[i] != server[i] })
		if len(set) < 2 || !changed {
			continue
		}
		c := NameCollision{Target: names[set[0]]}
		for _, i := range set {
			c.Server = append(c.Server, server[i])
		}
		collisions = append(collisions, c)
	}
	if collisions != nil {
		return nil, &NameCollisions{Names: collisions}
	}
	return names, nil
}
