package definition

import "strings"

// Report is the message of a failure that is of rows. It shows some of their
// values, and scoot's records hold no value of a row (file sources spec #394,
// section 20), so it is worded twice.
type Report struct {
	// Message is what the run's result and its log say.
	Message string
	// Recorded is the message as scoot's records keep it: the counts and the
	// columns, and no value. It is empty where Message shows none and is what
	// is kept.
	Recorded string
}

// notKept ends a message as scoot's records keep it.
const notKept = "; the values are in the run's log, and are not kept in scoot's records"

// reportOf is the report say words, given what stands where the values are:
// shown has them, and kept is what the records have in their place.
func reportOf(shown, kept string, say func(rows string) string) Report {
	r := Report{Message: say(shown)}
	if kept != shown {
		r.Recorded = say(kept) + notKept
	}
	return r
}

// keyIs names the columns of a merge key, where a message for scoot's records
// has no value of them.
func keyIs(key []string) string { return "the key is " + strings.Join(key, ", ") }
