package duck

import "context"

// traceKey carries the function that is told each statement.
type traceKey struct{}

// WithTrace returns a context under which each statement scoot sends, to a
// source, to the environment or to DuckDB over a staged extract, is first
// given to fn. fn may be called from several goroutines. Credentials are
// never traced: they go in a secret, which is not a statement anyone is
// told.
func WithTrace(ctx context.Context, fn func(statement string)) context.Context {
	return context.WithValue(ctx, traceKey{}, fn)
}

// Trace tells the context's trace function, if it has one, a statement
// about to be sent.
func Trace(ctx context.Context, statement string) {
	if fn, ok := ctx.Value(traceKey{}).(func(string)); ok {
		fn(statement)
	}
}
