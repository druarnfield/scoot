package xmla

// The parts of a read, for a build that measures where a read's time goes:
// one made with the build tag scoot_readsplit, which is the SSAS read
// floor's own (docs/maintainers/benchmarks.md) and no release's. Without
// the tag nothing is marked and nothing is heard: enter, leave and the
// heard functions are empty (split_off.go).

// Part is what the goroutine that reads a reply is doing.
type Part uint32

const (
	// PartOther is everything no other part names.
	PartOther Part = iota
	// PartWire is a read of the socket: waiting for the server's bytes, and
	// taking them.
	PartWire
	// PartUnseal is a sealed frame read and unsealed, its DIME records
	// with it.
	PartUnseal
	// PartDecompress is a compression block read and decompressed.
	PartDecompress
	// PartXML is a row read from the reply's text: its tags found, its
	// cells' text checked and unescaped. The caller of Rows.Next marks it.
	PartXML
	// PartValue is a cell's text read into its value.
	PartValue
	// PartCaller is the first number a caller has for parts of its own.
	PartCaller
)
