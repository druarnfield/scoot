package xpress

import (
	"bytes"
	"strings"
	"testing"
)

type rng uint64

func (r *rng) next() uint64 {
	x := uint64(*r)
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	*r = rng(x)
	return x * 2685821657736338717
}

func (r *rng) n(n int) int { return int(r.next() >> 33 % uint64(n)) }

// The two examples of [MS-XCA] 3.1: Decompress reads them, and Compress
// writes them byte for byte.
func TestXCAExamples(t *testing.T) {
	for _, ex := range []struct {
		original string
		data     []byte
	}{
		{"abcdefghijklmnopqrstuvwxyz", append([]byte{0x3f, 0, 0, 0}, "abcdefghijklmnopqrstuvwxyz"...)},
		{strings.Repeat("abc", 100), []byte{0xff, 0xff, 0xff, 0x1f, 0x61, 0x62, 0x63, 0x17, 0x00, 0x0f, 0xff, 0x26, 0x01}},
	} {
		got, tr, err := Decompress(ex.data, len(ex.original))
		if err != nil || string(got) != ex.original {
			t.Errorf("Decompress(% x) = %q, %v", ex.data, got, err)
		} else if tr.Unread != 0 {
			t.Errorf("%d bytes unread", tr.Unread)
		}
		if c := Compress([]byte(ex.original)); !bytes.Equal(c, ex.data) {
			t.Errorf("Compress(%q) = % x, want % x", ex.original, c, ex.data)
		}
	}
}

func inputs() [][]byte {
	r := rng(12345)
	var in [][]byte
	for n := 0; n <= 70; n++ { // every small size, across the 32 and 64 flag edges
		p := make([]byte, n)
		for i := range p {
			p[i] = byte('a' + r.n(3))
		}
		in = append(in, p)
		in = append(in, bytes.Repeat([]byte{7}, n))
	}
	for _, n := range []int{279, 280, 281, 282, 8191, 8192, 8193, 8194, 8195, 20000, 65538, 65539, 65540, 65541, 65542, 131077, 140000} {
		in = append(in, bytes.Repeat([]byte{'x'}, n)) // runs at every edge of the length
		p := make([]byte, n)
		for i := range p {
			p[i] = byte(r.next() >> 56)
		}
		in = append(in, p) // noise
		q := make([]byte, n)
		for i := range q { // a little alphabet, a period just over the window
			q[i] = byte(r.n(4))
		}
		in = append(in, q)
	}
	// A repeat exactly 8192 back can be a match; one 8193 back cannot.
	for _, d := range []int{8191, 8192, 8193} {
		p := make([]byte, d)
		for i := range p {
			p[i] = byte(r.next() >> 56)
		}
		in = append(in, append(append([]byte{}, p...), p[:100]...))
	}
	return in
}

func TestCompressRoundTrip(t *testing.T) {
	for i, src := range inputs() {
		data := Compress(src)
		got, tr, err := Decompress(data, len(src))
		if err != nil {
			t.Fatalf("input %d (%d bytes): %v", i, len(src), err)
		}
		if !bytes.Equal(got, src) {
			t.Fatalf("input %d (%d bytes): round trip differs", i, len(src))
		}
		for _, it := range tr.Items {
			if it.Match && (it.Distance > MaxDistance || it.Length > MaxMatch || it.Length < MinMatch) {
				t.Fatalf("input %d: match %+v outside the limits", i, it)
			}
		}
		// [MS-XCA] 2.3.4 ends with a spare flag word only when the last is full.
		wantUnread := 0
		if len(tr.Items)%32 == 0 {
			wantUnread = 4
		}
		if tr.Unread != wantUnread {
			t.Fatalf("input %d: %d bytes unread, want %d", i, tr.Unread, wantUnread)
		}
	}
}

func TestCompressFindsFarMatch(t *testing.T) {
	r := rng(5)
	p := make([]byte, 8192)
	for i := range p {
		p[i] = byte(r.next() >> 56)
	}
	for _, d := range []int{8192, 8193} {
		// 8192 bytes of noise, one more byte when d is 8193, then the first 50 again.
		src := append([]byte{}, p...)
		if d == 8193 {
			src = append(src, 0xEE)
		}
		src = append(src, p[:50]...)
		_, tr, err := Decompress(Compress(src), len(src))
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, it := range tr.Items {
			if it.Match && it.Distance == 8192 && it.Length == 50 {
				found = true
			}
		}
		if found != (d == 8192) {
			t.Errorf("repeat %d back: match of 50 from 8192 found = %v", d, found)
		}
	}
}

func TestCompressMessageRoundTrip(t *testing.T) {
	for i, src := range inputs() {
		for _, bs := range []int{1, 7, 100, 65536, 1 << 20} {
			if bs < 100 && len(src) > 300 {
				continue
			}
			msg := CompressMessage(src, bs)
			got, blocks, err := DecompressMessage(msg)
			if err != nil || !bytes.Equal(got, src) {
				t.Fatalf("input %d, blocks of %d: differs (%v)", i, bs, err)
			}
			want := (len(src) + bs - 1) / bs
			if want == 0 {
				want = 1
			}
			if len(blocks) != want {
				t.Fatalf("input %d, blocks of %d: %d blocks, want %d", i, bs, len(blocks), want)
			}
		}
	}
}

// Blocks of random items in random forms: what the Builder says they stand
// for is what Decompress gives back, and Decompress sees the items as written.
func TestBuilderRoundTrip(t *testing.T) {
	r := rng(99)
	for round := 0; round < 400; round++ {
		var b Builder
		type want struct{ d, l int }
		var ws []want
		for n := 1 + r.n(120); n > 0; n-- {
			if b.Len() == 0 || r.n(3) == 0 {
				b.Literal(byte(r.next() >> 56))
				ws = append(ws, want{0, 1})
				continue
			}
			d := 1 + r.n(b.Len())
			if d > MaxDistance {
				d = MaxDistance
			}
			var l int
			var form Form
			switch r.n(6) {
			case 0:
				l, form = 3+r.n(7), FormBits
			case 1:
				l, form = 10+r.n(15), FormNibble
			case 2:
				l, form = 25+r.n(255), FormByte
			case 3:
				l, form = 3+r.n(400), FormWord
			case 4:
				l, form = 3+r.n(70000-3), FormShortest
				if l > MaxMatch {
					l = MaxMatch
				}
			default:
				l, form = 3+r.n(40), FormShortest
			}
			b.MatchForm(d, l, form)
			ws = append(ws, want{d, l})
		}
		b.FillFlags(uint32(r.next()))
		if b.HalfByteOpen() {
			b.FillHalfByte(byte(r.n(16)))
		}
		got, tr, err := Decompress(b.Data(), b.Len())
		if err != nil {
			t.Fatalf("round %d: %v", round, err)
		}
		if !bytes.Equal(got, b.Original()) {
			t.Fatalf("round %d: differs", round)
		}
		if tr.Unread != 0 || len(tr.Items) != len(ws) {
			t.Fatalf("round %d: %d unread, %d items, want 0 and %d", round, tr.Unread, len(tr.Items), len(ws))
		}
		for i, it := range tr.Items {
			if it.Length != ws[i].l || (it.Match && it.Distance != ws[i].d) {
				t.Fatalf("round %d item %d: %+v, want %+v", round, i, it, ws[i])
			}
		}
	}
}

func TestBuilderRefuses(t *testing.T) {
	for name, f := range map[string]func(){
		"before first byte": func() { new(Builder).Literal('a').Match(2, 3) },
		"no bytes at all":   func() { new(Builder).Match(1, 3) },
		"too far":           func() { new(Builder).Literals(make([]byte, 9000)).Match(8193, 3) },
		"too short":         func() { new(Builder).Literal('a').Match(1, 2) },
		"too long":          func() { new(Builder).Literal('a').Match(1, 65539) },
		"wrong form":        func() { new(Builder).Literal('a').MatchForm(1, 10, FormBits) },
		"wrong form 2":      func() { new(Builder).Literal('a').MatchForm(1, 24, FormByte) },
		"no half byte":      func() { new(Builder).Literal('a').FillHalfByte(1) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: no panic", name)
				}
			}()
			f()
		}()
	}
}

func TestDecompressRefuses(t *testing.T) {
	for name, c := range map[string]struct {
		data []byte
		size int
	}{
		"no flag word":            {nil, 1},
		"short flag word":         {[]byte{0, 0, 0}, 1},
		"no literal":              {[]byte{0, 0, 0, 0}, 1},
		"second literal missing":  {[]byte{0, 0, 0, 0, 'a'}, 2},
		"match first":             {[]byte{0, 0, 0, 0x80, 0, 0}, 3},
		"match before first byte": {[]byte{0, 0, 0, 0x40, 'a', 0x08, 0}, 4},
		"match past the size":     {[]byte{0, 0, 0, 0x40, 'a', 0x01, 0}, 4},
		"match cut short":         {[]byte{0, 0, 0, 0x40, 'a', 0x00}, 4},
		"half byte missing":       {[]byte{0, 0, 0, 0x40, 'a', 0x07, 0}, 11},
		"length byte missing":     {[]byte{0, 0, 0, 0x40, 'a', 0x07, 0, 0x0f}, 30},
		"length word cut short":   {[]byte{0, 0, 0, 0x40, 'a', 0x07, 0, 0x0f, 0xff, 0x20}, 300},
	} {
		if out, _, err := Decompress(c.data, c.size); err == nil {
			t.Errorf("%s: no error, %q", name, out)
		}
	}
	if out, tr, err := Decompress([]byte{0, 0, 0, 0x40, 'a', 0x00, 0}, 4); err != nil || string(out) != "aaaa" || tr.Unread != 0 {
		t.Errorf("the good neighbour of the cases above: %q, %v", out, err)
	}
	for name, msg := range map[string][]byte{
		"short header": {1, 0, 0, 0, 5, 0, 0},
		"short data":   {1, 0, 0, 0, 5, 0, 0, 0, 0, 0, 0, 0},
	} {
		if _, _, err := DecompressMessage(msg); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if out, blocks, err := DecompressMessage(nil); err != nil || len(out) != 0 || len(blocks) != 0 {
		t.Errorf("no blocks: %v", err)
	}
}

// The sums of [MS-SSAS] 3.2.5 for a 16-bit length below 22 go below zero on
// the way and come back: the length is the 16 bits plus 3, whatever they are.
func TestWordLengthIsWordPlusThree(t *testing.T) {
	for _, w := range []int{0, 1, 21, 22, 276, 277, 65535} {
		data := []byte{0, 0, 0, 0x40, 'a', 0x07, 0, 0x0f, 0xff, byte(w), byte(w >> 8)}
		out, tr, err := Decompress(data, w+4)
		if err != nil || len(out) != w+4 || tr.Items[1].Length != w+3 || tr.Items[1].Word != w {
			t.Errorf("word %d: %v, %+v", w, err, tr)
		}
	}
}

func FuzzCompress(f *testing.F) {
	f.Add([]byte("abcabcabcabc"), uint16(5))
	f.Add([]byte{}, uint16(1))
	f.Fuzz(func(t *testing.T, src []byte, bs uint16) {
		msg := CompressMessage(src, int(bs)+1)
		got, _, err := DecompressMessage(msg)
		if err != nil || !bytes.Equal(got, src) {
			t.Fatalf("round trip: %v", err)
		}
	})
}

// Whatever bytes it is given, Decompress gives an error or a result of the
// size asked for, and never leaves its buffers.
func FuzzDecompress(f *testing.F) {
	f.Add([]byte{0xff, 0xff, 0xff, 0x1f, 0x61, 0x62, 0x63, 0x17, 0x00, 0x0f, 0xff, 0x26, 0x01}, uint32(300))
	f.Fuzz(func(t *testing.T, data []byte, size uint32) {
		size %= 1 << 18
		out, _, err := Decompress(data, int(size))
		if err == nil && len(out) != int(size) {
			t.Fatalf("%d bytes, want %d", len(out), size)
		}
	})
}
