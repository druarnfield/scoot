package ssas

import (
	"context"
	"net"
)

// Dial opens a socket, as the net package's DialContext does.
type Dial func(ctx context.Context, network, addr string) (net.Conn, error)

type dialKey struct{}

// WithDial makes every connection opened under the context open its sockets
// with dial, the lookup's among them. It is for the tests, which cut a socket
// in the middle of a run with it; scoot itself never sets one.
func WithDial(ctx context.Context, dial Dial) context.Context {
	return context.WithValue(ctx, dialKey{}, dial)
}

// dialOf is the context's dial, or the net package's.
func dialOf(ctx context.Context) Dial {
	if dial, ok := ctx.Value(dialKey{}).(Dial); ok {
		return dial
	}
	return (&net.Dialer{}).DialContext
}
