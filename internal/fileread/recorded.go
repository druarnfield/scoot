package fileread

// shapeError is a failure that names what a row taken for a header holds.
// Where the file came without its header those are values of a row, and
// scoot's records hold none (file sources spec #394, section 20), so it is
// worded twice.
type shapeError struct {
	// said is the whole of it, and recorded the same with no name from the
	// file.
	said, recorded string
}

func (e *shapeError) Error() string { return e.said }

// Recorded is the failure as scoot's records keep it. The whole of it is in
// the run's result and its log.
func (e *shapeError) Recorded() string {
	return e.recorded + "; the names are in the run's log, and are not kept in scoot's records"
}
