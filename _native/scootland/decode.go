//go:build decode

package main

import (
	"errors"
	"strings"

	"github.com/druarnfield/scoot/internal/xmla"
)

// build says which scoot this program holds: the measurement's branch, whose
// client can ask for compression and for binary XML.
const build = "decode"

var wanted string

func askFor(reply string, rulings bool) error {
	xmla.SetRulings(rulings)
	switch reply {
	case "":
		xmla.AskFor(0, false)
		wanted = "text/xml"
	case "xpress":
		xmla.AskFor(xmla.RespXpress, true)
		wanted = "application/xml+xpress"
	case "sx-xpress":
		xmla.AskFor(xmla.RespSX|xmla.RespXpress, true)
		xmla.QueryAsBinary(true)
		wanted = "application/sx+xpress"
	default:
		return errors.New("-reply is xpress or sx-xpress")
	}
	return nil
}

// typesOrFail refuses a read in which a statement's reply came back as
// another content type than was asked for.
func typesOrFail() (string, error) {
	seen := xmla.TypesSeen()
	for _, part := range strings.Split(seen, ", ") {
		if strings.HasPrefix(part, "statement ") && !strings.HasPrefix(part, "statement "+wanted+": ") {
			return seen, errors.New("a statement's reply was not " + wanted + ": " + seen)
		}
	}
	return seen, nil
}
