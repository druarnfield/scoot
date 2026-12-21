package main

import (
	"context"
	"sync/atomic"
	"time"
)

// countingSink drops every value, counts rows and cancels a context at a
// row count.
type countingSink struct {
	ctx         context.Context
	cancel      context.CancelFunc
	at          int64
	heed        bool
	rows        atomic.Int64
	cancelledAt time.Time
}

func (k *countingSink) RawValue(int, []byte) error { return nil }
func (k *countingSink) RawRepeat(int) error        { return nil }
func (k *countingSink) RawRowEnd() error {
	n := k.rows.Add(1)
	if n == k.at {
		k.cancelledAt = time.Now()
		k.cancel()
	}
	if k.heed && k.ctx.Err() != nil {
		return context.Cause(k.ctx)
	}
	return nil
}
