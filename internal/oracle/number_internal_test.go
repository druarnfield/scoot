package oracle

import (
	"math/rand"
	"testing"
)

// The one-pass reading of a short NUMBER gives what the general reading
// gives, value and refusal alike, for bytes as Oracle writes them and for
// bytes it never would.
func TestTheShortReadingOfANumberAgreesWithTheGeneralOne(t *testing.T) {
	random := rand.New(rand.NewSource(218))
	for range 2_000_000 {
		b := make([]byte, 1+random.Intn(13))
		neg := random.Intn(2) == 0
		// The exponent near the middle, where values fit, most of the time.
		b[0] = byte(0xC0 + random.Intn(11) - 1)
		if neg {
			b[0] = ^b[0]
		}
		for i := 1; i < len(b); i++ {
			switch random.Intn(40) {
			case 0:
				b[i] = byte(random.Intn(256)) // any byte at all
			default:
				b[i] = byte(1 + random.Intn(100))
				if neg {
					b[i] = byte(2 + random.Intn(100))
				}
			}
		}
		if neg && len(b) > 1 && random.Intn(4) != 0 {
			b[len(b)-1] = 102
		}
		if random.Intn(50) == 0 {
			b[0] = byte(random.Intn(256))
		}
		scale := random.Intn(19)
		got, gotErr := numberUnits(b, scale)
		want, wantErr := numberUnitsOfAny(b, scale)
		if got != want || gotErr != wantErr {
			t.Fatalf("% X at scale %d: the short reading gives %d, %v; the general one %d, %v", b, scale, got, gotErr, want, wantErr)
		}
	}
}
