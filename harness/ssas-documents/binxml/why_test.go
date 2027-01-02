package binxml

import (
	"fmt"
	"os"
	"testing"

	"ssas-documents/bxml"
)

// With LIST=why, each refused case is printed with the reader's own reason
// beside the case's, to be compared by eye.
func TestWhy(t *testing.T) {
	if os.Getenv("LIST") != "why" {
		return
	}
	for _, c := range Cases() {
		if c.Tree == nil {
			_, err := bxml.Decode(c.Document)
			fmt.Printf("%s\n    case:   %s\n    reader: %v\n", c.Name, c.Refused, err)
		}
	}
}
