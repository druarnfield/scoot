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

// compressedOrFail refuses a read that asked for compression and got a
// message back without it.
func compressedOrFail(compress string) (int64, error) {
	compressed, plain := xmla.MessagesSeen()
	if compress != "" && (plain > 0 || compressed == 0) {
		return compressed, errors.New("compression was asked for and not every message came back compressed")
	}
	return compressed, nil
}
