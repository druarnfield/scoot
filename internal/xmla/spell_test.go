package xmla

import "testing"

// The spellings seen in text replies on #572, #573 and #578.
func TestSpellDouble(t *testing.T) {
	// Worked out as the server works them out, not folded by the compiler.
	twelve, tenth, four, three, seven := 12.0, 0.1, 4.0, 3.0, 7.0
	for _, c := range []struct {
		f    float64
		want string
	}{
		{0.1, "1.E-1"}, {2, "2."}, {1.0 / 3, "3.333333333333333E-1"}, {1.5e300, "1.5E300"}, {42.5, "4.25E1"},
		{316.57142857142855, "3.1657142857142855E2"}, {309.68258820855663, "3.0968258820855663E2"}, {5e-324, "5.E-324"},
		{twelve * tenth, "1.2000000000000001"}, {-four / three, "-1.3333333333333332"}, {0, "0"}, {three / seven, "4.2857142857142854E-1"},
	} {
		if got := spellDouble(c.f, 1, 17); got != c.want {
			t.Errorf("%v is spelled %q, and the server spells it %q", c.f, got, c.want)
		}
	}
	if got := spellDouble(float64(float32(0.1)), 9, 9); got != "1.00000001E-1" {
		t.Errorf("a 4-byte real 0.1 is spelled %q, and the server spells it 1.00000001E-1", got)
	}
}
