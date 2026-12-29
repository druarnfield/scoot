package fileread

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/klauspost/compress/zstd"
)

// A CSV data file's text as scoot reads it itself: decompressed by the
// file's ending, its byte-order mark dropped, and decoded from its encoding
// into UTF-8, every byte checked.

// text is an open data file's text in UTF-8.
type text struct {
	io.Reader
	close func()
	// plain, when set, is the file itself, whose bytes from mark on are the
	// text as it stands: it is not compressed and is declared UTF-8, so it
	// can be cut where it lies. Its bytes are then checked by whoever reads
	// them there.
	plain *os.File
	mark  int64
}

// headBytes is how much of a file is looked at to tell its byte order.
const headBytes = 64 << 10

// openText opens a data file. Its errors, and those of reading it, are
// worded to follow the file's name.
func openText(file DataFile, encoding string) (*text, error) {
	f, err := os.Open(file.Path)
	if err != nil {
		return nil, fmt.Errorf("could not be opened: %w", pathless(err))
	}
	out := &text{close: func() { f.Close() }}
	raw := bufio.NewReaderSize(f, headBytes)
	in := raw
	// A file of no bytes is empty whatever its name's ending says.
	if _, err := raw.Peek(1); err != io.EOF {
		switch compression(file.Name) {
		case "gzip":
			unzip, err := gzip.NewReader(raw)
			if err != nil {
				f.Close()
				return nil, damaged(err)
			}
			in = bufio.NewReaderSize(damage{unzip}, headBytes)
		case "zstd":
			unzip, err := zstd.NewReader(raw, zstd.WithDecoderConcurrency(1))
			if err != nil {
				f.Close()
				return nil, damaged(err)
			}
			out.close = func() { unzip.Close(); f.Close() }
			in = bufio.NewReaderSize(damage{unzip}, headBytes)
		}
	}
	var decode decoding
	bigEndian := false
	switch encoding {
	case EncodingLatin1:
		decode = fromLatin1
	case EncodingWindows1252:
		decode = fromWindows1252
	case EncodingUTF16:
		// What cannot be read of the head is met again by the reading.
		head, _ := in.Peek(headBytes)
		switch {
		case bytes.HasPrefix(head, []byte{0xff, 0xfe}):
			_, _ = in.Discard(2)
		case bytes.HasPrefix(head, []byte{0xfe, 0xff}):
			_, _ = in.Discard(2)
			bigEndian = true
		case highBytesFirst(head):
			out.close()
			return nil, errors.New("could not be read: it is UTF-16 with the high byte of each character first (big-endian) and has no byte-order mark, " +
				"which scoot does not read: have it written as UTF-8, or with a byte-order mark")
		}
		decode = fromUTF16(bigEndian)
	default:
		if head, _ := in.Peek(3); bytes.Equal(head, []byte("\xef\xbb\xbf")) {
			_, _ = in.Discard(3)
			out.mark = 3
		}
		if in == raw {
			out.plain = f
		}
		decode = fromUTF8
	}
	out.Reader = &decoder{from: in, decode: decode, buf: make([]byte, headBytes)}
	return out, nil
}

// highBytesFirst says that the start of a UTF-16 file with no byte-order
// mark is big-endian. A line break tells: read the wrong way round it is
// U+0A00, which is no character. Where the start holds none, most of a CSV
// file's delimiters, digits and quotes are characters below 256, whose high
// byte is 0.
func highBytesFirst(head []byte) bool {
	first, second := 0, 0
	for i := 0; i+1 < len(head); i += 2 {
		switch {
		case head[i] == '\n' && head[i+1] == 0:
			return false
		case head[i] == 0 && head[i+1] == '\n':
			return true
		case head[i] == 0:
			first++
		case head[i+1] == 0:
			second++
		}
	}
	return first > second
}

// errDamaged is a compressed file that cannot be decompressed to its end.
type errDamaged struct{ err error }

func (e errDamaged) Error() string {
	return fmt.Sprintf("is damaged or cut short, or is not compressed as its name's ending says: %v", e.err)
}

func damaged(err error) error {
	var in *os.PathError
	if errors.As(err, &in) {
		return fmt.Errorf("could not be read: %w", in.Err)
	}
	return errDamaged{err}
}

// damage words the errors of a decompressor.
type damage struct{ from io.Reader }

func (d damage) Read(p []byte) (int, error) {
	n, err := d.from.Read(p)
	if err != nil && err != io.EOF {
		err = damaged(err)
	}
	return n, err
}

// errEncoding is a byte that is not in the file's encoding, worded to follow
// the record it is in.
type errEncoding string

func (e errEncoding) Error() string { return string(e) }

// decoding turns bytes of an encoding into UTF-8: it says how much of to it
// filled and how much of from it took. It takes all it can. What it leaves
// is the start of a character that is not all there, and last says that no
// more is coming.
type decoding func(to, from []byte, last bool) (filled, took int, err error)

// decoder reads a file's bytes as UTF-8.
type decoder struct {
	from   io.Reader
	decode decoding
	buf    []byte
	raw    []byte // read into buf and not yet decoded
	end    error  // why no more is read
}

// Read fills p, which has room for one character at least. A fault is given
// only once every character before it is.
func (d *decoder) Read(p []byte) (int, error) {
	for {
		if d.end == nil && len(d.raw) < utf8.UTFMax {
			kept := copy(d.buf, d.raw)
			n, err := d.from.Read(d.buf[kept:])
			d.raw, d.end = d.buf[:kept+n], err
		}
		filled, took, err := d.decode(p, d.raw, d.end == io.EOF)
		d.raw = d.raw[took:]
		switch {
		case filled > 0:
			return filled, nil
		case err != nil:
			return 0, err
		case d.end != nil:
			return 0, d.end
		}
	}
}

func fromUTF8(to, from []byte, last bool) (int, int, error) {
	n := copy(to, from)
	if utf8.Valid(to[:n]) {
		return n, n, nil
	}
	for at := 0; at < n; {
		r, size := utf8.DecodeRune(from[at:n])
		if r == utf8.RuneError && size == 1 {
			if !utf8.FullRune(from[at:n]) && (n < len(from) || !last) {
				return at, at, nil // the rest of it is still to come
			}
			return at, at, notUTF8(from[at])
		}
		at += size
	}
	return n, n, nil
}

// notUTF8 is a byte that no UTF-8 has where it stands.
func notUTF8(b byte) errEncoding {
	return errEncoding(fmt.Sprintf("holds the byte 0x%02x, which is not UTF-8 where it stands%s", b, hint(b)))
}

// firstNotUTF8 is where the first byte of a text is that is not UTF-8, or
// -1 when all of it is. The text is whole: a character cut short at its end
// is not one.
func firstNotUTF8(text []byte) int {
	if utf8.Valid(text) {
		return -1
	}
	at := 0
	for {
		r, size := utf8.DecodeRune(text[at:])
		if r == utf8.RuneError && size == 1 {
			return at
		}
		at += size
	}
}

// hint says what a byte that no UTF-8 holds is likely to mean.
func hint(b byte) string {
	if b == 0xfe || b == 0xff {
		return ": where the file is UTF-16, declare encoding: utf-16"
	}
	if b >= 0x80 && b < 0xa0 {
		// No character of Latin-1 a file holds: a euro sign or a curly quote.
		return ": where the file is Windows-1252, as Excel on Windows saves one, declare encoding: windows-1252"
	}
	return ": where the file is Latin-1, declare encoding: latin-1, or encoding: windows-1252 where Excel on Windows saved it"
}

func fromLatin1(to, from []byte, _ bool) (int, int, error) {
	return fromOneByte(to, from, nil)
}

// windows1252 are the characters Windows-1252 has from 0x80 to 0x9f, where
// Latin-1 has control characters; 0 for the five bytes it gives none.
var windows1252 = [32]rune{
	0x20ac, 0, 0x201a, 0x0192, 0x201e, 0x2026, 0x2020, 0x2021, 0x02c6, 0x2030, 0x0160, 0x2039, 0x0152, 0, 0x017d, 0,
	0, 0x2018, 0x2019, 0x201c, 0x201d, 0x2022, 0x2013, 0x2014, 0x02dc, 0x2122, 0x0161, 0x203a, 0x0153, 0, 0x017e, 0x0178,
}

func fromWindows1252(to, from []byte, _ bool) (int, int, error) {
	return fromOneByte(to, from, &windows1252)
}

// fromOneByte decodes an encoding of one byte a character that is Latin-1
// but for the bytes from 0x80 to 0x9f: high gives those their characters,
// and nil is Latin-1 itself, which has none there that a file holds.
func fromOneByte(to, from []byte, high *[32]rune) (int, int, error) {
	filled := 0
	for at, b := range from {
		switch {
		case filled+utf8.UTFMax > len(to):
			return filled, at, nil
		case b < 0x80:
			to[filled] = b
			filled++
		case b >= 0xa0:
			filled += utf8.EncodeRune(to[filled:], rune(b))
		case high == nil:
			// Windows-1252 has a euro sign or a curly quote here. Latin-1
			// has control characters, and DuckDB's reader refuses the byte.
			return filled, at, errEncoding(fmt.Sprintf("holds the byte 0x%02x, which is no character in Latin-1: where the file is Windows-1252, as Excel on Windows saves one, declare encoding: windows-1252", b))
		case high[b-0x80] == 0:
			return filled, at, errEncoding(fmt.Sprintf("holds the byte 0x%02x, which is no character in Windows-1252", b))
		default:
			filled += utf8.EncodeRune(to[filled:], high[b-0x80])
		}
	}
	return filled, len(from), nil
}

func fromUTF16(bigEndian bool) decoding {
	high, low := 1, 0
	if bigEndian {
		high, low = 0, 1
	}
	return func(to, from []byte, last bool) (filled, at int, err error) {
		for len(from)-at >= 2 && filled+utf8.UTFMax <= len(to) {
			r := rune(from[at+high])<<8 | rune(from[at+low])
			size := 2
			if utf16.IsSurrogate(r) {
				if len(from)-at < 4 {
					break
				}
				r = utf16.DecodeRune(r, rune(from[at+2+high])<<8|rune(from[at+2+low]))
				if size = 4; r == utf8.RuneError {
					return filled, at, errEncoding("holds half of a surrogate pair, which is no character in UTF-16")
				}
			}
			filled += utf8.EncodeRune(to[filled:], r)
			at += size
		}
		if last && filled == 0 && at < len(from) && len(to) >= utf8.UTFMax {
			return filled, at, errEncoding("ends in part of a character of UTF-16")
		}
		return filled, at, nil
	}
}
