package ssas_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/ssas"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// The list of declared types is written twice: where the client reads a
// schema block, and where the target definition is made from one (the import
// rules keep the two apart). They must agree: a type the definition accepts
// is one the extract stages, and a type it refuses is one the extract
// refuses, so plan never shows a column a run cannot read. The DuckDB type
// staged is the one the declared-types table of spec #123, section 10, gives.
func TestTheDefinitionAndTheExtractAcceptTheSameDeclaredTypes(t *testing.T) {
	staged := map[string]string{
		"xsd:long": "BIGINT", "xsd:int": "BIGINT", "xsd:short": "BIGINT", "xsd:byte": "BIGINT",
		"xsd:unsignedInt": "BIGINT", "xsd:unsignedShort": "BIGINT", "xsd:unsignedByte": "BIGINT",
		"xsd:double": "DOUBLE", "xsd:float": "DOUBLE",
		"xsd:decimal":  "DECIMAL(19,4)",
		"xsd:string":   "VARCHAR",
		"xsd:dateTime": "TIMESTAMP",
		"xsd:boolean":  "BOOLEAN",
	}
	refused := []string{"xsd:unsignedLong", "xsd:base64Binary", "xsd:duration", "uuid", "xsd:anyType"}

	srv := xmlatest.Start(t, xmlatest.Options{})
	check := func(xsdType string) (duckType string, accepted bool) {
		t.Helper()
		fields := []xmlatest.Field{{Name: "[c]", Type: xsdType}}
		statement := "EVALUATE " + xsdType
		srv.Reply(statement, xmlatest.Rowset(fields))
		st, err := open(t, srv).Query(context.Background(), statement, time.Hour)
		if err != nil {
			t.Fatalf("%s: %v", xsdType, err)
		}
		_, defErr := definition.FromSSASStatement(st.Columns())
		var refusal *definition.RefusedTypes
		if defErr != nil && !errors.As(defErr, &refusal) {
			t.Fatalf("%s: the definition: %v", xsdType, defErr)
		}
		db := duckDB(t)
		_, stageErr := st.Stage(context.Background(), db, "extract", ssas.Staging{Names: []string{"c"}})
		if (defErr == nil) != (stageErr == nil) {
			t.Errorf("%s: the definition says %v and the extract says %v: one accepts what the other refuses", xsdType, defErr, stageErr)
		}
		if stageErr != nil {
			return "", false
		}
		return table(t, db, "SELECT data_type FROM information_schema.columns WHERE table_name = 'extract'")[0][0], true
	}
	for xsdType, want := range staged {
		if got, accepted := check(xsdType); !accepted || got != want {
			t.Errorf("%s is staged as %q (accepted: %v), want %s", xsdType, got, accepted, want)
		}
	}
	for _, xsdType := range refused {
		if got, accepted := check(xsdType); accepted {
			t.Errorf("%s is staged as %s, want it refused", xsdType, got)
		}
	}
}
