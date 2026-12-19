package main

import (
	"context"
	"time"
)

// feed hands out batches of generated rows, either directly (generated on the caller's goroutine)
// or from a second goroutine through a bounded channel (batches of 2000, capacity 4).
type feed struct {
	n, failAt int
	i         int
	buf       []Row
	ch        chan msg
	stop      chan struct{}
	rows      int
	payload   int
}

type msg struct {
	rows []Row
	err  error
}

type feedOpts struct {
	n, failAt int
	useChan   bool
	stallAt   int           // producer sleeps stallFor once it reaches this row (channel mode only)
	stallFor  time.Duration //
}

func newFeed(o feedOpts) *feed {
	f := &feed{n: o.n, failAt: o.failAt}
	if !o.useChan {
		f.buf = make([]Row, 2048)
		return f
	}
	f.ch = make(chan msg, 4)
	f.stop = make(chan struct{})
	go func() {
		defer close(f.ch)
		send := func(m msg) bool {
			select {
			case f.ch <- m:
				return true
			case <-f.stop:
				return false
			}
		}
		for i := 0; i < o.n; {
			if o.stallAt > 0 && i >= o.stallAt {
				time.Sleep(o.stallFor)
				o.stallAt = 0
			}
			b := make([]Row, 0, 2000) // fresh slice per batch, like a reader would
			for len(b) < 2000 && i < o.n {
				if o.failAt > 0 && i == o.failAt {
					send(msg{rows: b, err: errInjected})
					return
				}
				b = b[:len(b)+1]
				gen(i, &b[len(b)-1])
				i++
			}
			if !send(msg{rows: b}) {
				return
			}
		}
	}()
	return f
}

// next returns the next batch; (nil, nil) means end of data.
func (f *feed) next() ([]Row, error) {
	var b []Row
	if f.ch != nil {
		m, ok := <-f.ch
		if !ok {
			return nil, nil
		}
		b = m.rows
		if m.err != nil {
			f.rows += len(b)
			return b, m.err
		}
	} else {
		if f.i >= f.n {
			return nil, nil
		}
		b = f.buf[:0]
		for len(b) < 2048 && f.i < f.n {
			if f.failAt > 0 && f.i == f.failAt {
				f.rows += len(b)
				return b, errInjected
			}
			b = b[:len(b)+1]
			gen(f.i, &b[len(b)-1])
			f.i++
		}
	}
	f.rows += len(b)
	return b, nil
}

func (f *feed) close() {
	if f.stop != nil {
		close(f.stop)
	}
}

var _ = context.Background
