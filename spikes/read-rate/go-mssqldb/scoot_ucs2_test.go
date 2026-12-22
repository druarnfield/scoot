//go:build !386 && !arm && !mips && !mipsle

package mssql

import (
	"encoding/binary"
	"math/rand"
	"testing"
	"unicode/utf16"
)

// The one-pass decode gives the string utf16.Decode gives: ASCII, accented
// and wide characters, surrogate pairs, and surrogates with no partner.
func TestUcs22strMatchesUtf16Decode(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	units := []uint16{'a', 'Z', '0', ' ', 0, 0x7f, 0x80, 0xe9, 0xff, 0x100, 0x7ff, 0x800, 0x20ac, 0xd7ff,
		0xd800, 0xdbff, 0xdc00, 0xdfff, 0xe000, 0xfffd, 0xffff}
	for n := 0; n <= 40; n++ {
		for range 2000 {
			u := make([]uint16, n)
			for i := range u {
				u[i] = units[rng.Intn(len(units))]
				if rng.Intn(3) == 0 {
					u[i] = uint16('a' + rng.Intn(26)) // mostly ASCII, as real text is
				}
			}
			b := make([]byte, 2*n)
			for i, x := range u {
				binary.LittleEndian.PutUint16(b[2*i:], x)
			}
			got, err := ucs22str(b)
			if err != nil {
				t.Fatal(err)
			}
			if want := string(utf16.Decode(u)); got != want {
				t.Fatalf("%x: %q, utf16.Decode gives %q", u, got, want)
			}
		}
	}
}
