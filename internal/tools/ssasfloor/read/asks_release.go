//go:build scoot_floor_release

package main

import (
	"fmt"

	"github.com/druarnfield/scoot/internal/project"
)

// The build of the release the floor is measured against
// (scripts/ssas-runner/floor-build.sh makes it with the tag
// scoot_floor_release): its sources have no key response_encoding, so it
// reads on its one path and refuses to be asked for another.
func asks(_ *project.SSASSource, as string) error {
	if as == "" {
		return nil
	}
	return fmt.Errorf("-response-encoding %s: the release this was built of has no response encoding to ask for", as)
}
