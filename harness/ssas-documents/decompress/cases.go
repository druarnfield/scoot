// Package decompress holds the cases of the reader's Decompress function:
// messages of [MS-SSAS] 2.1.4 compression data blocks and the bytes the
// algorithm of [MS-SSAS] 3.2.5 gives for them.
package decompress

import (
	"bytes"
	"fmt"

	"ssas-documents/xpress"
)

// Case is one case: two files with one name.
type Case struct {
	Name       string
	Tries      string   // what the case tries
	Rests      string   // the section of the documents it rests on
	Raised     []string // the raised things it rests on: "R1" to "R12", set out below
	Compressed []byte
	Original   []byte
	// Check looks at how the reference decompressor read the case and says
	// whether the case holds what its name promises.
	Check func(blocks []xpress.Block) error
}

// The things raised: places where the documents are silent, unclear or at
// odds with one another, and the reading the cases take. A case names the
// ones it rests on. R13 and R14 are readings under which no case is made.
const (
	// R1: [MS-SSAS] never cites [MS-XCA], and its algorithm of 3.2.5 differs
	// from the Plain LZ77 reader of [MS-XCA] 2.4.4 in places; where they
	// differ the cases follow [MS-SSAS] 3.2.5.
	rTwoDocs = "R1"
	// R2: 2.1.4 does not say whether COMPRESSED_SIZE counts the 8 bytes of
	// the header; it is taken as the length of DATA alone. Every case rests
	// on this; the cases of more than one block name it.
	rDataSize = "R2"
	// R3: the documents do not say that the algorithm starts anew with each
	// block; it is taken that it does, so that flags, a free half byte and
	// the bytes a match may copy never pass from one block to the next.
	rFresh = "R3"
	// R4: 3.2.5 never looks at the flags of the last flag word that no item
	// uses, while [MS-XCA] writes ones there and needs them; they are taken
	// to be free to hold anything.
	rFlagFill = "R4"
	// R5: 3.2.5 stops when ORIGINAL_SIZE bytes are out and never looks for
	// the end of DATA; DATA may end with the last item, without the extra
	// flag word of [MS-XCA] 2.3.4, or go on after it, and COMPRESSED_SIZE
	// alone says where the next block begins.
	rEnd = "R5"
	// R6: a 16-bit length below 22 is an error in [MS-XCA] 2.4.4, but the
	// sums of [MS-SSAS] 3.2.5 give it the length of the 16 bits plus 3, and
	// that is taken.
	rWordSmall = "R6"
	// R7: [MS-XCA] follows a 16-bit length of 0 with a 32-bit length;
	// [MS-SSAS] 3.2.5 has no such step, so 0 is the length 3 and the longest
	// match is 65,538 bytes.
	rWordZero = "R7"
	// R8: nothing sets a least ORIGINAL_SIZE; a block of no bytes is taken
	// to be one that can be decompressed, to nothing, whatever DATA it has.
	rEmpty = "R8"
	// R9: the documents have no stored form; DATA is taken to be compressed
	// data even when COMPRESSED_SIZE is equal to ORIGINAL_SIZE or larger.
	rNoStored = "R9"
	// R10: the documents set no largest block and no window but the 13 bits
	// of offset; a block may be of any size and a match anywhere in it.
	rNoLimit = "R10"
	// R11: the high half of a length byte that no later long match uses is
	// never read by 3.2.5, and [MS-XCA] leaves it zero; it is taken to be
	// free to hold anything.
	rHalfFill = "R11"
	// R12: a length that a shorter form would hold may still be written in
	// 16 bits; both documents' readers accept it, though no compressor in
	// them writes it.
	rWordNeedless = "R12"
	// R13: 2.1.4 speaks of "one or more" blocks, so a message of no blocks
	// is not said to be one that can be decompressed; no case holds one.
	rNoBlocks = "R13"
	// R14: 3.2.5 has no failure, so a match that runs past ORIGINAL_SIZE or
	// reaches before the block's first byte, and DATA that ends early, are
	// taken not to be messages that can be decompressed; no case holds one.
	rLeavesBuffer = "R14"
)

// The two readings under which no case is made are named here only so that
// the list above is whole.
var _ = [...]string{rNoBlocks, rLeavesBuffer}

const (
	sLayout = "[MS-SSAS] 2.1.4"
	sAlg    = "[MS-SSAS] 3.2.5"
	sParse  = "[MS-SSAS] 3.2.4"
	sXcaC   = "[MS-XCA] 2.3.4"
	sXcaEx  = "[MS-XCA] 3.1"
)

type check = func([]xpress.Block) error

type set struct{ cases []Case }

func (s *set) add(name, tries, rests string, raised []string, compressed, original []byte, c check) {
	s.cases = append(s.cases, Case{name, tries, rests, raised, compressed, original, c})
}

// one adds a case of a single block made by hand and ended as the
// compressor of [MS-XCA] 2.3.4 ends a block, so that a case which is not
// about a block's end says nothing new about it.
func (s *set) one(name, tries, rests string, raised []string, b *xpress.Builder, c check) {
	s.raw(name, tries, rests, raised, b.EndAsXCA(), c)
}

// raw adds a case of a single block made by hand, ended as the builder was
// left.
func (s *set) raw(name, tries, rests string, raised []string, b *xpress.Builder, c check) {
	s.add(name, tries, rests, raised, b.Block(), b.Original(), c)
}

func r(ids ...string) []string { return ids }

func nb() *xpress.Builder { return &xpress.Builder{} }

// matches returns the matches of one block in the order read.
func matches(bl xpress.Block) []xpress.Item {
	var m []xpress.Item
	for _, it := range bl.Trace.Items {
		if it.Match {
			m = append(m, it)
		}
	}
	return m
}

func all(cs ...check) check {
	return func(b []xpress.Block) error {
		for _, c := range cs {
			if c != nil {
				if err := c(b); err != nil {
					return err
				}
			}
		}
		return nil
	}
}

func blockCount(n int) check {
	return func(b []xpress.Block) error {
		if len(b) != n {
			return fmt.Errorf("%d blocks, want %d", len(b), n)
		}
		return nil
	}
}

// matchIs checks the nth match of the first block.
func matchIs(nth, distance, length int, form xpress.Form) check {
	return func(b []xpress.Block) error {
		m := matches(b[0])
		if nth >= len(m) {
			return fmt.Errorf("%d matches, want more than %d", len(m), nth)
		}
		it := m[nth]
		if it.Distance != distance || it.Length != length || it.Form != form {
			return fmt.Errorf("match %d is distance %d length %d form %d, want %d %d %d",
				nth, it.Distance, it.Length, it.Form, distance, length, form)
		}
		return nil
	}
}

func flagWords(block int, want ...uint32) check {
	return func(b []xpress.Block) error {
		got := b[block].Trace.FlagWords
		if len(got) != len(want) {
			return fmt.Errorf("block %d: %d flag words, want %d", block, len(got), len(want))
		}
		for i := range want {
			if got[i] != want[i] {
				return fmt.Errorf("block %d: flag word %d is %08x, want %08x", block, i, got[i], want[i])
			}
		}
		return nil
	}
}

func unread(block, n int) check {
	return func(b []xpress.Block) error {
		if b[block].Trace.Unread != n {
			return fmt.Errorf("block %d: %d bytes unread, want %d", block, b[block].Trace.Unread, n)
		}
		return nil
	}
}

func lastFlags(block, n int) check {
	return func(b []xpress.Block) error {
		if b[block].Trace.LastFlags != n {
			return fmt.Errorf("block %d: %d flags of the last word used, want %d", block, b[block].Trace.LastFlags, n)
		}
		return nil
	}
}

// halves checks, for each match of the first block, whether it read a new
// length byte ('n'), used the free half of an old one ('o') or neither ('-').
func halves(want string) check {
	return func(b []xpress.Block) error {
		got := ""
		for _, it := range matches(b[0]) {
			switch {
			case it.NewHalf:
				got += "n"
			case it.OldHalf:
				got += "o"
			default:
				got += "-"
			}
		}
		if got != want {
			return fmt.Errorf("half bytes %q, want %q", got, want)
		}
		return nil
	}
}

func sizes(block, original, compressed int) check {
	return func(b []xpress.Block) error {
		if b[block].OriginalSize != original || (compressed >= 0 && b[block].CompressedSize != compressed) {
			return fmt.Errorf("block %d: sizes %d and %d, want %d and %d",
				block, b[block].OriginalSize, b[block].CompressedSize, original, compressed)
		}
		return nil
	}
}

func is(ok func(b []xpress.Block) bool, what string) check {
	return func(b []xpress.Block) error {
		if !ok(b) {
			return fmt.Errorf("not so: %s", what)
		}
		return nil
	}
}

// Cases returns every case, in the order they are written. It gives the same
// bytes on every call.
func Cases() []Case {
	s := &set{}
	fromDocuments(s)
	literals(s)
	flags(s)
	lengths(s)
	halfBytes(s)
	distances(s)
	blockSizes(s)
	manyBlocks(s)
	for i := range s.cases {
		nameNoStored(&s.cases[i])
	}
	return s.cases
}

// nameNoStored adds the raised item "no stored form" to a case with a block
// whose DATA is no smaller than what it stands for. Small blocks made by
// hand are nearly all so, whatever else they try.
func nameNoStored(c *Case) {
	_, blocks, err := xpress.DecompressMessage(c.Compressed)
	if err != nil {
		panic(c.Name + ": " + err.Error())
	}
	for _, id := range c.Raised {
		if id == rNoStored {
			return
		}
	}
	for _, b := range blocks {
		if b.OriginalSize > 0 && b.CompressedSize >= b.OriginalSize {
			c.Raised = append(c.Raised[:len(c.Raised):len(c.Raised)], rNoStored)
			return
		}
	}
}

func fromDocuments(s *set) {
	alphabet := []byte("abcdefghijklmnopqrstuvwxyz")
	data := append([]byte{0x3f, 0x00, 0x00, 0x00}, alphabet...)
	s.add("xca-example-alphabet",
		"The first example of [MS-XCA] 3.1, byte for byte, as the DATA of one block: 26 literals under the flag word 0x0000003f.",
		sXcaEx, r(rTwoDocs), xpress.AppendBlock(nil, 26, data), alphabet,
		all(blockCount(1), flagWords(0, 0x3f), sizes(0, 26, 30)))

	abc := bytes.Repeat([]byte("abc"), 100)
	data = []byte{0xff, 0xff, 0xff, 0x1f, 0x61, 0x62, 0x63, 0x17, 0x00, 0x0f, 0xff, 0x26, 0x01}
	s.add("xca-example-abc-300",
		"The second example of [MS-XCA] 3.1, byte for byte: \"abc\" then one match of distance 3 and length 297, its length in 16 bits.",
		sXcaEx, r(rTwoDocs), xpress.AppendBlock(nil, 300, data), abc,
		all(blockCount(1), matchIs(0, 3, 297, xpress.FormWord), sizes(0, 300, 13)))

	soap := []byte(soapRequest)
	s.add("soap-request",
		"A whole message as the protocol sends one: the text XML request of [MS-SSAS] 4.1.2 (its login token replaced by made-up text of the same length), compressed into one block by the compressor of [MS-XCA] 2.3.4.",
		sParse+", 4.1.2; "+sXcaC, nil, xpress.CompressMessage(soap, len(soap)), soap,
		all(blockCount(1), is(func(b []xpress.Block) bool { return len(matches(b[0])) > 5 }, "several matches")))
}

func literals(s *set) {
	s.one("one-literal",
		"The smallest block that holds a byte: one flag word and one literal.",
		sAlg, r(rNoStored), nb().Literal('A'),
		all(sizes(0, 1, 5), flagWords(0, 0x7fffffff)))

	every := make([]byte, 256)
	for i := range every {
		every[i] = byte(i)
	}
	s.one("literals-of-every-byte-value",
		"257 literals: one of each byte value and the first again, under 8 flag words of zero and a ninth.",
		sAlg, nil, nb().Literals(every).Literal(0),
		all(sizes(0, 257, 293), unread(0, 0)))

	s.one("literals-of-ff",
		"Five literals of 0xff: the bytes of a literal are never taken for flags or for a length.",
		sAlg, nil, nb().Literals(bytes.Repeat([]byte{0xff}, 5)), flagWords(0, 0x07ffffff))

	for _, n := range []int{31, 32, 33, 64, 65} {
		tries := fmt.Sprintf("%d literals.", n)
		switch n {
		case 31:
			tries += " One flag of the word is left over."
		case 32:
			tries += " Every flag of the one word is used and DATA ends with the last literal: the algorithm reads a flag word only when a byte is still owed, so none follows. (The compressor of [MS-XCA] 2.3.4 would add one, and its reader of 2.4.4 would look for it.)"
		case 33:
			tries += " The 33rd needs a second flag word, which lies after the 32nd literal."
		case 64:
			tries += " Two full flag words and nothing after the last literal."
		case 65:
			tries += " A third flag word for one literal."
		}
		want := n + 4*((n+31)/32)
		var raised []string
		if n%32 == 0 {
			raised = r(rTwoDocs, rEnd)
		}
		s.raw(fmt.Sprintf("%d-literals", n), tries, sAlg, raised,
			nb().Literals(noise(n, uint64(n))).FillFlags(0xffffffff),
			all(sizes(0, n, want), unread(0, 0), lastFlags(0, (n-1)%32+1)))
	}
	for _, n := range []int{32, 64} {
		s.one(fmt.Sprintf("%d-literals-then-xca-flag-word", n),
			fmt.Sprintf("%d literals as the compressor of [MS-XCA] 2.3.4 writes them: when the last flag word is full it still writes one more, 0xffffffff, at the end. The algorithm of [MS-SSAS] 3.2.5 has all its bytes by then and never reads it.", n),
			sXcaC+"; "+sAlg, r(rTwoDocs, rEnd),
			nb().Literals(noise(n, uint64(n))),
			all(sizes(0, n, n+4*(n/32)+4), unread(0, 4)))
	}
}

func flags(s *set) {
	for _, f := range []struct {
		name string
		fill uint32
		what string
	}{
		{"zero", 0, "zero"},
		{"one", 0xffffffff, "one, as [MS-XCA] 2.3.4 writes them"},
		{"mixed", 0xa5c3965a, "a mix of ones and zeros"},
	} {
		raised := r(rTwoDocs, rFlagFill)
		if f.name == "one" {
			raised = nil
		}
		s.raw("unused-flags-"+f.name,
			"\"abc\" and a match of 7 bytes: 4 flags used, and the 28 flags left in the word are "+f.what+". The algorithm stops at ORIGINAL_SIZE and never looks at them.",
			sAlg, raised,
			nb().Text("abc").Match(3, 7).FillFlags(f.fill),
			all(flagWords(0, 0x10000000|f.fill&0x0fffffff), lastFlags(0, 4)))
	}

	s.one("first-flag-is-the-high-bit",
		"A literal, a match, three literals: the flag word is 0x47ffffff. The first flag is bit 31 and the word is little-endian, so DATA begins ff ff ff 47.",
		sAlg, nil, nb().Literal('a').Match(1, 3).Text("bcd"),
		all(flagWords(0, 0x47ffffff), is(func(b []xpress.Block) bool {
			return bytes.HasPrefix(b[0].Data, []byte{0xff, 0xff, 0xff, 0x47})
		}, "DATA begins ff ff ff 47")))

	b := nb()
	const pattern = 0x12345678
	for i := 31; i >= 0; i-- {
		if pattern>>uint(i)&1 == 0 {
			b.Literal(byte('A' + i))
		} else {
			b.Match(2, 3)
		}
	}
	b.Literal('!')
	s.one("flag-word-0x12345678",
		"33 items, literals and 3-byte matches, chosen so that the first flag word is 0x12345678: each of its 4 bytes is different, and DATA begins 78 56 34 12.",
		sAlg, nil, b,
		all(flagWords(0, pattern, 0x7fffffff), unread(0, 0), is(func(b []xpress.Block) bool {
			return bytes.HasPrefix(b[0].Data, []byte{0x78, 0x56, 0x34, 0x12})
		}, "DATA begins 78 56 34 12")))

	b = nb().Literal('q')
	for i := 0; i < 63; i++ {
		b.Match(1, 3+i%7)
	}
	b.Literal('!')
	s.one("flag-word-of-all-matches",
		"A literal, 63 short matches and a literal: the first two flag words are 0x7fffffff and 0xffffffff.",
		sAlg, nil, b,
		all(flagWords(0, 0x7fffffff, 0xffffffff, 0x7fffffff), unread(0, 0)))

	b = nb()
	for i := 0; i < 32; i++ {
		b.Literal(byte('a'+i%26)).Match(1, 3)
	}
	s.one("flag-words-alternate",
		"Literal, match, literal, match, 64 items and one literal more: the first two flag words are 0x55555555.",
		sAlg, nil, b.Literal('!'), flagWords(0, 0x55555555, 0x55555555, 0x7fffffff))

	s.raw("match-is-32nd-item",
		"31 literals and a match: the match takes the last flag of the word, bit 0, and ends the block, so no second flag word follows.",
		sAlg, r(rTwoDocs, rEnd), nb().Literals(noise(31, 3)).Match(31, 8),
		all(flagWords(0, 1), unread(0, 0), matchIs(0, 31, 8, xpress.FormBits)))

	s.one("match-is-33rd-item",
		"32 literals and a match: the match takes the first flag, bit 31, of a second flag word (0xffffffff) that lies between the 32nd literal and the match.",
		sAlg, nil, nb().Literals(noise(32, 4)).Match(32, 8),
		all(flagWords(0, 0, 0xffffffff), matchIs(0, 32, 8, xpress.FormBits)))

	s.one("long-match-is-32nd-item",
		"31 literals, a match of 300 bytes, a literal: the match's half byte, byte and 16 bits all lie before the second flag word, which is read only after them.",
		sAlg, nil, nb().Literals(noise(31, 5)).Match(31, 300).Literal('z'),
		all(flagWords(0, 1, 0x7fffffff), matchIs(0, 31, 300, xpress.FormWord)))
}

// lengthCase writes "ab", one match of distance 2 and the given length, and
// a last literal that shows where the match ended.
func lengthBlock(length int, form xpress.Form) *xpress.Builder {
	return nb().Text("ab").MatchForm(2, length, form).Literal('z')
}

func lengths(s *set) {
	for _, l := range []struct {
		n    int
		what string
	}{
		{3, "the shortest match: the 3 length bits are 0"},
		{4, "the 3 length bits are 1"},
		{9, "the longest in 3 bits: they are 6"},
		{10, "the shortest with a half byte: the 3 bits are 7 and the half byte 0"},
		{11, "the half byte is 1"},
		{24, "the longest in a half byte: it is 14"},
		{25, "the shortest with a byte: the half byte is 15 and the byte 0"},
		{26, "the byte is 1"},
		{279, "the longest in a byte: it is 254"},
		{280, "the shortest that needs 16 bits: the byte is 255 and the 16 bits 277 (0x0115)"},
		{281, "the 16 bits are 278"},
		{515, "the 16 bits are 0x0200: the low byte is zero"},
		{32770, "the 16 bits are 0x7fff"},
		{32771, "the 16 bits are 0x8000: the high bit is set"},
		{65538, "the longest match there is: the 16 bits are 0xffff"},
	} {
		b := lengthBlock(l.n, xpress.FormShortest)
		var raised []string
		if l.n == 65538 {
			raised = r(rWordZero, rNoLimit)
		}
		want := matches(mustBlocks(lengthBlock(l.n, xpress.FormShortest))[0])[0].Form
		s.one(fmt.Sprintf("match-length-%d", l.n),
			fmt.Sprintf("\"ab\", a match of %d bytes from 2 back, and a literal that shows where the match stopped. The length is %s.", l.n, l.what),
			sAlg, raised, b, matchIs(0, 2, l.n, want))
	}

	for _, l := range []struct {
		n      int
		what   string
		rests  string
		raised []string
	}{
		{25, "22, the smallest [MS-XCA] 2.4.4 lets a reader accept. Both documents' algorithms read it as 25, though a half byte and a byte would have held it", sAlg + "; [MS-XCA] 2.4.4", r(rWordNeedless)},
		{279, "276: the longest length that a byte would have held", sAlg + "; [MS-XCA] 2.4.4", r(rWordNeedless)},
		{24, "21. \"DECREMENT Length by 22\" takes it below zero and the three increments after it bring it to 24; [MS-XCA] 2.4.4 calls a value below 22 an error", sAlg, r(rTwoDocs, rWordSmall)},
		{11, "8: by the same arithmetic the length is 11", sAlg, r(rTwoDocs, rWordSmall)},
		{3, "0, which [MS-SSAS] 3.2.5 reads as the length 3 and nothing more; [MS-XCA] 2.4.4 would take the next 4 bytes as a 32-bit length", sAlg, r(rTwoDocs, rWordZero)},
	} {
		s.one(fmt.Sprintf("match-length-%d-in-16-bits", l.n),
			fmt.Sprintf("A match of %d bytes whose length is written the long way: 3 bits of 7, a half byte of 15, a byte of 255, and 16 bits of %s.", l.n, l.what),
			l.rests, l.raised, lengthBlock(l.n, xpress.FormWord),
			matchIs(0, 2, l.n, xpress.FormWord))
	}
}

func mustBlocks(b *xpress.Builder) []xpress.Block {
	_, blocks, err := xpress.DecompressMessage(b.Block())
	if err != nil {
		panic(err)
	}
	return blocks
}

func halfBytes(s *set) {
	byteAt := func(i int, v byte) check {
		return is(func(b []xpress.Block) bool { return b[0].Data[i] == v },
			fmt.Sprintf("DATA[%d] is %02x", i, v))
	}
	// In each of these the first long match comes right after "ab", so its
	// length byte is DATA[8]: 4 bytes of flags, 2 literals, 2 bytes of match.
	s.one("two-long-matches-share-a-byte",
		"Two matches of 12 and 20 bytes with a literal between. The first reads a length byte and takes its low half (2); the second reads no byte and takes the high half (10). The byte is 0xa2.",
		sAlg, nil, nb().Text("ab").Match(2, 12).Literal('c').Match(3, 20).Literal('z'),
		all(halves("no"), byteAt(8, 0xa2)))

	s.one("three-long-matches",
		"Three matches of 12, 20 and 17 bytes: the third finds no half byte waiting and reads a new length byte.",
		sAlg, nil, nb().Text("ab").Match(2, 12).Literal('c').Match(3, 20).Literal('d').Match(5, 17).Literal('z'),
		halves("non"))

	s.one("four-long-matches",
		"Four matches of 12, 20, 17 and 23 bytes in a row: two length bytes, 0xa2 and 0xd7, each lying after the match that first needed it.",
		sAlg, nil, nb().Text("ab").Match(2, 12).Match(3, 20).Match(5, 17).Match(7, 23).Literal('z'),
		all(halves("nono"), byteAt(8, 0xa2)))

	s.one("half-byte-high-zero",
		"Two matches of 13 and 10 bytes: the second's half is 0, so the shared byte is 0x03 and its high half is used though it is zero.",
		sAlg, nil, nb().Text("ab").Match(2, 13).Literal('c').Match(3, 10).Literal('z'),
		all(halves("no"), byteAt(8, 0x03)))

	s.one("half-byte-both-zero",
		"Two matches of 10 bytes: the shared length byte is 0x00, and a third match of 11 bytes must still read a new one.",
		sAlg, nil, nb().Text("ab").Match(2, 10).Literal('c').Match(3, 10).Literal('d').Match(4, 11).Literal('z'),
		all(halves("non"), byteAt(8, 0x00)))

	s.one("half-byte-high-15-then-byte",
		"Matches of 12 and 100 bytes: the second takes 15 from the high half of the first's length byte, and its own byte (75) lies after its 2 bytes, far from that half.",
		sAlg, nil, nb().Text("ab").Match(2, 12).Literal('c').Match(3, 100).Literal('z'),
		all(halves("no"), byteAt(8, 0xf2), matchIs(1, 3, 100, xpress.FormByte)))

	s.one("half-byte-high-15-then-16-bits",
		"Matches of 12 and 1000 bytes: the second takes 15 from the high half, then reads a byte of 255 and 16 bits of 997.",
		sAlg, nil, nb().Text("ab").Match(2, 12).Literal('c').Match(3, 1000).Literal('z'),
		all(halves("no"), matchIs(1, 3, 1000, xpress.FormWord)))

	s.one("half-byte-both-15",
		"Matches of 30 and 40 bytes: both halves are 15, so the shared byte is 0xff, and each match has a byte of its own after it.",
		sAlg, nil, nb().Text("ab").Match(2, 30).Literal('c').Match(3, 40).Literal('z'),
		all(halves("no"), byteAt(8, 0xff)))

	s.one("half-byte-low-15-then-16-bits-high-small",
		"Matches of 1000 and 12 bytes: the first reads the length byte, then 255, then 16 bits; the second goes back to the high half of that first byte, which lies before the 255.",
		sAlg, nil, nb().Text("ab").Match(2, 1000).Literal('c').Match(3, 12).Literal('z'),
		all(halves("no"), byteAt(8, 0x2f)))

	s.one("half-byte-shared-across-flag-words",
		"A match of 12 bytes, 40 literals, a match of 21 bytes: the second match is under the second flag word and takes its length from a byte that lies before that word.",
		sAlg, nil, nb().Text("ab").Match(2, 12).Literals(noise(40, 6)).Match(40, 21).Literal('z'),
		all(halves("no"), byteAt(8, 0xb2), is(func(b []xpress.Block) bool { return len(b[0].Trace.FlagWords) == 2 }, "two flag words")))

	s.one("short-matches-between-long-matches",
		"Matches of 12, 5, 9 and 22 bytes: the short ones in between neither read a length byte nor use up the half that waits for the fourth.",
		sAlg, nil, nb().Text("ab").Match(2, 12).Match(1, 5).Match(4, 9).Match(6, 22).Literal('z'),
		all(halves("n--o"), byteAt(8, 0xc2)))

	s.one("unused-half-byte-not-zero",
		"One match of 12 bytes: its length byte is 0xa2, though no second long match comes to use the high half. [MS-XCA] 2.3.4 leaves that half zero; the algorithm reads only the low half.",
		sAlg, r(rHalfFill), nb().Text("ab").Match(2, 12).Literal('z').FillHalfByte(0xa),
		all(halves("n"), byteAt(8, 0xa2), matchIs(0, 2, 12, xpress.FormNibble)))

	s.one("unused-half-byte-15",
		"Three matches of 12, 20 and 30 bytes: the third's length byte is 0xff, its high half 15 and unused, and the byte after it (5) is the third's own.",
		sAlg, r(rHalfFill), nb().Text("ab").Match(2, 12).Match(3, 20).Match(5, 30).Literal('z').FillHalfByte(0xf),
		all(halves("non"), matchIs(2, 5, 30, xpress.FormByte)))
}

func distances(s *set) {
	// far writes a prefix of literals, a match of 5 bytes from distance back
	// that starts at byte at, and a last literal.
	far := func(distance, at int) *xpress.Builder {
		return nb().Literals(noise(at, uint64(distance))).Match(distance, 5).Literal('z')
	}
	for _, d := range []struct {
		n    int
		what string
	}{
		{1, "the Offset field is 0: the match repeats the byte before it"},
		{2, "the Offset field is 1"},
		{32, "the Offset field is 31, the most that fits the 5 bits it has in the first byte"},
		{33, "the Offset field is 32: its low 5 bits are zero and it reaches the second byte"},
		{256, "the Offset field is 255"},
		{257, "the Offset field is 256"},
		{4096, "the Offset field is 4095: the match's 2 bytes are below 0x8000"},
		{4097, "the Offset field is 4096: the high bit of the match's 2 bytes is set"},
		{8191, "the Offset field is 8190"},
		{8192, "the Offset field is 8191, all 13 bits: the farthest a match can reach"},
	} {
		b := far(d.n, d.n+7)
		s.one(fmt.Sprintf("match-distance-%d", d.n),
			fmt.Sprintf("%d literals, a match of 5 bytes from %d back, a literal. %s.", d.n+7, d.n, d.what),
			sAlg, nil, b, matchIs(0, d.n, 5, xpress.FormBits))
	}

	s.one("match-reaches-first-byte",
		"\"abcd\" and a match of 4 bytes from 4 back: OutputBufferIndex-Offset-1 is 0, the block's first byte.",
		sAlg, nil, nb().Text("abcd").Match(4, 4).Literal('z'), matchIs(0, 4, 4, xpress.FormBits))

	s.one("match-distance-8192-reaches-first-byte",
		"Exactly 8192 literals and a match of 5 bytes from 8192 back: the farthest match, from the block's first byte.",
		sAlg, nil, far(8192, 8192), matchIs(0, 8192, 5, xpress.FormBits))

	s.one("match-bytes-ff-ff",
		"A match of 12 bytes from 8192 back: Offset is 8191 and the length bits are 7, so the match's 2 bytes are ff ff.",
		sAlg, nil, nb().Literals(noise(8200, 77)).Match(8192, 12).Literal('z'),
		matchIs(0, 8192, 12, xpress.FormNibble))

	s.one("match-distance-8192-length-65538",
		"The farthest and the longest at once: 8192 literals and a match of 65538 bytes from 8192 back, which copies its own output eight times over.",
		sAlg, r(rNoLimit), nb().Literals(noise(8192, 78)).Match(8192, 65538).Literal('z'),
		matchIs(0, 8192, 65538, xpress.FormWord))

	s.one("match-overlaps-itself",
		"\"abc\" and a match of 10 bytes from 3 back: the match is longer than its distance and reads bytes it has just written, one at a time.",
		sAlg+"; [MS-XCA] 2.4.4", nil, nb().Text("abc").Match(3, 10).Literal('z'), matchIs(0, 3, 10, xpress.FormNibble))

	s.one("run-of-one-byte",
		"\"a\" and a match of 299 bytes from 1 back: a run of 300, each byte copied from the one written just before.",
		sAlg+"; [MS-XCA] 2.4.4", nil, nb().Text("a").Match(1, 299), matchIs(0, 1, 299, xpress.FormWord))

	s.one("match-length-equals-distance",
		"\"abcde\" and a match of 5 bytes from 5 back: the match ends just where it would begin to read itself.",
		sAlg, nil, nb().Text("abcde").Match(5, 5).Literal('z'), matchIs(0, 5, 5, xpress.FormBits))

	s.one("match-one-longer-than-distance",
		"\"abcdef\" and a match of 7 bytes from 6 back: only its last byte is one the match itself wrote.",
		sAlg, nil, nb().Text("abcdef").Match(6, 7).Literal('z'), matchIs(0, 6, 7, xpress.FormBits))

	s.one("match-copies-a-match",
		"\"abcd\", a match of 4 from 4 back, then a match of 6 from 6 back whose source lies half in the literals and half in the first match.",
		sAlg, nil, nb().Text("abcd").Match(4, 4).Match(6, 6).Literal('z'),
		all(matchIs(0, 4, 4, xpress.FormBits), matchIs(1, 6, 6, xpress.FormBits)))

	s.one("match-ends-block",
		"\"abc\" and a match of 3 bytes: the block's last item is a match whose last byte is byte ORIGINAL_SIZE-1.",
		sAlg, nil, nb().Text("abc").Match(3, 3),
		all(matchIs(0, 3, 3, xpress.FormBits), sizes(0, 6, 9)))

	s.one("matches-in-a-row",
		"Eight literals and six matches with no literal between them, each from another distance.",
		sAlg, nil, nb().Text("01234567").Match(8, 3).Match(5, 4).Match(1, 3).Match(12, 7).Match(20, 3).Match(2, 9),
		is(func(b []xpress.Block) bool { return len(matches(b[0])) == 6 }, "six matches"))

	s.one("match-from-the-farther-copy",
		"\"abcXabcY\" and a match of 3 bytes from 8 back, where a compressor would be expected to take the nearer copy 4 back. The algorithm reads any distance inside the block.",
		sAlg, nil, nb().Text("abcXabcY").Match(8, 3).Literal('z'), matchIs(0, 8, 3, xpress.FormBits))

	s.one("match-split-in-two",
		"\"abcdef\" and two matches of 3 bytes from 6 back, where one match of 6 would do.",
		sAlg, nil, nb().Text("abcdef").Match(6, 3).Match(6, 3).Literal('z'),
		all(matchIs(0, 6, 3, xpress.FormBits), matchIs(1, 6, 3, xpress.FormBits)))

	s.one("repeat-left-as-literals",
		"\"abcabcabcabc\" as 12 literals: a compressor may leave a repeat alone (\"can choose any compression algorithm\").",
		sAlg, r(rNoStored), nb().Text("abcabcabcabc"),
		is(func(b []xpress.Block) bool { return len(matches(b[0])) == 0 }, "no match"))
}

// compressed adds a case of one block made by the compressor.
func (s *set) compressed(name, tries, rests string, raised []string, original []byte, c check) {
	s.add(name, tries, rests, raised, xpress.CompressMessage(original, len(original)+1), original, all(blockCount(1), c))
}

func blockSizes(s *set) {
	s.add("empty-block",
		"One block with ORIGINAL_SIZE 0 and COMPRESSED_SIZE 0: eight zero bytes. The algorithm's loop does not run once.",
		sLayout+"; "+sAlg, r(rTwoDocs, rEmpty), xpress.AppendBlock(nil, 0, nil), []byte{}, all(blockCount(1), sizes(0, 0, 0)))

	s.one("empty-block-with-xca-flag-word",
		"What the compressor of [MS-XCA] 2.3.4 writes for no bytes at all: a flag word of 0xffffffff. ORIGINAL_SIZE is 0 and COMPRESSED_SIZE 4; the algorithm reads none of it.",
		sXcaC+"; "+sAlg, r(rTwoDocs, rEmpty, rEnd), nb(), all(sizes(0, 0, 4), unread(0, 4)))

	for _, n := range []int{255, 256, 257, 65535, 65536, 65537} {
		what := "ORIGINAL_SIZE crosses from one byte of the field to two."
		var raised []string
		if n > 1000 {
			what = "ORIGINAL_SIZE crosses from two bytes of the field to three, around the largest number 16 bits can hold."
		}
		if n > 65535 {
			raised = r(rNoLimit)
		}
		s.compressed(fmt.Sprintf("block-of-%d-bytes", n),
			fmt.Sprintf("One block of %d bytes of rowset-like text. %s", n, what),
			sLayout, raised, text(n, uint64(n)+1000), all(sizes(0, n, -1), unread(0, 0)))
	}

	s.compressed("block-of-200000-bytes",
		"One block of 200,000 bytes of rowset-like text: ORIGINAL_SIZE is 0x00030d40, and matches are read at places far past 65,535. The documents set no largest block.",
		sLayout+"; "+sAlg, r(rNoLimit), text(200000, 9),
		all(sizes(0, 200000, -1), is(func(b []xpress.Block) bool {
			m := matches(b[0])
			return len(m) > 0 && m[len(m)-1].At > 190000
		}, "a match past byte 190,000")))

	s.compressed("block-compressed-size-over-255",
		"300 bytes of noise: all literals, so COMPRESSED_SIZE (340) needs two bytes of its field and is larger than ORIGINAL_SIZE.",
		sLayout, r(rNoStored), noise(300, 300), sizes(0, 300, 340))

	s.compressed("block-compressed-size-over-65535",
		"70,000 bytes of noise in one block, nearly all of it literals: COMPRESSED_SIZE (78,709) needs three bytes of its field.",
		sLayout, r(rNoStored, rNoLimit), noise(70000, 70000), sizes(0, 70000, 78709))

	s.one("compressed-size-equals-original-size",
		"\"a\" and a match of 6 bytes: 7 bytes of DATA for 7 original bytes. The sizes are equal and DATA is still compressed data: the documents know no other kind.",
		sLayout+"; "+sAlg, r(rNoStored), nb().Literal('a').Match(1, 6), sizes(0, 7, 7))

	s.compressed("compressed-size-larger-than-original",
		"64 bytes of noise as [MS-XCA] 2.3.4 compresses them: 64 literals, two flag words and the extra one, 76 bytes for 64.",
		sLayout+"; "+sXcaC, r(rNoStored, rEnd), noise(64, 640), sizes(0, 64, 76))

	s.compressed("run-of-65540",
		"65,540 equal bytes in one block: a literal, one match of the longest length, 65,538, and one byte more than a match can hold.",
		sAlg, r(rWordZero, rNoLimit), bytes.Repeat([]byte{'r'}, 65540),
		matchIs(0, 1, 65538, xpress.FormWord))

	s.compressed("run-longer-than-one-match",
		"200,000 zero bytes in one block. [MS-XCA] 2.3.4 would write one match with a 32-bit length; [MS-SSAS] 3.2.5 reads no such length, so the run is a literal and four matches, three of them 65,538 bytes long.",
		sAlg+"; "+sXcaC, r(rTwoDocs, rWordZero, rNoLimit), make([]byte, 200000),
		all(matchIs(0, 1, 65538, xpress.FormWord), matchIs(2, 1, 65538, xpress.FormWord),
			is(func(b []xpress.Block) bool { return len(matches(b[0])) == 4 }, "four matches")))

	s.raw("trailing-bytes-after-last-item",
		"\"abc\" and a match of 3 bytes, then 5 more bytes of DATA that COMPRESSED_SIZE counts and the algorithm, having its 6 bytes, never reads.",
		sLayout+"; "+sAlg, r(rTwoDocs, rEnd), nb().Text("abc").Match(3, 3).EndAsXCA().Append(0xde, 0xad, 0xbe, 0xef, 0x01),
		all(sizes(0, 6, 14), unread(0, 5)))
}

func manyBlocks(s *set) {
	join := func(blocks ...*xpress.Builder) (msg, orig []byte) {
		for _, b := range blocks {
			if b.Unended() {
				b.EndAsXCA()
			}
			msg = append(msg, b.Block()...)
			orig = append(orig, b.Original()...)
		}
		return msg, orig
	}
	msg, orig := join(nb().Text("hello "), nb().Text("world"))
	s.add("two-blocks",
		"Two blocks of literals, \"hello \" and \"world\": the second block's header comes right after the first block's DATA, and the results are joined in order.",
		sLayout+"; "+sParse, r(rDataSize, rFresh), msg, orig, blockCount(2))

	same := func() *xpress.Builder { return nb().Text("abcdefgh").Match(8, 20).Literal('!') }
	msg, orig = join(same(), same())
	s.add("two-blocks-same-content",
		"The same block twice. The second holds its own literals again: a match reaches back inside its own block only, since each block has its own OutputBuffer.",
		sParse+"; "+sAlg, r(rDataSize, rFresh), msg, orig, blockCount(2))

	msg, orig = join(nb().Text("abc"), nb().Literal('x').Match(1, 5).Text("yz"))
	s.add("flags-restart-in-each-block",
		"The first block uses 3 flags of its word; the second begins with a flag word of its own (0x4fffffff), not with the 29 flags the first left over.",
		sAlg, r(rDataSize, rFresh), msg, orig,
		all(blockCount(2), flagWords(0, 0x1fffffff), flagWords(1, 0x4fffffff)))

	msg, orig = join(nb().Text("ab").Match(2, 12), nb().Text("cd").Match(2, 14).Literal('z'))
	s.add("half-byte-restarts-in-each-block",
		"The first block ends with a length byte whose high half is free; the long match of the second block reads a length byte of its own, since HaveNibble is set to FALSE when the algorithm starts.",
		sAlg, r(rDataSize, rFresh), msg, orig,
		all(blockCount(2), func(b []xpress.Block) error {
			if !b[0].Trace.HalfOpen || !matches(b[1])[0].NewHalf {
				return fmt.Errorf("the half byte is not as the case says")
			}
			return nil
		}))

	msg, orig = nil, nil
	for i := 0; i < 300; i++ {
		c := byte('a' + i%26)
		msg = append(msg, nb().Literal(c).EndAsXCA().Block()...)
		orig = append(orig, c)
	}
	s.add("300-blocks-of-one-byte",
		"300 blocks, each one literal: 13 bytes of message for each byte of the original.",
		sLayout+"; "+sParse, r(rDataSize, rFresh, rNoStored), msg, orig, blockCount(300))

	t := text(5000, 5)
	msg = nil
	cut := 0
	for _, n := range []int{1, 2, 3, 500, 4000, 494} {
		msg = xpress.AppendBlock(msg, n, xpress.Compress(t[cut:cut+n]))
		cut += n
	}
	s.add("blocks-of-different-sizes",
		"5,000 bytes of text in blocks of 1, 2, 3, 500, 4,000 and 494 bytes: nothing says the blocks of a message are of one size, or that only the last may be short.",
		sLayout+"; "+sParse, r(rDataSize, rFresh), msg, t, blockCount(6))

	empty := xpress.AppendBlock(nil, 0, nil)
	ab, cd := nb().Text("ab").EndAsXCA().Block(), nb().Text("cd").EndAsXCA().Block()
	cat := func(p ...[]byte) []byte { return bytes.Join(p, nil) }
	s.add("empty-block-first",
		"A block of no bytes, then a block of 2.",
		sLayout+"; "+sAlg, r(rTwoDocs, rDataSize, rEmpty), cat(empty, ab), []byte("ab"), blockCount(2))
	s.add("empty-block-between",
		"A block of no bytes between two blocks of 2.",
		sLayout+"; "+sAlg, r(rTwoDocs, rDataSize, rEmpty), cat(ab, empty, cd), []byte("abcd"), blockCount(3))
	s.add("empty-block-last",
		"A block of 2 bytes, then a block of no bytes: the message ends with a header alone.",
		sLayout+"; "+sAlg, r(rTwoDocs, rDataSize, rEmpty), cat(ab, empty), []byte("ab"), blockCount(2))
	s.add("two-empty-blocks",
		"Two blocks of no bytes: 16 zero bytes, and an empty original.",
		sLayout+"; "+sAlg, r(rTwoDocs, rDataSize, rEmpty), cat(empty, empty), []byte{}, blockCount(2))

	run := bytes.Repeat([]byte{'a'}, 100)
	msg = xpress.AppendBlock(nil, 37, xpress.Compress(run[:37]))
	msg = xpress.AppendBlock(msg, 63, xpress.Compress(run[37:]))
	s.add("blocks-split-inside-a-run",
		"A run of 100 equal bytes cut into blocks of 37 and 63: the second block starts with a literal of its own and cannot go on copying from the first.",
		sParse+"; "+sAlg, r(rDataSize, rFresh), msg, run,
		all(blockCount(2), func(b []xpress.Block) error {
			if it := b[1].Trace.Items[0]; it.Match {
				return fmt.Errorf("the second block starts with a match")
			}
			return nil
		}))

	big := text(3*65536, 65)
	s.add("three-blocks-of-65536",
		"196,608 bytes of text in three blocks of 65,536 bytes each.",
		sLayout+"; "+sParse, r(rDataSize, rFresh, rNoLimit), xpress.CompressMessage(big, 65536), big,
		all(blockCount(3), sizes(2, 65536, -1)))

	soap := []byte(soapRequest)
	s.add("soap-request-in-blocks-of-100",
		"The request of [MS-SSAS] 4.1.2 (its login token replaced by made-up text of the same length) divided into blocks of 100, 100, 100 and 16 bytes (\"The message can be divided into multiple compression data blocks\").",
		sParse+", 4.1.2", r(rDataSize, rFresh), xpress.CompressMessage(soap, 100), soap, blockCount(4))

	msg, orig = join(nb().Literals(noise(40, 41)), nb().Literal(0).Match(1, 500))
	s.add("literal-block-then-match-block",
		"A block that grew (40 bytes of noise in 48) and then a block that shrank (501 zero bytes in 11).",
		sLayout+"; "+sParse, r(rDataSize, rFresh, rNoStored), msg, orig,
		all(blockCount(2), sizes(0, 40, 48), sizes(1, 501, 11)))

	msg, orig = join(nb().Literals(noise(32, 42)), nb().Text("next"))
	s.add("block-after-xca-flag-word",
		"A block of 32 literals that ends with the unread flag word of [MS-XCA] 2.3.4, then another block: the second header is found by COMPRESSED_SIZE, not by where the algorithm stopped reading.",
		sLayout+"; "+sXcaC, r(rTwoDocs, rDataSize, rEnd), msg, orig,
		all(blockCount(2), unread(0, 4)))

	msg, orig = join(nb().Text("abc").Match(3, 3).EndAsXCA().Append(0x04, 0x00, 0x00, 0x00, 0x08, 0x00, 0x00, 0x00), nb().Text("next"))
	s.add("block-after-trailing-bytes",
		"A block whose DATA goes on for 8 bytes past its last item, bytes that look like a header, then another block.",
		sLayout+"; "+sAlg, r(rTwoDocs, rDataSize, rEnd), msg, orig,
		all(blockCount(2), unread(0, 8)))
}
