package mssql

import (
	"bytes"
	"encoding/binary"
	"math/rand"
	"testing"
)

// The printer without math/big gives the bytes the one with it gives, for
// every length, scale and sign, the edges and a spread of random values.
func TestDecodeDecimalMatchesBig(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	check := func(lo, hi uint64, size int, sign byte, scale uint8) {
		t.Helper()
		var w [16]byte
		binary.LittleEndian.PutUint64(w[:8], lo)
		binary.LittleEndian.PutUint64(w[8:], hi)
		for _, b := range w[size:] {
			if b != 0 {
				return // the value does not fit this length
			}
		}
		buf := append([]byte{sign}, w[:size]...)
		got, want := decodeDecimal(38, scale, buf), decodeDecimalBig(38, scale, buf)
		if !bytes.Equal(got, want) {
			t.Fatalf("size %d sign %d scale %d lo %d hi %d: %q, math/big gives %q", size, sign, scale, lo, hi, got, want)
		}
	}
	// 10^38 - 1, the largest value a decimal(38) holds.
	const maxHi, maxLo = 5421010862427522170, 687399551400673279
	edges := [][2]uint64{{0, 0}, {1, 0}, {9, 0}, {10, 0}, {1<<32 - 1, 0}, {1 << 32, 0}, {1e19 - 1, 0}, {1e19, 0}, {1<<64 - 1, 0},
		{0, 1}, {1<<64 - 1, 1}, {maxLo, maxHi}, {maxLo - 1, maxHi}, {1<<64 - 1, 1<<64 - 1}}
	for _, size := range []int{4, 8, 12, 16} {
		for scale := 0; scale <= 38; scale++ {
			for _, sign := range []byte{0, 1} {
				for _, e := range edges {
					check(e[0], e[1], size, sign, uint8(scale))
				}
				for range 300 {
					lo, hi := rng.Uint64()>>uint(rng.Intn(64)), rng.Uint64()>>uint(rng.Intn(64))
					if size <= 8 {
						hi = 0
					}
					if size == 4 {
						lo &= 1<<32 - 1
					}
					if size == 12 {
						hi &= 1<<32 - 1
					}
					check(lo, hi, size, sign, uint8(scale))
				}
			}
		}
	}
}
