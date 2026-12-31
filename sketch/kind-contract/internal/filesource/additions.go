// SKETCH for #527.
//
// Package filesource stays where it is (internal/filesource) and stays the
// driver contract (#525, point 3). These are the three additions the
// resolution of #525 gives it. Driver, File, ListedFetcher, ErrNoFolder and
// ErrLost are unchanged; LocalRoot leaves for internal/kinds/local/localconn.
package filesource

import (
	"io/fs"

	real "github.com/druarnfield/scoot/internal/filesource"
)

type Driver = real.Driver

// InPlace is a driver whose files are on this machine and are read where
// they are (#525, point 6): the two methods the shared file source calls on
// *LocalRoot today. Found by type assertion, as ListedFetcher is.
type InPlace interface {
	Stat(name string) (fs.FileInfo, error)
	Path(name string) string
}

// PrefixLister is a driver that lists by prefix alone, with no folders
// (s3): a listing on it is not widened to the whole folder
// (extract/files.go:366, which names the kind today).
type PrefixLister interface{ ListsByPrefixAlone() }

// Error is why a remote file source was not reached, by the step that
// failed. One type in place of sftpsource.Error, ftpsource.Error and
// s3source.Error (#525, point 8).
type Error struct {
	// Part is the step, as the sentence "could not <part>" names it.
	Part string
	// Refused says the source refused the login or the key.
	Refused bool
	Err     error
}

func (e *Error) Error() string { return e.Err.Error() }
func (e *Error) Unwrap() error { return e.Err }
