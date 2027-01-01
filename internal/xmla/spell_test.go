package xmla

import "testing"

// The spellings seen in text replies on #572 and #573. One is left out: the
// server printed a double as 3.1657142857142855E2, whose correctly rounded
// 17 digits end in 56. The live comparison counts such cells.
func TestSpellDouble(t *testing.T) {
	for _, c := range []struct {
		f    float64
		want string
	}{
		{0.1, "1.E-1"}, {2, "2."}, {1.0 / 3, "3.333333333333333E-1"},
		{1.5e300, "1.5E300"}, {42.5, "4.25E1"},
	} {
		if got := spellDouble(c.f, 15, 17); got != c.want {
			t.Errorf("%v is spelled %q, and the server spells it %q", c.f, got, c.want)
		}
	}
	if got := spellDouble(float64(float32(0.1)), 9, 9); got != "1.00000001E-1" {
		t.Errorf("a 4-byte real 0.1 is spelled %q, and the server spells it 1.00000001E-1", got)
	}
}
