//go:build !decode

package main

import (
	"errors"

	"github.com/druarnfield/scoot/internal/xmla"
)

// build says which scoot this program holds: the release's own reader, built
// with this directory copied into a checkout of the tag.
const build = "0.3.2"

func askFor(compress, properties string) error {
	if compress != "" || properties != "" {
		return errors.New("the release's reader cannot ask for compression, binary XML or more properties")
	}
	return nil
}

func typesOrFail() (string, error) { return "", nil }

func binary(*xmla.Conn, string, string) (int, func() (bool, error), func() []xmla.Value, error) {
	return 0, nil, nil, nil
}
