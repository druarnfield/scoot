//go:build !decode

package main

import "errors"

// build says which scoot this program holds: the release's own reader, built
// with this directory copied into a checkout of the tag.
const build = "0.3.2"

func askFor(reply string, rulings bool) error {
	if reply != "" || rulings {
		return errors.New("the release's reader cannot ask for compression or binary XML, and has no rulings")
	}
	return nil
}

func typesOrFail() (string, error) { return "", nil }
