package duck

import "context"

// traceKey carries the function that is told each statement.
type traceKey struct{}

// WithTrace returns a context under which each statement scoot sends, to a
// source, to the environment or to DuckDB over a staged extract, is first
// given to fn, and so is the reason of a connection that was lost. fn may be called from several goroutines. Credentials are
// never traced: they go in a secret, which is not a statement anyone is
// told.
func WithTrace(ctx context.Context, fn func(statement string)) context.Context {
	return context.WithValue(ctx, traceKey{}, fn)
}

// TraceLost tells the context's trace function, if it has one, that a
// connection was lost and the driver's own reason. The error a user reads is
// scoot's, without the reason (ADR 0018), and this is the one place it is kept.
func TraceLost(ctx context.Context, lost, reason string) {
	Trace(ctx, lost+"; the driver's reason: "+reason)
}

// Trace tells the context's trace function, if it has one, a statement
// about to be sent.
func Trace(ctx context.Context, statement string) {
	if fn, ok := ctx.Value(traceKey{}).(func(string)); ok {
		fn(statement)
	}
}
