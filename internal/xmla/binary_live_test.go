package xmla_test

// The binary rowset reader in the live suite (spec #123, "The live suite";
// the SSAS reader spec #581, section 5): the shared statements, which read
// nothing of a database, asked of each server as binary XML and as text.
// The differential test over the whole type coverage is another test's.

import (
	"context"
	"reflect"
	"testing"

	"github.com/druarnfield/scoot/internal/xmla"
)

// Each shared statement reads the same from a server asked for binary XML
// as from one asked for text: the columns, each value, an empty result, and
// a server's error by its kind, code and words. Against a real server the
// reply to the binary ask must come as binary XML, or the test says what it
// came as.
func TestSharedAStatementReadsTheSameAskedAsBinaryXML(t *testing.T) {
	shared(t, func(t *testing.T, at target) {
		var types []string
		xmla.SeeReplies(t, func(_ *xmla.Conn, activity xmla.Activity, contentType string) {
			if activity == xmla.ActivityStatement {
				types = append(types, contentType)
			}
		})
		for name, statement := range map[string]string{
			"a typed DAX row": typedRow, "an untyped MDX row": untypedRow, "an empty DAX result": emptyDAX,
			"an empty MDX result": emptyMDX, "a syntax error": badSyntax, "an error after rows": lateError, "doctor's statement": pingRow,
		} {
			t.Run(name, func(t *testing.T) {
				inBothEncodings(t, func(t *testing.T, as *encoding) {
					types = nil
					// A connection each: an error after rows breaks one.
					rows, err := as.send(context.Background(), openConfig(t, at.cfg), inCube(statement, at.cube))
					as.whole(t, rows, err)
					want := "application/xml+xpress"
					if as.binary() {
						want = "application/sx+xpress"
					}
					if !reflect.DeepEqual(types, []string{want}) {
						t.Errorf("the reply came as %q, want %q", types, want)
					}
				})
			})
		}
	})
}
