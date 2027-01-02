package xmla_test

// The binary rowset reader in the live suite (spec #123, "The live suite";
// the SSAS reader spec #581, section 5): the shared statements, which read
// nothing of a database, asked of each server as binary XML and as text.
// The differential test over the whole type coverage is another test's.

import (
	"context"
	"errors"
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
				types = nil
				var reads [2]readOf
				for i, as := range []xmla.Encoding{xmla.Text, xmla.Binary} {
					// A connection each: an error after rows breaks one.
					rows, err := openConfig(t, at.cfg).QueryAs(context.Background(), inCube(statement, at.cube), as)
					if reads[i].err = err; err != nil {
						continue
					}
					reads[i].columns = rows.Columns()
					for rows.Next() {
						reads[i].rows = append(reads[i].rows, append([]xmla.Value(nil), rows.Row()...))
					}
					reads[i].err = rows.Err()
				}
				sameRead(t, reads[0], reads[1])
				var te, be *xmla.Error
				if errors.As(reads[0].err, &te) && (!errors.As(reads[1].err, &be) || be.Kind != te.Kind || be.Code != te.Code || be.Message != te.Message) {
					t.Errorf("the binary read failed as %+v, and the text read as %+v", be, te)
				}
				if want := []string{"application/xml+xpress", "application/sx+xpress"}; !reflect.DeepEqual(types, want) {
					t.Errorf("the two replies came as %q, want %q", types, want)
				}
			})
		}
	})
}
