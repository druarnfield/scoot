package xpress

// Compress returns the DATA of one block that the algorithm of [MS-SSAS]
// 3.2.5 decompresses to src.
//
// It follows the Plain LZ77 compressor of [MS-XCA] 2.3.4 in what it writes:
// a match is at least 3 bytes and at most 8,192 bytes back, each length has
// its shortest encoding, the flags left over are ones, and a flag word of
// ones follows when the last word is full. It leaves [MS-XCA] in one place:
// a match longer than 65,538 bytes, which [MS-XCA] writes with a 32-bit
// length that [MS-SSAS] 3.2.5 does not read, is written as several matches.
//
// The search for a match is [MS-XCA]'s to leave open; here it is the longest
// of the matches found on a short chain of earlier places with the same
// first three bytes, and the nearest of those when lengths tie.
func Compress(src []byte) []byte {
	const (
		hashBits = 15
		maxChain = 64
	)
	var b Builder
	head := make([]int32, 1<<hashBits) // 1 + the last place with this hash
	prev := make([]int32, len(src))    // 1 + the place before it with the same hash
	hash := func(i int) uint32 {
		v := uint32(src[i]) | uint32(src[i+1])<<8 | uint32(src[i+2])<<16
		return (v * 2654435761) >> (32 - hashBits)
	}
	insert := func(i int) {
		if i+2 < len(src) {
			h := hash(i)
			prev[i] = head[h]
			head[h] = int32(i + 1)
		}
	}
	for i := 0; i < len(src); {
		bestLen, bestDist := 0, 0
		if i+2 < len(src) {
			limit := len(src) - i
			if limit > MaxMatch {
				limit = MaxMatch
			}
			c := int(head[hash(i)]) - 1
			for n := 0; c >= 0 && n < maxChain && i-c <= MaxDistance; n++ {
				l := 0
				for l < limit && src[c+l] == src[i+l] {
					l++
				}
				if l > bestLen {
					bestLen, bestDist = l, i-c
					if l == limit {
						break
					}
				}
				c = int(prev[c]) - 1
			}
		}
		if bestLen < MinMatch {
			b.Literal(src[i])
			insert(i)
			i++
			continue
		}
		b.Match(bestDist, bestLen)
		// Every place in a short match is remembered; in a long one, only
		// its ends, which keeps a long run cheap.
		if bestLen <= 512 {
			for j := i; j < i+bestLen; j++ {
				insert(j)
			}
		} else {
			for j := i; j < i+256; j++ {
				insert(j)
			}
			for j := i + bestLen - 256; j < i+bestLen; j++ {
				insert(j)
			}
		}
		i += bestLen
	}
	b.EndAsXCA()
	return b.Data()
}

// CompressMessage returns a message of [MS-SSAS] 2.1.4 blocks for src, each
// block holding at most blockSize original bytes ("The message can be
// divided into multiple compression data blocks", [MS-SSAS] 3.2.4). An empty
// src gives one block of no bytes.
func CompressMessage(src []byte, blockSize int) []byte {
	if blockSize < 1 {
		panic("xpress: block size below 1")
	}
	var msg []byte
	for {
		n := len(src)
		if n > blockSize {
			n = blockSize
		}
		msg = AppendBlock(msg, n, Compress(src[:n]))
		src = src[n:]
		if len(src) == 0 {
			return msg
		}
	}
}
