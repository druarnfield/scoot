package ooxmlcrypt

import (
	"errors"
	"fmt"
)

// The three ways Decrypt refuses a file. Test for them with errors.Is; the
// error itself carries a message that stands on its own.
var (
	// ErrWrongPassword: the password does not open the workbook. Also the
	// result when no password was given and the default one does not open it.
	ErrWrongPassword = errors.New("wrong password")
	// ErrUnsupported: the file is encrypted (or stored) in a way this package
	// does not read. The message names what was found.
	ErrUnsupported = errors.New("unsupported encryption")
	// ErrDamaged: the file contradicts itself. The message names the place.
	ErrDamaged = errors.New("damaged file")
)

type kindError struct {
	kind error
	msg  string
}

func (e *kindError) Error() string { return e.msg }
func (e *kindError) Unwrap() error { return e.kind }

func damaged(format string, a ...any) error {
	return &kindError{ErrDamaged, fmt.Sprintf(format, a...)}
}

func unsupported(format string, a ...any) error {
	return &kindError{ErrUnsupported, fmt.Sprintf(format, a...)}
}
