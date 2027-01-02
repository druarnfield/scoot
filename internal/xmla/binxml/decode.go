package binxml

// decode is the decoder, which is not built yet: the interface and the tree
// came first (the SSAS reader spec #581, Testing Decisions, "The interface
// and the tree's description come first"). Until it is built every document
// is refused.
func decode([]byte) (*Document, error) {
	return nil, &Error{Offset: 0, Reason: "the decoder is not built yet"}
}
