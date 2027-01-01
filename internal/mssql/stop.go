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
// cancel: a statement under a context made of it by AfterStop is over by the
// limit, and so is the wait for the rollback of a transaction begun under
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

// pieceEnd is when a piece of the clean-up is asked to end: cancelGrace
// before the limit. A statement in flight then has that long for the server
// to confirm the cancel before its connection is closed, and is over by the
// limit, not half a second past it.
func pieceEnd(by time.Time) time.Time { return by.Add(-cancelGrace) }

// endsAt has cancel called when the run is stopped and at has come, where at
// is told from when the stop's limit comes; it gives up once piece is over.
// The stop may be there already or come later. unhook is called when the
// piece is over.
func (s *stop) endsAt(at func(by time.Time) time.Time, piece context.Context, cancel func()) (unhook func()) {
	stop := context.AfterFunc(s.run, func() {
		by, _ := s.deadline()
		limit := time.NewTimer(time.Until(at(by)))
		defer limit.Stop()
		select {
		case <-limit.C:
			cancel()
		case <-piece.Done():
		}
	})
	return func() { stop() }
}

// AfterStop gives the context of one piece of what tidies up after a run
// failed or was cancelled. It is not cancelled with the run, and lasts for
// the piece's own time or until cancelGrace before the limit of the run's
// stop (pieceEnd), whichever is first. A stop that comes while the piece is
// at work ends it then too.
func AfterStop(ctx context.Context, own time.Duration) (context.Context, context.CancelFunc) {
	end := time.Now().Add(own)
	s, _ := ctx.Value(stopKey{}).(*stop)
	if s == nil {
		return context.WithDeadline(context.WithoutCancel(ctx), end)
	}
	if by, stopped := s.deadline(); stopped {
		if last := pieceEnd(by); last.Before(end) {
			end = last
		}
		return context.WithDeadline(context.WithoutCancel(ctx), end)
	}
	piece, cancel := context.WithDeadline(context.WithoutCancel(ctx), end)
	unhook := s.endsAt(pieceEnd, piece, cancel)
	return piece, func() {
		unhook()
		cancel()
	}
}

// atStopLimit gives a context that ends when the limit of the stop of ctx's
// run comes, whether the run was stopped before or is stopped later, and
// never when the run has no limit or is not stopped. release is called when
// the wait it bounds is over.
func atStopLimit(ctx context.Context) (limit context.Context, release func()) {
	s, _ := ctx.Value(stopKey{}).(*stop)
	if s == nil {
		return context.Background(), func() {}
	}
	limit, cancel := context.WithCancel(context.Background())
	unhook := s.endsAt(func(by time.Time) time.Time { return by }, limit, cancel)
	return limit, func() {
		unhook()
		cancel()
	}
}

// StopGaveUp returns nil while ctx's run has time for what tidies up after
// it. Once the run was cancelled and no piece of that could be begun and be
// over by the limit of its stop (pieceEnd), it is the error of whatever is
// left: it is given up, and the error says why.
func StopGaveUp(ctx context.Context) error {
	s, _ := ctx.Value(stopKey{}).(*stop)
	if s == nil {
		return nil
	}
	if by, ok := s.deadline(); !ok || time.Now().Before(pieceEnd(by)) {
		return nil
	}
	return fmt.Errorf("a stopped run has %g seconds for what it has left to do, and they are used up", s.limit.Seconds())
}
