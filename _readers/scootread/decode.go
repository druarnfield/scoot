//go:build decode

package main

import (
	"errors"
	"strings"
	"time"

	"github.com/druarnfield/scoot/internal/xmla"
)

// build says which scoot this program holds: main's reader (the same as the
// 0.3.2 release's) with the decode stage of #549 and the throwaway binary
// reader of #572, built with -tags decode from the measurement's branch.
const build = "decode"

// wanted is the content type a statement's reply must come back as.
var wanted string

func askFor(compress, properties string) error {
	xmla.SetExtraProperties(properties)
	// "-printed": the binary reader prints each cell of an undeclared column
	// as well, as the text reader keeps the server's text.
	if rest, ok := strings.CutSuffix(compress, "-printed"); ok {
		xmla.PrintUndeclared(true)
		compress = rest
	}
	switch compress {
	case "":
		xmla.AskFor(0, false)
		wanted = "text/xml"
	case "xpress", "xpress-copies":
		xmla.AskFor(xmla.RespXpress, compress == "xpress-copies")
		wanted = "application/xml+xpress"
	case "sx":
		xmla.AskFor(xmla.RespSX, false)
		wanted = "application/sx"
	case "sx-xpress", "sx-xpress-copies":
		xmla.AskFor(xmla.RespSX|xmla.RespXpress, compress == "sx-xpress-copies")
		wanted = "application/sx+xpress"
	default:
		return errors.New("-compress is xpress, xpress-copies, sx, sx-xpress or sx-xpress-copies")
	}
	return nil
}

// typesOrFail refuses a read whose statement's reply came back as another
// content type than was asked for. It gives what came back.
func typesOrFail() (string, error) {
	seen := xmla.TypesSeen()
	if !strings.Contains(seen, "statement "+wanted+": ") || strings.Count(seen, "statement ") != 1 {
		return seen, errors.New("a statement's reply was not " + wanted + ": " + seen)
	}
	return seen, nil
}

// binary reads a statement's rows from binary XML, when that was asked for.
func binary(conn *xmla.Conn, compress, statement string) (columns int, next func() (bool, error), row func() []xmla.Value, err error) {
	if !strings.HasPrefix(compress, "sx") {
		return 0, nil, nil, nil
	}
	rows, err := xmla.QueryBinary(conn, statement, 2*time.Hour)
	if err != nil {
		return 0, nil, nil, err
	}
	return len(rows.Columns()), rows.Next, rows.Row, nil
}
