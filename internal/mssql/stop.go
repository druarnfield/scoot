package mssql

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// A stop is a run's cancel and the limit of what tidies up after it. Each
// piece of that (the rollback of a transaction, the drop of a load table, a
// record of the run) has a time of its own; the limit is on their sum,
// counted from the cancel.
type stop struct {
	// run is the context whose cancel is the stop.
	run   context.Context
	limit time.Duration

	once sync.Once
	// by is when the limit comes, set once the run is cancelled.
	by time.Time
}

type stopKey struct{}

// WithStopLimit gives a run's context a limit for what tidies up after its
// cancel: a context made of it by AfterStop does not last past the limit,
// and neither does the wait for the rollback of a transaction begun under
// it. release is called when the run is over.
func WithStopLimit(ctx context.Context, limit time.Duration) (run context.Context, release func()) {
	s := &stop{run: ctx, limit: limit}
	// The limit counts from the cancel itself, not from the first piece of
	// clean-up to ask what is left of it.
	noted := context.AfterFunc(ctx, func() { s.deadline() })
	return context.WithValue(ctx, stopKey{}, s), func() { noted() }
}

// deadline is when the stop's limit comes; ok is false while the run has not
// been cancelled.
func (s *stop) deadline() (by time.Time, ok bool) {
	if s.run.Err() == nil {
		return time.Time{}, false
	}
	s.once.Do(func() { s.by = time.Now().Add(s.limit) })
	return s.by, true
}

// stopDeadline is when the limit of the stop of ctx's run comes; ok is false
// when the run has no limit or was not cancelled.
func stopDeadline(ctx context.Context) (by time.Time, ok bool) {
	s, _ := ctx.Value(stopKey{}).(*stop)
	if s == nil {
		return time.Time{}, false
	}
	return s.deadline()
}

// AfterStop gives the context of one piece of what tidies up after a run
// failed or was cancelled. It is not cancelled with the run, and lasts for
// the piece's own time or until the limit of the run's stop, whichever is
// first. A stop that comes while the piece is at work ends it at the limit
// too.
func AfterStop(ctx context.Context, own time.Duration) (context.Context, context.CancelFunc) {
	end := time.Now().Add(own)
	s, _ := ctx.Value(stopKey{}).(*stop)
	if s == nil {
		return context.WithDeadline(context.WithoutCancel(ctx), end)
	}
	if by, stopped := s.deadline(); stopped {
		if by.Before(end) {
			end = by
		}
		return context.WithDeadline(context.WithoutCancel(ctx), end)
	}
	piece, cancel := context.WithDeadline(context.WithoutCancel(ctx), end)
	unhook := context.AfterFunc(s.run, func() {
		by, _ := s.deadline()
		limit := time.NewTimer(time.Until(by))
		defer limit.Stop()
		select {
		case <-limit.C:
			cancel()
		case <-piece.Done():
		}
	})
	return piece, func() {
		unhook()
		cancel()
	}
}

// StopGaveUp returns nil while ctx's run has time for what tidies up after
// it. Once the run was cancelled and the limit of its stop has come, it is
// the error of whatever is left of that: it is given up, and the error says
// why.
func StopGaveUp(ctx context.Context) error {
	s, _ := ctx.Value(stopKey{}).(*stop)
	if s == nil {
		return nil
	}
	if by, ok := s.deadline(); !ok || time.Now().Before(by) {
		return nil
	}
	return fmt.Errorf("the run was stopped %g seconds ago, and a stopped run gives up then what it has left to do", s.limit.Seconds())
}
