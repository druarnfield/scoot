package extract

import (
	"context"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/filesource"
)

// OverDriver is a connection to a file source of a kind of the test's own,
// whose data files are not on this machine: dial makes each connection to
// it, the first now. A refused login is an error with ErrLoginRefused in its
// chain.
func OverDriver(ctx context.Context, db *duck.DB, dial func(context.Context) (filesource.Driver, error)) (*Connection, error) {
	driver, err := dial(ctx)
	if err != nil {
		return nil, err
	}
	return &Connection{source: &fileSource{db: db, driver: driver, dial: dial, address: Address{Kind: "fake", Host: "fake.example", Root: "/"}}}, nil
}

// Silence shortens, for one test, how long no byte of a fetch may arrive
// before its connection is taken for lost.
func Silence(t *testing.T, limit time.Duration) {
	was := silence
	silence = limit
	t.Cleanup(func() { silence = was })
}

// FreeSpace sets, for one test, what reads the free space under the
// directory of the fetched copies.
func FreeSpace(t *testing.T, read func(dir string) (uint64, error)) {
	was := freeSpace
	freeSpace = read
	t.Cleanup(func() { freeSpace = was })
}

// SSASFailure is an error of the SSAS reader as an extract gives it.
func SSASFailure(err error) error { return ssasFailure(err) }
