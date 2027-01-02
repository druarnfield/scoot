package ssas

import "github.com/druarnfield/scoot/internal/xmla"

// The parts of a read this package marks, after the client's own
// (xmla.Part), in a build with the tag scoot_readsplit: the SSAS read
// floor's own, and no release's. Without the tag nothing is marked
// (split_off.go).
const (
	// PartBatch is a row's values set into the batch's columns.
	PartBatch = xmla.PartCaller + iota
	// PartHanding is a full batch handed to DuckDB: the reader waits here
	// while the queue between the two is full, and after its last row until
	// the DuckDB statement has ended.
	PartHanding
)
