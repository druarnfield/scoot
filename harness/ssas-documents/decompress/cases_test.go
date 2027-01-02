package decompress

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"

	"ssas-documents/xpress"
)

const raisedItems = 12

func TestCases(t *testing.T) {
	cases := Cases()
	name := regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	seen := map[string]bool{}
	seenBytes := map[string]string{}
	usedRaised := map[string]bool{}
	total := 0
	for _, c := range cases {
		if !name.MatchString(c.Name) {
			t.Errorf("%s: not a name of lower-case letters, digits and hyphens", c.Name)
		}
		if seen[c.Name] {
			t.Errorf("%s: name used twice", c.Name)
		}
		seen[c.Name] = true
		if other, ok := seenBytes[string(c.Compressed)]; ok {
			t.Errorf("%s: the same message as %s", c.Name, other)
		}
		seenBytes[string(c.Compressed)] = c.Name
		if c.Tries == "" || c.Rests == "" {
			t.Errorf("%s: nothing said of what it tries or rests on", c.Name)
		}
		for _, id := range c.Raised {
			usedRaised[id] = true
			var n int
			if _, err := fmt.Sscanf(id, "R%d", &n); err != nil || n < 1 || n > raisedItems {
				t.Errorf("%s: raised item %q is not one of R1..R%d", c.Name, id, raisedItems)
			}
		}
		if len(c.Compressed) > 1<<20 || len(c.Original) > 1<<20 {
			t.Errorf("%s: a file over 1 MiB", c.Name)
		}
		total += len(c.Compressed) + len(c.Original)

		// The algorithm of [MS-SSAS] 3.2.5, as package xpress has it.
		got, blocks, err := xpress.DecompressMessage(c.Compressed)
		if err != nil {
			t.Errorf("%s: %v", c.Name, err)
			continue
		}
		if !bytes.Equal(got, c.Original) {
			t.Errorf("%s: does not decompress to its original", c.Name)
		}
		if len(blocks) < 1 {
			t.Errorf("%s: a message of no blocks", c.Name)
		}
		if c.Check == nil {
			t.Errorf("%s: nothing checks that it holds what its name says", c.Name)
		} else if err := c.Check(blocks); err != nil {
			t.Errorf("%s: %v", c.Name, err)
		}
		// The same algorithm written a second time, in this file.
		got, err = second(c.Compressed, reader{})
		if err != nil || !bytes.Equal(got, c.Original) {
			t.Errorf("%s: the second decompressor disagrees (%v)", c.Name, err)
		}
	}
	if total > 8<<20 {
		t.Errorf("the cases are %d bytes together, over 8 MiB", total)
	}
	for i := 1; i <= raisedItems; i++ {
		if id := fmt.Sprintf("R%d", i); !usedRaised[id] {
			t.Errorf("no case rests on %s", id)
		}
	}
	t.Logf("%d cases, %d bytes", len(cases), total)
}

func TestCasesAreTheSameEachTime(t *testing.T) {
	a, b := Cases(), Cases()
	if len(a) != len(b) {
		t.Fatal("not the same number")
	}
	for i := range a {
		if a[i].Name != b[i].Name || !bytes.Equal(a[i].Compressed, b[i].Compressed) || !bytes.Equal(a[i].Original, b[i].Original) {
			t.Errorf("%s differs", a[i].Name)
		}
	}
}

func TestSoapRequest(t *testing.T) {
	// DATA_LENGTH of the record in [MS-SSAS] 4.1.2 is 316.
	if len(soapRequest) != 316 {
		t.Errorf("%d bytes, want 316", len(soapRequest))
	}
}

// reader is a decompressor written apart from package xpress, with switches
// that each make it wrong in one way a reader's author might be wrong. With
// no switch set it is the algorithm of [MS-SSAS] 3.2.5.
type reader struct {
	lowBitFirst     bool // flags taken from bit 0 up
	bigEndianFlags  bool // flag word read big-endian
	keepFlags       bool // flags left over are kept for the next block
	keepHalf        bool // a free half byte is kept for the next block
	eagerFlags      bool // reads the next flag word as soon as the last is used up
	storedIfEqual   bool // COMPRESSED_SIZE == ORIGINAL_SIZE means DATA is not compressed
	storedIfNotLess bool // COMPRESSED_SIZE >= ORIGINAL_SIZE means DATA is not compressed
	nextByRead      bool // the next header is where the algorithm stopped reading
	sizeWithHeader  bool // COMPRESSED_SIZE counts the 8 bytes of the header too
	allRead         bool // DATA must be read to its last byte
	blockCopy       bool // a match is copied as one piece, not byte by byte
	noSharing       bool // every long match reads a length byte of its own
	highHalfFirst   bool // the first long match takes the high half
	halfZeroIsNone  bool // "no half waiting" is kept as a zero value, not a flag
	wordBelow22     bool // [MS-XCA] 2.4.4: a 16-bit length below 22 is an error
	wordZeroIs32    bool // [MS-XCA] 2.4.4: a 16-bit length of 0 is followed by 32 bits
	wordNoMinus22   bool // forgets "DECREMENT Length by 22"
	byte255IsLength bool // a length byte of 255 is a length, not the sign of 16 bits
	offsetNoPlusOne bool // copies from Offset back, not Offset+1
	signedMatch     bool // the match's 16 bits are taken as signed
	bigEndianMatch  bool // the match's 16 bits are read big-endian
	bigEndianSizes  bool // the header's sizes are read big-endian
	max64K          bool // a block over 65,535 bytes is refused
	refuseEmpty     bool // a block of no bytes is refused
	xcaEnd          bool // [MS-XCA] 2.4.4: the block ends at a match flag with DATA used up
	lengthCapped    bool // a match's length is held in 16 bits
	flagsPerBlock8  bool // flag groups of 8, as LZNT1 has
	nibbleFromNext  bool // the high half is read from the byte at InputBufferIndex
}

var errBad = errors.New("bad block")

func second(msg []byte, o reader) (out []byte, err error) {
	defer func() {
		if recover() != nil { // any index out of range is a refusal
			out, err = nil, errBad
		}
	}()
	var (
		flags     uint32
		flagsLeft int
		half      = -1 // the waiting high half, or -1
	)
	u32 := func(p []byte) int {
		if o.bigEndianSizes {
			return int(p[0])<<24 | int(p[1])<<16 | int(p[2])<<8 | int(p[3])
		}
		return int(p[3])<<24 | int(p[2])<<16 | int(p[1])<<8 | int(p[0])
	}
	for len(msg) > 0 {
		size, clen := u32(msg[0:4]), u32(msg[4:8])
		if o.sizeWithHeader {
			clen -= 8
		}
		data := msg[8 : 8+clen]
		if o.max64K && size > 65535 {
			return nil, errBad
		}
		if o.refuseEmpty && size == 0 {
			return nil, errBad
		}
		if (o.storedIfEqual && clen == size) || (o.storedIfNotLess && clen >= size) {
			out = append(out, data[:size]...)
			msg = msg[8+clen:]
			continue
		}
		start := len(out)
		pos := 0
		if !o.keepFlags {
			flagsLeft = 0
		}
		if !o.keepHalf {
			half = -1
		}
		loadFlags := func() {
			if o.flagsPerBlock8 {
				flags, flagsLeft = uint32(data[pos])<<24, 8
				pos++
				return
			}
			if o.bigEndianFlags {
				flags = uint32(data[pos])<<24 | uint32(data[pos+1])<<16 | uint32(data[pos+2])<<8 | uint32(data[pos+3])
			} else {
				flags = uint32(data[pos+3])<<24 | uint32(data[pos+2])<<16 | uint32(data[pos+1])<<8 | uint32(data[pos])
			}
			pos += 4
			flagsLeft = 32
		}
		for {
			if !o.xcaEnd && len(out)-start >= size {
				break
			}
			if flagsLeft == 0 {
				loadFlags()
			}
			var bit uint32
			if o.lowBitFirst {
				bit = flags & 1
				flags >>= 1
			} else {
				bit = flags >> 31
				flags <<= 1
			}
			flagsLeft--
			if bit == 0 {
				if len(out)-start >= size {
					return nil, errBad // would write past the output buffer
				}
				out = append(out, data[pos])
				pos++
			} else {
				if o.xcaEnd && pos == len(data) {
					break
				}
				var m int
				if o.bigEndianMatch {
					m = int(data[pos])<<8 | int(data[pos+1])
				} else {
					m = int(data[pos+1])<<8 | int(data[pos])
				}
				pos += 2
				n := m & 7
				dist := m>>3 + 1
				if o.signedMatch {
					dist = int(int16(m))>>3 + 1
				}
				if o.offsetNoPlusOne {
					dist--
				}
				if n == 7 {
					switch {
					case o.noSharing:
						n = int(data[pos] & 15)
						pos++
					case o.nibbleFromNext && half >= 0:
						n = int(data[pos] >> 4)
						half = -1
					case half >= 0 && !(o.halfZeroIsNone && half == 0):
						n = half
						half = -1
					default:
						n = int(data[pos] & 15)
						half = int(data[pos] >> 4)
						if o.highHalfFirst {
							n, half = half, n
						}
						pos++
					}
					if n == 15 {
						n = int(data[pos])
						pos++
						if n == 255 && !o.byte255IsLength {
							n = int(data[pos+1])<<8 | int(data[pos])
							pos += 2
							if o.wordZeroIs32 && n == 0 {
								n = u32(data[pos : pos+4])
								pos += 4
							}
							if o.wordBelow22 && n < 22 {
								return nil, errBad
							}
							if !o.wordNoMinus22 {
								n -= 22
							}
						}
						n += 15
					}
					n += 7
				}
				n += 3
				if o.lengthCapped {
					n &= 0xffff
				}
				from := len(out) - dist
				if from < start || len(out)-start+n > size {
					return nil, errBad
				}
				if o.blockCopy {
					piece := append([]byte(nil), out[from:]...)
					for len(piece) < n {
						piece = append(piece, 0)
					}
					out = append(out, piece[:n]...)
				} else {
					for ; n > 0; n-- {
						out = append(out, out[from])
						from++
					}
				}
			}
			if o.eagerFlags && flagsLeft == 0 {
				loadFlags()
			}
		}
		if len(out)-start != size {
			return nil, errBad
		}
		if o.allRead && pos != len(data) {
			return nil, errBad
		}
		if o.nextByRead {
			msg = msg[8+pos:]
		} else {
			msg = msg[8+clen:]
		}
	}
	return out, nil
}

var wrongReaders = []struct {
	name string
	r    reader
}{
	{"flags from the low bit", reader{lowBitFirst: true}},
	{"flag word big-endian", reader{bigEndianFlags: true}},
	{"flag groups of 8", reader{flagsPerBlock8: true}},
	{"flags kept across blocks", reader{keepFlags: true}},
	{"half byte kept across blocks", reader{keepHalf: true}},
	{"next flag word read early", reader{eagerFlags: true}},
	{"equal sizes mean stored", reader{storedIfEqual: true}},
	{"no smaller means stored", reader{storedIfNotLess: true}},
	{"next block where reading stopped", reader{nextByRead: true}},
	{"COMPRESSED_SIZE counts the header", reader{sizeWithHeader: true}},
	{"DATA must be read to the end", reader{allRead: true}},
	{"match copied as one piece", reader{blockCopy: true}},
	{"no shared length byte", reader{noSharing: true}},
	{"high half first", reader{highHalfFirst: true}},
	{"half of zero taken for none", reader{halfZeroIsNone: true}},
	{"high half read from the next byte", reader{nibbleFromNext: true}},
	{"16-bit length below 22 refused (MS-XCA)", reader{wordBelow22: true}},
	{"16-bit length 0 means 32 bits (MS-XCA)", reader{wordZeroIs32: true}},
	{"16-bit length without minus 22", reader{wordNoMinus22: true}},
	{"length byte 255 taken as a length", reader{byte255IsLength: true}},
	{"length held in 16 bits", reader{lengthCapped: true}},
	{"distance without plus one", reader{offsetNoPlusOne: true}},
	{"match bytes signed", reader{signedMatch: true}},
	{"match bytes big-endian", reader{bigEndianMatch: true}},
	{"sizes big-endian", reader{bigEndianSizes: true}},
	{"blocks over 65,535 bytes refused", reader{max64K: true}},
	{"empty block refused", reader{refuseEmpty: true}},
	{"block ends as MS-XCA 2.4.4 ends it", reader{xcaEnd: true}},
	{"MS-XCA 2.4.4 in full", reader{xcaEnd: true, wordBelow22: true, wordZeroIs32: true}},
}

// Each wrong reader fails a case: the cases can tell it from a right one.
// With LIST=1 the test prints which cases each one fails.
func TestWrongReadersFail(t *testing.T) {
	cases := Cases()
	for _, w := range wrongReaders {
		var failed []string
		for _, c := range cases {
			got, err := second(c.Compressed, w.r)
			if err != nil || !bytes.Equal(got, c.Original) {
				failed = append(failed, c.Name)
			}
		}
		if len(failed) == 0 {
			t.Errorf("%s: no case fails it", w.name)
		}
		if os.Getenv("LIST") != "" {
			sort.Strings(failed)
			fmt.Printf("WRONG\t%s\t%d\t%s\n", w.name, len(failed), strings.Join(failed, " "))
		}
	}
}

// With LIST=1, prints a table of the cases: name, what each tries, what it
// rests on and the raised things it names.
func TestListCases(t *testing.T) {
	if os.Getenv("LIST") == "" {
		t.Skip("LIST is not set")
	}
	for _, c := range Cases() {
		raised := strings.Join(c.Raised, ", ")
		if raised == "" {
			raised = "–"
		}
		fmt.Printf("| `%s` | %s | %s | %s |\n", c.Name, strings.ReplaceAll(c.Tries, "|", "\\|"), c.Rests, raised)
	}
}

// A case says which raised items it rests on; this finds the ones it must
// name from what the case holds.
func TestRaisedItemsAreNamed(t *testing.T) {
	xca := reader{xcaEnd: true, wordBelow22: true, wordZeroIs32: true}
	for _, c := range Cases() {
		has := func(ids ...string) bool {
			for _, id := range ids {
				for _, r := range c.Raised {
					if r == id {
						return true
					}
				}
			}
			return false
		}
		need := func(why string, ids ...string) {
			if !has(ids...) {
				t.Errorf("%s: %s, but it names none of %v", c.Name, why, ids)
			}
		}
		_, blocks, err := xpress.DecompressMessage(c.Compressed)
		if err != nil {
			t.Fatal(err)
		}
		if len(blocks) > 1 {
			need("more than one block", rDataSize)
		}
		for _, b := range blocks {
			if b.Trace.Unread > 0 {
				need("DATA goes on after the last item", rEnd)
			}
			if b.OriginalSize > 0 && b.CompressedSize >= b.OriginalSize {
				need("a block is no smaller compressed", rNoStored)
			}
			if b.OriginalSize == 0 {
				need("a block of no bytes", rEmpty)
			}
			if b.OriginalSize > 65535 {
				need("a block over 65,535 bytes", rNoLimit)
			}
			if b.Trace.HalfOpen && b.Trace.HalfValue != 0 {
				need("an unused half byte that is not zero", rHalfFill)
			}
			for _, it := range b.Trace.Items {
				if it.Form == xpress.FormWord && it.Word < 277 {
					need("a 16-bit length below 277", rWordNeedless, rWordSmall, rWordZero)
				}
				if it.Form == xpress.FormWord && it.Word < 22 {
					need("a 16-bit length below 22", rWordSmall, rWordZero)
				}
			}
		}
		if got, err := second(c.Compressed, xca); err != nil || !bytes.Equal(got, c.Original) {
			need("the reader of [MS-XCA] 2.4.4 does not read it", rTwoDocs)
		} else if has(rWordSmall, rFlagFill) {
			t.Errorf("%s: names an item on which the documents differ, yet the reader of [MS-XCA] 2.4.4 reads it", c.Name)
		}
	}
}
