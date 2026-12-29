package source

import "time"

// ListingTime is a data file's modified time as the list of loaded files
// keeps it (file sources spec #394, section 23): in UTC, to 100 nanoseconds.
// A listing is compared with a recorded one as this gives them both.
func ListingTime(t time.Time) time.Time { return t.UTC().Truncate(100 * time.Nanosecond) }
