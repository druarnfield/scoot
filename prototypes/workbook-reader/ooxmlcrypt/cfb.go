package ooxmlcrypt

import (
	"encoding/binary"
	"strings"
	"unicode/utf16"
)

// A reader of OLE compound files, [MS-CFB], as small as decryption needs: find
// a stream in the root storage by name and return its bytes. Everything read
// from the file is checked against the file's own length before it is used, so
// no allocation is larger than the file and no chain is walked twice.

const (
	sectEndOfChain = 0xFFFFFFFE
	sectFree       = 0xFFFFFFFF
	noEntry        = 0xFFFFFFFF
	dirEntrySize   = 128
	miniSectorSize = 64
	miniCutoff     = 4096

	typeStorage = 1
	typeStream  = 2
	typeRoot    = 5
)

var cfbMagic = [8]byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}

type compoundFile struct {
	file    []byte
	ss      int // sector size
	nsect   int // sectors in the file after the header; the last may be cut short
	fat     allocTable
	miniFAT allocTable
	dir     []byte
	root    dirEntry
	entries map[string]dirEntry // root storage's children, by upper-cased name
}

// allocTable is the FAT or the mini FAT: for each sector, the one after it.
type allocTable struct {
	kind string
	next []uint32
}

type dirEntry struct {
	name               string
	typ                byte
	left, right, child uint32
	start              uint32
	size               uint64
}

func ceilDiv(a, b int) int { return (a + b - 1) / b }

func openCompoundFile(file []byte) (*compoundFile, error) {
	if !IsCFB(file) {
		return nil, damaged("compound file: the file does not begin with the compound-file signature")
	}
	if len(file) < 512 {
		return nil, damaged("compound file: the header is cut short at %d of 512 bytes", len(file))
	}
	le := binary.LittleEndian
	c := &compoundFile{file: file, fat: allocTable{kind: "FAT"}, miniFAT: allocTable{kind: "mini FAT"}}
	major, shift := le.Uint16(file[26:]), le.Uint16(file[30:])
	switch {
	case major == 3 && shift == 9, major == 4 && shift == 12:
		c.ss = 1 << shift
	default:
		return nil, damaged("compound file: header gives version %d with sector shift %d; only 3 with 9 and 4 with 12 exist", major, shift)
	}
	if s := le.Uint16(file[32:]); s != 6 {
		return nil, damaged("compound file: header gives mini sector shift %d, not 6", s)
	}
	if v := le.Uint32(file[56:]); v != miniCutoff {
		return nil, damaged("compound file: header gives mini stream cutoff %d, not 4096", v)
	}
	if len(file) > c.ss {
		c.nsect = ceilDiv(len(file)-c.ss, c.ss)
	}
	if err := c.loadFAT(); err != nil {
		return nil, err
	}

	chain, err := c.chain("directory", c.fat, le.Uint32(file[48:]), -1)
	if err != nil {
		return nil, err
	}
	for _, s := range chain {
		c.dir = append(c.dir, c.sector(s)...)
	}
	if chain, err = c.chain("mini FAT", c.fat, le.Uint32(file[60:]), -1); err != nil {
		return nil, err
	}
	for _, s := range chain {
		c.miniFAT.next = appendUint32s(c.miniFAT.next, c.sector(s))
	}
	return c, c.loadRoot()
}

// sector returns sector n, which the caller has checked to be below nsect. The
// file's last sector may be shorter than the rest: real writers leave it so.
func (c *compoundFile) sector(n uint32) []byte {
	off := (int(n) + 1) * c.ss
	return c.file[off:min(off+c.ss, len(c.file))]
}

func appendUint32s(dst []uint32, b []byte) []uint32 {
	for ; len(b) >= 4; b = b[4:] {
		dst = append(dst, binary.LittleEndian.Uint32(b))
	}
	return dst
}

// loadFAT reads as much of the FAT as describes sectors the file really has.
func (c *compoundFile) loadFAT() error {
	le := binary.LittleEndian
	perSector := c.ss / 4
	declared := le.Uint32(c.file[44:])
	want := ceilDiv(c.nsect, perSector)
	if int64(declared) < int64(want) {
		want = int(declared)
	}
	fat := make([]uint32, 0, want*perSector)

	list := c.file[76:512] // the first 109 FAT sector numbers
	next := le.Uint32(c.file[68:])
	seen := make([]bool, c.nsect)
	for n := 0; n < want; n++ {
		if len(list) == 0 {
			if int64(next) >= int64(c.nsect) {
				return damaged("compound file: the list of FAT sectors ends after %d of %d (next DIFAT sector %#x is not in the file)", n, declared, next)
			}
			if seen[next] {
				return damaged("compound file: DIFAT chain loops at sector %d", next)
			}
			seen[next] = true
			b := c.sector(next)
			if len(b) < c.ss {
				return damaged("compound file: DIFAT sector %d is cut short", next)
			}
			list, next = b[:c.ss-4], le.Uint32(b[c.ss-4:])
		}
		s := le.Uint32(list)
		list = list[4:]
		if int64(s) >= int64(c.nsect) {
			return damaged("compound file: FAT sector %d of %d is given as sector %#x, but the file holds %d sectors", n+1, declared, s, c.nsect)
		}
		b := c.sector(s)
		if len(b) < c.ss {
			return damaged("compound file: FAT sector %d of %d (sector %d) is cut short", n+1, declared, s)
		}
		fat = appendUint32s(fat, b)
	}
	c.fat.next = fat[:min(len(fat), c.nsect)]
	return nil
}

// chain follows a chain through a table from start. A
// limit of 0 or more stops after that many sectors, and a chain that ends
// sooner is an error; a limit of -1 follows it to its end. The table never has
// more entries than the file has room for, so neither has the result.
func (c *compoundFile) chain(what string, t allocTable, start uint32, limit int) ([]uint32, error) {
	var out []uint32
	if limit > 0 {
		out = make([]uint32, 0, min(limit, len(t.next)))
	}
	seen := make([]bool, len(t.next))
	for s := start; limit < 0 || len(out) < limit; s = t.next[s] {
		if s == sectEndOfChain || (s == sectFree && limit < 0 && len(out) == 0) {
			if limit >= 0 {
				return nil, damaged("compound file: %s: %s chain ends after %d of %d sectors", what, t.kind, len(out), limit)
			}
			return out, nil
		}
		if int64(s) >= int64(len(t.next)) {
			return nil, damaged("compound file: %s: %s chain leads to sector %d after %d sectors, but the file has room for only %d", what, t.kind, s, len(out), len(t.next))
		}
		if seen[s] {
			return nil, damaged("compound file: %s: %s chain loops at sector %d", what, t.kind, s)
		}
		seen[s] = true
		out = append(out, s)
	}
	return out, nil
}

func (c *compoundFile) entry(id uint32) (dirEntry, error) {
	var e dirEntry
	if int64(id) >= int64(len(c.dir)/dirEntrySize) {
		return e, damaged("compound file: directory entry %#x does not exist; there are %d", id, len(c.dir)/dirEntrySize)
	}
	le := binary.LittleEndian
	b := c.dir[int(id)*dirEntrySize:][:dirEntrySize]
	n := le.Uint16(b[64:])
	if n < 2 || n > 64 || n%2 != 0 {
		return e, damaged("compound file: directory entry %d has a name of %d bytes", id, n)
	}
	u := make([]uint16, n/2-1)
	for i := range u {
		u[i] = le.Uint16(b[2*i:])
	}
	e = dirEntry{
		name: string(utf16.Decode(u)), typ: b[66],
		left: le.Uint32(b[68:]), right: le.Uint32(b[72:]), child: le.Uint32(b[76:]),
		start: le.Uint32(b[116:]), size: le.Uint64(b[120:]),
	}
	if c.ss == 512 {
		e.size &= 0xFFFFFFFF // [MS-CFB] 2.6.1: the high half may be garbage in version 3
	}
	return e, nil
}

// loadRoot lists the root storage's children. It walks the tree the entries
// form, so a deleted entry, or one inside another storage, is not found.
func (c *compoundFile) loadRoot() (err error) {
	if c.root, err = c.entry(0); err != nil {
		return err
	}
	if c.root.typ != typeRoot {
		return damaged("compound file: directory entry 0 has type %d; it is not the root", c.root.typ)
	}
	c.entries = map[string]dirEntry{}
	seen := make([]bool, len(c.dir)/dirEntrySize)
	for todo := []uint32{c.root.child}; len(todo) > 0; {
		id := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		if id == noEntry {
			continue
		}
		e, err := c.entry(id)
		if err != nil {
			return err
		}
		if seen[id] {
			return damaged("compound file: directory tree loops at entry %d", id)
		}
		seen[id] = true
		if e.typ != typeStorage && e.typ != typeStream {
			return damaged("compound file: directory entry %d has type %d; it is neither a stream nor a storage", id, e.typ)
		}
		key := strings.ToUpper(e.name)
		if _, dup := c.entries[key]; dup {
			return damaged("compound file: two entries are named %q", e.name)
		}
		c.entries[key] = e
		todo = append(todo, e.left, e.right)
	}
	return nil
}

func (c *compoundFile) has(name string) bool {
	e, ok := c.entries[strings.ToUpper(name)]
	return ok && e.typ == typeStream
}

// anyEntryNamed looks at every directory entry, in whatever storage.
func (c *compoundFile) anyEntryNamed(name string) bool {
	for i := 0; i < len(c.dir)/dirEntrySize; i++ {
		if e, err := c.entry(uint32(i)); err == nil && strings.EqualFold(e.name, name) {
			return true
		}
	}
	return false
}

// stream returns a copy of the bytes of a stream in the root storage.
func (c *compoundFile) stream(name string) ([]byte, error) {
	e := c.entries[strings.ToUpper(name)]
	if e.size >= miniCutoff {
		return c.readSectors(name, e.start, e.size)
	}
	return c.readMini(name, e.start, int(e.size))
}

func (c *compoundFile) readSectors(what string, start uint32, size uint64) ([]byte, error) {
	if size > uint64(c.nsect)*uint64(c.ss) {
		return nil, damaged("compound file: %s claims %d bytes, but the whole file holds %d", what, size, len(c.file))
	}
	chain, err := c.chain(what, c.fat, start, ceilDiv(int(size), c.ss))
	if err != nil {
		return nil, err
	}
	out := make([]byte, 0, size)
	for i, s := range chain {
		want := min(c.ss, int(size)-len(out))
		b := c.sector(s)
		if len(b) < want {
			return nil, damaged("compound file: %s: the file ends inside sector %d (part %d of %d)", what, s, i+1, len(chain))
		}
		out = append(out, b[:want]...)
	}
	return out, nil
}

func (c *compoundFile) readMini(what string, start uint32, size int) ([]byte, error) {
	chain, err := c.chain(what, c.miniFAT, start, ceilDiv(size, miniSectorSize))
	if err != nil {
		return nil, err
	}
	mini, err := c.readSectors("mini stream", c.root.start, c.root.size)
	if err != nil {
		return nil, err
	}
	out := make([]byte, 0, size)
	for _, s := range chain {
		want := min(miniSectorSize, size-len(out))
		off := int(s) * miniSectorSize
		if off+want > len(mini) {
			return nil, damaged("compound file: %s: mini sector %d lies beyond the mini stream's %d bytes", what, s, len(mini))
		}
		out = append(out, mini[off:off+want]...)
	}
	return out, nil
}
