package xmla

import (
	"testing"
	"time"
)

// OpenLimit and EndSessionWait are the two fixed waits, shown to the tests.
func OpenLimit() time.Duration      { return openLimit }
func EndSessionWait() time.Duration { return endSessionWait }

// SetOpenLimit shortens Open's fixed limit for one test.
func SetOpenLimit(t *testing.T, d time.Duration) {
	old := openLimit
	openLimit = d
	t.Cleanup(func() { openLimit = old })
}

// SetEndSessionWait shortens Close's wait for one test.
func SetEndSessionWait(t *testing.T, d time.Duration) {
	old := endSessionWait
	endSessionWait = d
	t.Cleanup(func() { endSessionWait = old })
}
