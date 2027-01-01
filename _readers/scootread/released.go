//go:build !decode

package main

import "errors"

// build says which scoot this program holds: the release's own reader, built
// with this directory copied into a checkout of the tag.
const build = "0.3.2"

func askFor(compress string) error {
	if compress != "" {
		return errors.New("the release's reader cannot ask for compression")
	}
	return nil
}

func compressedOrFail(string) (string, error) { return "", nil }
