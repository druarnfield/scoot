package xmla

import (
	"bytes"
	"encoding/binary"
	"math/rand/v2"
	"testing"
)

// compressForTest writes a block the decoders read: a greedy match finder
// over a table of three-byte starts, and the length forms of [MS-SSAS] 2.1.4.
func compressForTest(src []byte) []byte {
	var out []byte
	flagAt, flagBits := -1, 0
	var flags uint32
	nibbleAt := -1
	flag := func(match bool) {
		if flagBits == 0 {
			flagAt = len(out)
			out = append(out, 0, 0, 0, 0)
			flags, flagBits = 0, 32
		}
		flagBits--
		if match {
			flags |= 1 << flagBits
		}
		if flagBits == 0 {
			binary.LittleEndian.PutUint32(out[flagAt:], flags)
		}
	}
	last := map[[3]byte]int{}
	for i := 0; i < len(src); {
		best, bestAt := 0, 0
		if i+3 <= len(src) {
			key := [3]byte{src[i], src[i+1], src[i+2]}
			if at, ok := last[key]; ok && i-at <= 8192 {
				n := 0
				for i+n < len(src) && src[at+n] == src[i+n] {
					n++
				}
				best, bestAt = n, at
			}
			last[key] = i
		}
		if best < 3 {
			flag(false)
			out = append(out, src[i])
			i++
			continue
		}
		flag(true)
		offset, length := i-bestAt-1, best-3
		sym := uint16(offset << 3)
		if length < 7 {
			out = binary.LittleEndian.AppendUint16(out, sym|uint16(length))
		} else {
			out = binary.LittleEndian.AppendUint16(out, sym|7)
			length -= 7
			low := min(length, 15)
			if nibbleAt < 0 {
				nibbleAt = len(out)
				out = append(out, byte(low))
			} else {
				out[nibbleAt] |= byte(low << 4)
				nibbleAt = -1
			}
			if length >= 15 {
				length -= 15
				if length < 255 {
					out = append(out, byte(length))
				} else {
					out = append(out, 255)
					out = binary.LittleEndian.AppendUint16(out, uint16(length+15+7+3-3))
				}
			}
		}
		i += best
	}
	if flagBits != 0 && flagAt >= 0 {
		// The bits not used are ones, as the server pads them (#549).
		flags |= 1<<flagBits - 1
		binary.LittleEndian.PutUint32(out[flagAt:], flags)
	}
	return out
}

func xmlLike(r *rand.Rand, n int) []byte {
	var b bytes.Buffer
	for b.Len() < n {
		b.WriteString("<row><id>")
		for range 1 + r.IntN(6) {
			b.WriteByte(byte('0' + r.IntN(10)))
		}
		b.WriteString("</id><note>")
		switch r.IntN(4) {
		case 0:
			b.WriteString(string(bytes.Repeat([]byte{'a'}, r.IntN(700))))
		case 1:
			b.WriteString(string(bytes.Repeat([]byte("ab"), r.IntN(200))))
		default:
			for range r.IntN(40) {
				b.WriteByte(byte(r.IntN(256)))
			}
		}
		b.WriteString("</note></row>")
	}
	return b.Bytes()[:n]
}

// The decoder that copies in runs gives what the research's decoder gives.
func TestDecompressBlockCopiesAgreesWithTheResearchDecoder(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 50))
	var storage []byte
	for _, n := range []int{0, 1, 2, 3, 31, 32, 33, 64, 500, 65535, 65535, 40000} {
		src := xmlLike(r, n)
		if n == 64 {
			src = []byte("0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ-+") // literals only
		}
		block := compressForTest(src)
		want, _, err := decompressBlock(block, len(src))
		if err != nil || !bytes.Equal(want, src) {
			t.Fatalf("%d bytes: the research's decoder does not read the test's block: %v", n, err)
		}
		got, err := decompressBlockCopies(block, len(src), storage)
		if err != nil || !bytes.Equal(got, src) {
			t.Fatalf("%d bytes: the decoder that copies in runs differs: %v", n, err)
		}
		storage = got
		for cut := range len(block) {
			if _, err := decompressBlockCopies(block[:cut], len(src), nil); err == nil && len(src) > 0 {
				// A block cut short may still hold all the output asks for
				// only when what was cut is padding.
				if _, _, slow := decompressBlock(block[:cut], len(src)); slow != nil {
					t.Fatalf("%d bytes cut to %d: read by one decoder and refused by the other", n, cut)
				}
			}
			if n > 600 {
				break
			}
		}
	}
}

func BenchmarkDecompressBlock(b *testing.B) {
	src := xmlLike(rand.New(rand.NewPCG(1, 2)), 65535)
	block := compressForTest(src)
	b.Run("research", func(b *testing.B) {
		b.SetBytes(int64(len(src)))
		for b.Loop() {
			decompressBlock(block, len(src))
		}
	})
	b.Run("copies", func(b *testing.B) {
		b.SetBytes(int64(len(src)))
		var storage []byte
		for b.Loop() {
			storage, _ = decompressBlockCopies(block, len(src), storage)
		}
	})
}
