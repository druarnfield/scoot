package xmla

// The decode stage of a compressed message: the compression data blocks of
// [MS-SSAS] 2.1.4, and the decompression algorithm of 3.2.5.
//
// What the documents leave open is read as SSAS 2022 was seen to send it
// (spec #581, section 4): a block whose two sizes are equal is stored, and a
// block's end is where its compressed size says. Any other block is
// compressed data, one that is larger compressed than original included,
// and its data ends where its original size is reached, or four bytes after
// when its last flag word was used up. docs/maintainers/where-ssas-departs-from-its-documents.md records
// each place the server and the documents part.

import (
	"bytes"
	"encoding/binary"
	"io"
)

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
	var out bytes.Buffer
	if _, err := io.Copy(&out, &blockReader{r: bytes.NewReader(message)}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

const (
	blockHeaderLen = 8

	// blockMax is the most a block may say its original size is. The
	// documents give the field 32 bits and no limit; SSAS 2022 was never
	// seen to put more than 65,535 bytes in a block.
	blockMax = 16 << 20

	// blockUsual is the buffer a block is given before any of it is read:
	// the most SSAS 2022 sends in one. A larger block grows its buffers as
	// its bytes arrive, so that a size read from the wire allocates nothing
	// ahead of them.
	blockUsual = 0xFFFF
)

// blockReader is the decode stage of a compressed message: it reads
// compression data blocks from r, the message's data below compression, and
// gives their original bytes, holding one block at a time.
//
// A block it cannot read is a Response error that names the block, counted
// from 1. An error from r that is not io.EOF is passed on as it came. The
// first error is the end of the message: every later Read gives it again,
// and none goes on to the block after, which nothing on the wire would show
// to be out of place.
type blockReader struct {
	r   io.Reader
	n   int   // blocks read so far
	err error // what ended the message

	in   []byte // the block's data
	out  []byte // its original bytes
	rest []byte // those not yet handed out

	// traced, when set, is given each block's original bytes: the trace of a
	// compressed message.
	traced func(sent bool, plain []byte)
	// seen, when set, is given each block as it is read. Only tests set it.
	seen func(readBlock)
}

// readBlock is one compression data block as it was read, for the tests that
// record blocks from a server. The slices are valid only during the call.
type readBlock struct {
	N        int    // its place in its message, from 1
	Original int    // ORIGINAL_SIZE
	Data     []byte // DATA, COMPRESSED_SIZE bytes of it
	Plain    []byte // what it was read as
}

// reset starts the reader on the next message, whose data below compression
// is r.
func (b *blockReader) reset(r io.Reader) {
	b.r, b.n, b.rest, b.err = r, 0, nil, nil
}

func (b *blockReader) Read(p []byte) (int, error) {
	for len(b.rest) == 0 {
		if b.err == nil {
			was := enter(PartDecompress)
			b.err = b.next()
			leave(was)
		}
		if b.err != nil {
			return 0, b.err
		}
	}
	n := copy(p, b.rest)
	b.rest = b.rest[n:]
	return n, nil
}

// next reads one block and leaves its original bytes in rest.
func (b *blockReader) next() error {
	var h [blockHeaderLen]byte
	if n, err := readWhole(b.r, h[:]); err != nil {
		if err == io.EOF && n > 0 {
			return responseError("the message ends inside the header of compression block %d", b.n+1)
		}
		return err // io.EOF between blocks is the end of the message
	}
	b.n++
	original := int64(binary.LittleEndian.Uint32(h[0:]))
	compressed := int64(binary.LittleEndian.Uint32(h[4:]))
	// A block that is larger compressed than original is compressed data
	// like any other, as the documents have it (the owner's ruling of 2
	// January 2027 on the documents' cases). One was never seen from a
	// server, which stores a block that would grow.
	if original > blockMax || compressed > 2*blockMax {
		return responseError("compression block %d says %d bytes, %d compressed: more than %d bytes in one block, or twice that compressed, is not read", b.n, original, compressed, blockMax)
	}
	if err := b.fill(int(compressed)); err != nil {
		return err
	}
	if compressed == original {
		b.rest = b.in
	} else {
		if cap(b.out) == 0 {
			b.out = make([]byte, 0, blockUsual)
		}
		out, why := inflate(b.out[:0], int(original), b.in)
		if why != "" {
			return responseError("compression block %d (%d bytes, %d compressed) does not decompress: %s", b.n, original, compressed, why)
		}
		b.out, b.rest = out, out
	}
	if b.traced != nil && len(b.rest) > 0 {
		b.traced(false, b.rest)
	}
	if b.seen != nil {
		b.seen(readBlock{N: b.n, Original: int(original), Data: b.in, Plain: b.rest})
	}
	return nil
}

// fill reads the n bytes of a block's data into in, a piece at a time.
func (b *blockReader) fill(n int) error {
	b.in = b.in[:0]
	for len(b.in) < n {
		piece := min(n-len(b.in), blockUsual)
		if cap(b.in)-len(b.in) < piece {
			b.in = append(b.in, make([]byte, piece)...)[:len(b.in)]
		}
		got, err := readWhole(b.r, b.in[len(b.in):len(b.in)+piece])
		b.in = b.in[:len(b.in)+got]
		if err == io.EOF {
			return responseError("compression block %d says %d bytes compressed, and the message ends after %d of them", b.n, n, len(b.in))
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// inflate appends the size original bytes of one block's data to out, which
// is empty, by the algorithm of [MS-SSAS] 3.2.5: the loop ends when the
// output is whole. It returns why the data cannot be read, or "".
//
// The document does not look at what is left of the data then. Here the
// data must end there too, but for exactly four bytes after a flag word
// that is used up, which is what SSAS 2022 leaves (the owner's ruling of 2
// January 2027): a block has no checksum, and a block that said fewer
// original bytes than its data holds would be read short, with nothing to
// show that rows were missing.
//
// A match is copied in runs and not byte by byte (spec #581, section 4).
func inflate(out []byte, size int, in []byte) ([]byte, string) {
	var (
		flags      uint32
		flagBits   int
		haveNibble bool
		nibble     byte
		i          int
	)
	for len(out) < size {
		if flagBits == 0 {
			if len(in)-i < 4 {
				return nil, "the data ends before the original size is reached"
			}
			flags = binary.LittleEndian.Uint32(in[i:])
			i += 4
			flagBits = 32
			// A flag word of 32 literals, which is most of a block that
			// does not compress well.
			if flags == 0 && len(in)-i >= 32 && size-len(out) >= 32 {
				out = append(out, in[i:i+32]...)
				i += 32
				flagBits = 0
				continue
			}
		}
		flagBits--
		if flags&(1<<flagBits) == 0 {
			if i >= len(in) {
				return nil, "the data ends before the original size is reached"
			}
			out = append(out, in[i])
			i++
			continue
		}
		if len(in)-i < 2 {
			return nil, "the data ends inside a match"
		}
		word := int(binary.LittleEndian.Uint16(in[i:]))
		i += 2
		distance := word>>3 + 1
		length := word & 7
		if length == 7 {
			if !haveNibble {
				if i >= len(in) {
					return nil, "the data ends inside a match"
				}
				nibble = in[i]
				i++
				length = int(nibble & 15)
				haveNibble = true
			} else {
				length = int(nibble >> 4)
				haveNibble = false
			}
			if length == 15 {
				if i >= len(in) {
					return nil, "the data ends inside a match"
				}
				length = int(in[i])
				i++
				if length == 255 {
					if len(in)-i < 2 {
						return nil, "the data ends inside a match"
					}
					// The document takes 22 off and then adds 15 and 7.
					length = int(binary.LittleEndian.Uint16(in[i:])) - 22
					i += 2
				}
				length += 15
			}
			length += 7
		}
		length += 3
		if distance > len(out) {
			return nil, "a match starts before the block"
		}
		if length > size-len(out) {
			return nil, "a match runs past the original size"
		}
		// The match may run over its own output: each pass copies what is
		// there, which doubles until the length is met.
		from, at := len(out)-distance, len(out)
		if cap(out)-at < length {
			out = append(out, make([]byte, length)...)
		} else {
			out = out[:at+length]
		}
		for at < len(out) {
			at += copy(out[at:], out[from:at])
		}
	}
	// The flag word is begun as soon as the one before is full, so a block
	// whose last item fills a word ends with a word that has no item.
	if left := len(in) - i; left != 0 && (flagBits != 0 || left != 4) {
		return nil, "data is left after the original size is reached"
	}
	return out, ""
}
