//go:build decode

package main

import (
	"errors"
	"fmt"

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

// compressedOrFail refuses a read that asked for compression and whose
// statement's reply came back without it. It gives what came back as
// "statements compressed/plain, others compressed/plain".
func compressedOrFail(compress string) (string, error) {
	compressed, plain, otherCompressed, otherPlain := xmla.MessagesSeen()
	if compress == "" {
		return "", nil
	}
	seen := fmt.Sprintf("statements %d/%d, others %d/%d", compressed, plain, otherCompressed, otherPlain)
	if plain > 0 || compressed == 0 {
		return seen, errors.New("compression was asked for and a statement's reply came back without it: " + seen)
	}
	return seen, nil
}
