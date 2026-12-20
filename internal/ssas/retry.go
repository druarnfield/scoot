package ssas

// A chunk that fails is read again (SSAS spec #123, sections 7 and 9): twice,
// so three attempts, each on a new connection, and only after a failure
// another attempt can cure.

import (
	"context"
	"errors"
	"fmt"

	"github.com/druarnfield/scoot/internal/xmla"
)

// retries is how many times a chunk that failed is read again.
const retries = 2

// Retry is one failed attempt that is tried again.
type Retry struct {
	// Value is the chunk value of the chunk; nil when the extract is not
	// chunked, and for the first connection to the source, which is opened
	// before any statement is known.
	Value *ChunkValue
	// Attempt is the attempt that failed, counted from 1, and Of how many
	// there can be.
	Attempt, Of int
	// Err is why this attempt failed.
	Err error
}

// AttemptsError is the error of a chunk that was tried again and failed
// all the same: how many attempts were made, and why the last one failed.
// A failure that was never tried again is not one.
type AttemptsError struct {
	Attempts int
	Err      error
}

func (e *AttemptsError) Error() string {
	return fmt.Sprintf("after %d attempts: %v", e.Attempts, e.Err)
}
func (e *AttemptsError) Unwrap() error { return e.Err }

// retriable reports whether another attempt can cure the failure of one
// made under ctx: a connection that could not be opened or was lost, the
// stale session among them, or a statement error the client marked
// transient. A refused login, a response that broke the protocol, any other
// statement error, a cancel and the time limit are not.
func retriable(ctx context.Context, err error) bool {
	var (
		limit *TimeLimitError
		e     *xmla.Error
	)
	if ctx.Err() != nil || errors.As(err, &limit) || !errors.As(err, &e) {
		return false
	}
	return e.Kind == xmla.Connection || e.Kind == xmla.Statement && e.Transient
}

// tries counts the attempts at one chunk.
type tries struct {
	value   *ChunkValue
	retried func(Retry)
	// failed is how many attempts failed and were tried again.
	failed int
}

// again reports whether the chunk is tried again after an attempt under
// ctx failed with err, and tells of the retry when it is.
func (t *tries) again(ctx context.Context, err error) bool {
	if t.failed >= retries || !retriable(ctx, err) {
		return false
	}
	t.failed++
	if t.retried != nil {
		t.retried(Retry{Value: t.value, Attempt: t.failed, Of: retries + 1, Err: err})
	}
	return true
}

// spent is the error of the chunk, whose last attempt failed with err and
// is not tried again.
func (t *tries) spent(err error) error {
	if t.failed == 0 {
		return err
	}
	return &AttemptsError{Attempts: t.failed + 1, Err: err}
}

// OpenRetrying is Open, tried again as a chunk is: the first connection of
// an extract is the first chunk's, and the attempts it took count against
// that chunk. retried, when not nil, is told of each failed attempt that is
// tried again.
func OpenRetrying(ctx context.Context, cfg Config, retried func(Retry)) (*Connection, error) {
	t := &tries{retried: retried}
	for {
		conn, err := Open(ctx, cfg)
		if err == nil {
			conn.failed = t.failed
			return conn, nil
		}
		if !t.again(ctx, err) {
			return nil, t.spent(err)
		}
	}
}

// Reopen closes the connection and opens it again as it was first opened:
// a new socket, a new login and a new session. After an error the
// connection is closed, and may be reopened again.
func (c *Connection) Reopen(ctx context.Context) error {
	c.Close()
	fresh, err := Open(ctx, c.cfg)
	if err != nil {
		return err
	}
	c.conn, c.addr = fresh.conn, fresh.addr
	return nil
}
