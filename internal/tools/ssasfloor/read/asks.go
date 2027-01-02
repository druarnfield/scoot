//go:build !scoot_floor_release

package main

import (
	"fmt"
	"slices"

	"github.com/druarnfield/scoot/internal/project"
)

// This file is in every build of this checkout and in none of the release
// the floor is measured against, which has no such key: that one is built
// with the tag scoot_floor_release (asks_release.go).

// asks sets the source's key response_encoding to as, which is one of its
// values, or leaves it unset when as is empty.
func asks(declared *project.SSASSource, as string) error {
	if as == "" {
		return nil
	}
	if !slices.Contains(project.ResponseEncodings, as) {
		return fmt.Errorf("-response-encoding: %q is not a response encoding; it is %s or %s", as, project.ResponseBinary, project.ResponseText)
	}
	declared.ResponseEncoding = as
	return nil
}
