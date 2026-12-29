package ftpsource

import (
	"testing"
	"time"
)

// Limits shortens the waits no setting changes, for one test.
func Limits(t *testing.T, connect, silent, closing time.Duration) {
	was := [3]time.Duration{connectWithin, silence, closeWithin}
	connectWithin, silence, closeWithin = connect, silent, closing
	t.Cleanup(func() { connectWithin, silence, closeWithin = was[0], was[1], was[2] })
}

// Redirect has every socket opened to the address to gives for the one asked
// for, for one test.
func Redirect(t *testing.T, to func(address string) string) {
	was := redirect
	redirect = to
	t.Cleanup(func() { redirect = was })
}
