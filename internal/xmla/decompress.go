package xmla

// The decode stage of a compressed message ([MS-SSAS] 2.1.4 and 3.2.5).

import "errors"

// decompress returns the original bytes of a compressed message.
//
// message is the whole of a message's data once the layers below compression
// are gone: the compression data blocks of [MS-SSAS] 2.1.4, one after
// another, and nothing else. No DIME record and no encryption data block is
// in it.
//
// The result is what the blocks decompress to by the algorithm of
// [MS-SSAS] 3.2.5, joined in the order of the blocks. A message the function
// does not read gives an error and no bytes.
//
// This is the interface testdata/documents/README.md hands to the author of
// the documents' cases, as Decompress. A change to it goes to that author
// too.
func decompress(message []byte) ([]byte, error) {
	return nil, errors.New("xmla: the decompressor is not built yet")
}
