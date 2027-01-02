package tablefunc

// The parts of the function's own side of a statement, in a build with the
// tag scoot_readsplit: the SSAS read floor's own, and no release's. Without
// the tag nothing is marked (split_off.go).
const (
	// PartDuckDB is DuckDB at its own work, the function not called.
	PartDuckDB uint32 = iota
	// PartWaiting is the function waiting for the reader's next batch.
	PartWaiting
	// PartCopying is a batch's vectors put into DuckDB's chunk.
	PartCopying
)
