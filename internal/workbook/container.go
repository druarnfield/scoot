package workbook

// container.go: the zip. A part is found by its name whatever the case of
// its letters, unpacked here and checked here: its size against the size
// the zip declares for it and its bytes against the zip's checksum, which
// is known only at the part's end.

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"errors"
	"fmt"
	"hash"
	"hash/crc32"
	"io"
	"strings"
)

// Book is an open workbook.
type Book struct {
	// File is the workbook, as it was named to Open or Read.
	File string
	// Date1904 says the workbook counts its dates from 1904, not from 1900.
	Date1904 bool
	// Strict says the workbook is strict Open XML.
	Strict bool
	Sheets []Sheet
	Names  []DefinedName

	closer io.Closer
	parts  map[string]*zip.File // by exact name
	lower  map[string][]*zip.File
	lim    Limits
	how    reading
	sst    sharedStrings
	// formats are the number formats of the cell styles, by a cell's style
	// number; nil when the workbook has no styles part.
	formats []*Format
	// ahead holds each sheet's layout that Layout read before its rows.
	ahead map[int]*Layout
}

// readThrough opens a workbook whose cells are read through the reading
// given: the tokenizer, or in the tests the reading through encoding/xml.
func readThrough(file string, r io.ReaderAt, size int64, o Options, how reading) (*Book, error) {
	if err := byName(file); err != nil {
		return nil, err
	}
	b := &Book{File: file, lim: o.Limits, how: how, ahead: map[int]*Layout{}}
	if b.lim.Sheet == 0 {
		b.lim.Sheet = DefaultLimits.Sheet
	}
	if b.lim.SharedStrings == 0 {
		b.lim.SharedStrings = DefaultLimits.SharedStrings
	}
	if b.lim.Encrypted == 0 {
		b.lim.Encrypted = DefaultLimits.Encrypted
	}
	compound, err := sniff(r, size)
	if err != nil {
		return nil, b.errAt("", "", err)
	}
	if compound {
		// An encrypted workbook is a zip inside a compound file: it is
		// decrypted into memory, and read from there.
		opened, err := unlocked(r, size, o.Password, b.lim.Encrypted)
		if err != nil {
			return nil, b.errAt("", "", err)
		}
		r, size = bytes.NewReader(opened), int64(len(opened))
	}
	z, err := zip.NewReader(r, size)
	if errors.Is(err, zip.ErrFormat) {
		return nil, b.errAt("", "", fmt.Errorf("%w: the zip has no directory, so the file is cut short", ErrNotWorkbook))
	}
	if err != nil {
		return nil, b.errAt("", "", fmt.Errorf("the zip's directory cannot be read: %w", err))
	}
	b.parts, b.lower = map[string]*zip.File{}, map[string][]*zip.File{}
	for _, zf := range z.File {
		name := strings.TrimPrefix(strings.ReplaceAll(zf.Name, `\`, "/"), "/")
		if _, dup := b.parts[name]; dup {
			return nil, b.errAt(name, "", errors.New("the zip holds two parts of this name"))
		}
		b.parts[name] = zf
		b.lower[strings.ToLower(name)] = append(b.lower[strings.ToLower(name)], zf)
	}
	if err := b.readWorkbook(); err != nil {
		return nil, err
	}
	return b, nil
}

// Close gives up the workbook's file, where Open opened one.
func (b *Book) Close() error {
	if b.closer != nil {
		return b.closer.Close()
	}
	return nil
}

// errAt makes a failure of the reader, naming the part and the place. One
// that is the reader's already is left as it is.
func (b *Book) errAt(part, place string, err error) error {
	var e *Error
	if errors.As(err, &e) {
		return err
	}
	return &Error{File: b.File, Part: part, Place: place, Err: err}
}

// errIn is errAt for a part that belongs to a sheet.
func (b *Book) errIn(sheet int, part, place string, err error) error {
	var e *Error
	if errors.As(err, &e) {
		return err
	}
	return &Error{File: b.File, Sheet: b.Sheets[sheet].Name, Part: part, Place: place, Err: err}
}

var errNoPart = errors.New("the part is named and is not in the zip")

// find gives a part by name, whatever the case of its letters.
func (b *Book) find(name string) (*zip.File, error) {
	if zf, ok := b.parts[name]; ok {
		return zf, nil
	}
	switch l := b.lower[strings.ToLower(name)]; len(l) {
	case 0:
		return nil, errNoPart
	case 1:
		return l[0], nil
	}
	return nil, errors.New("several parts have this name in other cases, and none exactly")
}

func (b *Book) has(name string) bool {
	_, err := b.find(name)
	return err == nil
}

// open gives a part's bytes unpacked, refusing one that the zip says would
// unpack past the limit. What the zip says is a true bound: the part fails
// if it unpacks to more or to less, and if its checksum does not match
// when its end is reached. what names the part in the message.
func (b *Book) open(name string, limit uint64, what string) (io.Reader, error) {
	zf, err := b.find(name)
	if err != nil {
		return nil, err
	}
	if zf.UncompressedSize64 > limit {
		return nil, fmt.Errorf("%s would unpack to %d bytes, %w of %d", what, zf.UncompressedSize64, ErrOverLimit, limit)
	}
	if zf.Flags&1 != 0 {
		return nil, errors.New("the part is encrypted inside the zip, which no spreadsheet writer does")
	}
	raw, err := zf.OpenRaw()
	if err != nil {
		return nil, err
	}
	p := &part{size: zf.UncompressedSize64, want: zf.CRC32, sum: crc32.NewIEEE()}
	switch zf.Method {
	case zip.Store:
		p.r = raw
	case zip.Deflate:
		p.r = flate.NewReader(raw)
	default:
		return nil, fmt.Errorf("the part is packed by method %d, which no spreadsheet writer uses", zf.Method)
	}
	return p, nil
}

// part unpacks one part and checks it as it goes.
type part struct {
	r    io.Reader
	size uint64 // what the zip declares
	read uint64
	want uint32
	sum  hash.Hash32
	err  error
}

func (p *part) Read(b []byte) (int, error) {
	if p.err != nil {
		return 0, p.err
	}
	n, err := p.r.Read(b)
	p.read += uint64(n)
	if p.read > p.size {
		p.err = fmt.Errorf("the part unpacks to more than the %d bytes the zip declares", p.size)
		return 0, p.err
	}
	p.sum.Write(b[:n])
	switch {
	case err == nil:
		return n, nil
	case err != io.EOF:
		p.err = fmt.Errorf("the part cannot be unpacked after %d bytes: %w", p.read, err)
	case p.read != p.size:
		p.err = fmt.Errorf("the part ends after %d bytes, where the zip declares %d", p.read, p.size)
	case p.sum.Sum32() != p.want:
		p.err = errors.New("the part's checksum does not match the zip's")
	default:
		p.err = io.EOF
	}
	// What was read is handed on first, so that a failure at the part's end
	// is met where it stands: after everything before it.
	if n > 0 {
		return n, nil
	}
	return 0, p.err
}
