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

// rowsError is a failure of DuckDB's while it read the rows of a Parquet
// file. Its words may quote a value, such as a text that is not UTF-8, and
// they are quoted whole or left out, never read (ADR 0018).
type rowsError struct {
	// what is the failure, and said the same with DuckDB's words.
	what, said string
}

func (e *rowsError) Error() string { return e.said }

// Recorded is the failure as scoot's records keep it.
func (e *rowsError) Recorded() string {
	return e.what + "; DuckDB's words are in the run's log, and are not kept in scoot's records"
}
