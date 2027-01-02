package xmla

// The way a test reaches the switch that turns the rulings off
// (rulings_off.go). It is in a test file, so nothing a build holds can.

import "testing"

// SwitchTheRulingsOff makes both readers hand a number on without the
// rulings of the SSAS reader spec's section 6, until the test ends.
func SwitchTheRulingsOff(t *testing.T) {
	rulingsOff = true
	t.Cleanup(func() { rulingsOff = false })
}
