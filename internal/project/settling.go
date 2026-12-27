package project

import (
	"regexp"
	"strconv"
	"time"
)

// The settling time of a pipeline that reads data files (ADR 0023; file
// sources spec #394, section 5): how long a file must have gone unmodified
// before a run reads it.

// SettledForSyntax is how a settling time is written: days, hours, minutes
// and seconds, in that order and at least one of them, each a whole number
// from 1 to 99,999 with its unit.
const SettledForSyntax = `^(` + settledDays + `(` + settledHours + `)?(` + settledMinutes + `)?(` + settledSeconds + `)?|` +
	settledHours + `(` + settledMinutes + `)?(` + settledSeconds + `)?|` + settledMinutes + `(` + settledSeconds + `)?|` + settledSeconds + `)$`

const (
	settledDays    = `[1-9][0-9]{0,4}d`
	settledHours   = `[1-9][0-9]{0,4}h`
	settledMinutes = `[1-9][0-9]{0,4}m`
	settledSeconds = `[1-9][0-9]{0,4}s`
)

var (
	settledForForm = regexp.MustCompile(SettledForSyntax)
	settledForPart = regexp.MustCompile(`([0-9]+)([dhms])`)
)

// parseSettledFor reads a settling time as a pipeline file writes it. False
// says it is not written as one is.
func parseSettledFor(written string) (time.Duration, bool) {
	if !settledForForm.MatchString(written) {
		return 0, false
	}
	units := map[string]time.Duration{"d": 24 * time.Hour, "h": time.Hour, "m": time.Minute, "s": time.Second}
	var total time.Duration
	for _, part := range settledForPart.FindAllStringSubmatch(written, -1) {
		// The most that can be written is under 300 years, which fits.
		count, err := strconv.Atoi(part[1])
		if err != nil {
			return 0, false
		}
		total += time.Duration(count) * units[part[2]]
	}
	return total, true
}

// SettledFor is the pipeline's settling time, and zero when it declares none.
// Validate has let it through.
func (p *Pipeline) SettledFor() time.Duration {
	settled, _ := parseSettledFor(p.File.SettledFor)
	return settled
}

// settledFor checks the settling time.
func (c check) settledFor(file *PipelineFile) {
	c.notEmpty(&file.Fields, "settled_for", file.SettledFor)
	if _, ok := parseSettledFor(file.SettledFor); !ok && file.SettledFor != "" {
		c.add(file.At("settled_for"), "settled_for: %q is not a duration: write whole numbers with their units, d, h, m and s, such as 15m or 1h30m", file.SettledFor)
	}
}
