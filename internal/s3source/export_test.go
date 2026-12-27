package s3source

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/aws/smithy-go/logging"
)

// Limits shortens the waits no setting changes, for one test.
func Limits(t *testing.T, connect, silent time.Duration) {
	was := [2]time.Duration{connectWithin, silence}
	connectWithin, silence = connect, silent
	t.Cleanup(func() { connectWithin, silence = was[0], was[1] })
}

// Pages has a listing ask for so many names a page, for one test.
func Pages(t *testing.T, names int32) {
	was := pageSize
	pageSize = names
	t.Cleanup(func() { pageSize = was })
}

// SDKLines keeps every line the SDK logs, for one test, in place of
// throwing them away, and gives them.
func SDKLines(t *testing.T) func() []string {
	kept := &lines{}
	was := logger
	logger = kept
	t.Cleanup(func() { logger = was })
	return kept.all
}

type lines struct {
	mu   sync.Mutex
	kept []string
}

func (l *lines) Logf(class logging.Classification, format string, v ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.kept = append(l.kept, string(class)+": "+fmt.Sprintf(format, v...))
}

func (l *lines) all() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.kept...)
}
