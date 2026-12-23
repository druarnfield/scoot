package project

// PROTOTYPE (#258): throwaway.

import (
	"regexp"
	"strconv"
	"time"
)

// What two rows of one extract with one key do.
const (
	DuplicatesFail   = "fail"
	DuplicatesNewest = "newest"
)

var (
	overlapNumber = regexp.MustCompile(`^[1-9][0-9]*$`)
	overlapTime   = regexp.MustCompile(`^([1-9][0-9]{0,5}) (minute|hour|day)s?$`)
)

// ParseOverlap reads an overlap: a length of time, or else a number, which is
// returned as it is written.
func ParseOverlap(s string) (length time.Duration, number string, ok bool) {
	if overlapNumber.MatchString(s) {
		return 0, s, true
	}
	m := overlapTime.FindStringSubmatch(s)
	if m == nil {
		return 0, "", false
	}
	n, _ := strconv.Atoi(m[1])
	unit := map[string]time.Duration{"minute": time.Minute, "hour": time.Hour, "day": 24 * time.Hour}[m[2]]
	return time.Duration(n) * unit, "", true
}

// merge checks what goes with the strategy merge.
func (c check) merge(file *PipelineFile) {
	merge := file.Strategy == StrategyMerge
	switch {
	case merge && !file.seen["key"]:
		c.add(file.At("strategy"), "strategy: %s needs key, the list of columns that name one row", StrategyMerge)
	case merge && file.Has("key") && len(file.Key) == 0:
		c.add(file.At("key"), "key: at least one column is needed")
	case merge:
		c.columnList(file, "key", file.Key)
	}
	for _, name := range []string{"key", "overlap", "duplicate_keys"} {
		if !merge && file.seen[name] {
			c.add(file.At(name), "%s: only strategy %s takes %s", name, StrategyMerge, name)
		}
	}
	if !merge {
		return
	}
	if file.seen["overlap"] {
		if _, _, ok := ParseOverlap(file.Overlap); !ok {
			c.add(file.At("overlap"), "overlap: %q is not a length: write a number and minutes, hours or days, such as 2 hours, or a number alone for a watermark that is a number", file.Overlap)
		}
		if !file.seen["watermark"] {
			c.add(file.At("overlap"), "overlap: it is measured back from the watermark, and the pipeline declares none")
		}
	}
	if file.seen["duplicate_keys"] {
		switch file.DuplicateKeys {
		case DuplicatesFail:
		case DuplicatesNewest:
			if !file.seen["watermark"] {
				c.add(file.At("duplicate_keys"), "duplicate_keys: the newest row is the one with the greatest watermark, and the pipeline declares none")
			}
		default:
			c.add(file.At("duplicate_keys"), "duplicate_keys: %q is neither %s nor %s", file.DuplicateKeys, DuplicatesFail, DuplicatesNewest)
		}
	}
}
