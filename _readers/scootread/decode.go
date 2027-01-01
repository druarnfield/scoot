//go:build decode

package main

import (
	"errors"

	"github.com/druarnfield/scoot/internal/xmla"
)

// build says which scoot this program holds: 0.3.2 with the decode stage of
// #549, built with -tags decode from the measurement's branch.
const build = "decode"

func askFor(compress string) error {
	switch compress {
	case "":
	case "xpress":
		xmla.AskForCompression()
	case "xpress-copies":
		xmla.AskForCompressionWithBlockCopies()
	default:
		return errors.New("-compress is xpress or xpress-copies")
	}
	return nil
}
