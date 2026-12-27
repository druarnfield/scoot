package numtext

// NoSettledFile says why nothing is read where some matching files are still
// within their settling time and every other is loaded, as a plan's note and
// a run's closing line both begin.
func NoSettledFile(loaded, settling int64) string {
	are := func(n int64) string {
		if n == 1 {
			return "1 is"
		}
		return Grouped(n) + " are"
	}
	switch {
	case loaded > 0:
		return "no new data file: of the " + Count(loaded+settling, "matching file") + " " + are(loaded) + " loaded and " + are(settling) + " still settling"
	case settling == 1:
		return "no settled data file: the 1 matching file is still settling"
	}
	return "no settled data file: the " + Count(settling, "matching file") + " are still settling"
}
