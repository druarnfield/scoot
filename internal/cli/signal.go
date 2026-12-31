package cli

import (
	"context"
	"fmt"
	"os"
	"sync"
	"syscall"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
)

// EventSignalReceived is the one event the command line writes itself: the
// engine knows nothing about signals.
const EventSignalReceived engine.EventKind = "signal_received"

// DefaultStopWithin is how long a cancelled command is given to stop. A
// cancelled run stops in a few seconds, and gives up by itself what it has
// not tidied up 7 seconds after the signal: the engine's limit of a stop
// (#511). This limit is a second one, behind the engine's and well after it,
// for what the engine's does not reach: a statement scoot cannot leave, in
// DuckDB or on a source.
const DefaultStopWithin = 15 * time.Second

// signals turns SIGINT and SIGTERM into the cancellation of a command. The
// first one cancels it, and the command then stops by itself; a second one,
// or StopWithin passing, ends the process at once.
type signals struct {
	mu sync.Mutex
	// first is the signal that cancelled the command, or nil.
	first os.Signal
	stop  chan struct{}
	gone  chan struct{}
}

// watch starts listening. The returned context is cancelled by the first
// signal.
func (a App) watch(ctx context.Context) (context.Context, *signals) {
	ctx, cancel := context.WithCancel(ctx)
	s := &signals{stop: make(chan struct{}), gone: make(chan struct{})}
	go func() {
		defer close(s.gone)
		defer cancel()
		var first os.Signal
		select {
		case first = <-a.Signals:
		case <-s.stop:
			return
		}
		s.mu.Lock()
		s.first = first
		s.mu.Unlock()
		a.log.Event(engine.Event{
			Event: EventSignalReceived, Level: engine.LevelWarn, RunID: a.log.lastRunID(),
			Message: fmt.Sprintf("received %s: stopping", signalName(first)),
		})
		cancel()
		within := a.StopWithin
		if within <= 0 {
			within = DefaultStopWithin
		}
		late := time.NewTimer(within)
		defer late.Stop()
		select {
		case <-a.Signals:
		case <-late.C:
			a.log.Event(engine.Event{
				Event: engine.EventLog, Level: engine.LevelWarn, RunID: a.log.lastRunID(),
				Message: fmt.Sprintf("the run did not stop within %s of the signal: ending it now; the next run marks what it left as interrupted", within),
			})
		case <-s.stop:
			return
		}
		// The same code as the first signal's, whichever came second.
		if a.Exit != nil {
			a.Exit(signalExit(first))
		}
	}()
	return ctx, s
}

// done stops listening and returns the signal that cancelled the command,
// or nil when none came.
func (s *signals) done() os.Signal {
	close(s.stop)
	<-s.gone
	return s.received()
}

func (s *signals) received() os.Signal {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.first
}

func signalName(s os.Signal) string {
	switch s {
	case syscall.SIGINT:
		return "SIGINT"
	case syscall.SIGTERM:
		return "SIGTERM"
	}
	return s.String()
}

// signalExit is the exit code of a command a signal ended: 128 and the
// signal's number.
func signalExit(s os.Signal) int {
	if s == syscall.SIGINT {
		return ExitSIGINT
	}
	return ExitSIGTERM
}
