package ssas_test

// The values statement (SSAS spec #123, sections 6, 9 and 11): chunk values
// read from a statement's one column.

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/ssas"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

const valuesStatement = "EVALUATE VALUES(Sales[Month])"

// valuesOf is a rowset of one column of this type with these rows, each the
// XML of its cell's element or nothing for a NULL.
func valuesOf(xsd string, cells ...string) string {
	fields := []xmlatest.Field{{Name: "Sales[Month]", Type: xsd}}
	element := xmlatest.ElementName(fields[0].Name)
	rows := make([]string, len(cells))
	for i, cell := range cells {
		if cell != null {
			rows[i] = "<" + element + ">" + cell + "</" + element + ">"
		}
	}
	return xmlatest.Rowset(fields, rows...)
}

// null is a cell that is not there.
const null = "(null)"

func chunkValues(t *testing.T, document string) ([]ssas.ChunkValue, error) {
	t.Helper()
	srv := xmlatest.Start(t, xmlatest.Options{})
	srv.Reply(valuesStatement, document)
	return open(t, srv).ChunkValues(context.Background(), valuesStatement, time.Hour)
}

// Chunk values come in the order returned, each of the type of the column.
func TestAValuesStatementGivesChunkValuesOfItsColumnsType(t *testing.T) {
	for name, tc := range map[string]struct {
		document string
		want     []ssas.ChunkValue
	}{
		"whole numbers":           {valuesOf("xsd:long", "202602", "-7", "202601"), []ssas.ChunkValue{{Type: "integer", Text: "202602"}, {Type: "integer", Text: "-7"}, {Type: "integer", Text: "202601"}}},
		"a narrower whole number": {valuesOf("xsd:int", "3"), []ssas.ChunkValue{{Type: "integer", Text: "3"}}},
		"text, case and an empty string kept": {
			valuesOf("xsd:string", "b&amp;&quot;", "007", "B", "b", ""),
			[]ssas.ChunkValue{{Type: "text", Text: `b&"`}, {Type: "text", Text: "007"}, {Type: "text", Text: "B"}, {Type: "text", Text: "b"}, {Type: "text", Text: ""}},
		},
		"dates": {valuesOf("xsd:dateTime", "2026-02-01T00:00:00", "2026-01-01T00:00:00"), []ssas.ChunkValue{{Type: "date", Text: "2026-02-01"}, {Type: "date", Text: "2026-01-01"}}},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := chunkValues(t, tc.document)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

// What a values statement may not return is an *InvalidChunkValuesError
// that says what is wrong and where.
func TestAValuesStatementThatReturnsNoUsableChunkValuesIsInvalid(t *testing.T) {
	two := []xmlatest.Field{{Name: "Sales[Month]", Type: "xsd:long"}, {Name: "Sales[Year]", Type: "xsd:long"}}
	for name, tc := range map[string]struct {
		document string
		says     []string
	}{
		"no row":                    {valuesOf("xsd:long"), []string{"no chunk value"}},
		"a NULL":                    {valuesOf("xsd:long", "1", null, "2"), []string{"NULL", "row 2"}},
		"a whole number twice":      {valuesOf("xsd:long", "7", "8", "7"), []string{"7 twice", "rows 1 and 3"}},
		"a text twice":              {valuesOf("xsd:string", "a", "a"), []string{"a twice", "rows 1 and 2"}},
		"a date twice":              {valuesOf("xsd:dateTime", "2026-01-01T00:00:00", "2026-01-01T00:00:00.000"), []string{"2026-01-01 twice"}},
		"a date with a time of day": {valuesOf("xsd:dateTime", "2026-01-01T00:00:00", "2026-01-02T06:30:00"), []string{"time of day", "row 2"}},
		"more than one column":      {xmlatest.Rowset(two, row(two, "1", "2")), []string{"2 columns", "Sales[Month]", "Sales[Year]"}},
		"a type with no literal":    {valuesOf("xsd:double", "1.5"), []string{"Sales[Month]", "xsd:double"}},
		"a refused type":            {valuesOf("xsd:unsignedLong", "1"), []string{"Sales[Month]", "xsd:unsignedLong"}},
		"no declared type":          {valuesOf("", null), []string{"Sales[Month]", "no declared type"}},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := chunkValues(t, tc.document)
			var invalid *ssas.InvalidChunkValuesError
			if !errors.As(err, &invalid) || got != nil {
				t.Fatalf("got %v and the error %v, want an InvalidChunkValuesError", got, err)
			}
			for _, text := range tc.says {
				if !strings.Contains(err.Error(), text) {
					t.Errorf("the error does not say %q: %v", text, err)
				}
			}
		})
	}
}

// A statement the server fails, even after its last row, gives no chunk
// value and is the server's error, not a fault of the values, whatever the
// rows before it held.
func TestAValuesStatementThatFailsIsTheServersError(t *testing.T) {
	refused := xmlatest.Error{Code: 0xC1010009, Description: "Failed to resolve name 'Salez'."}
	for name, document := range map[string]string{
		"refused":             xmlatest.Fault(refused),
		"after the last row":  xmlatest.AfterRows(valuesOf("xsd:long", "1", "2"), xmlatest.Exception(refused)),
		"after a value twice": xmlatest.AfterRows(valuesOf("xsd:long", "1", "1"), xmlatest.Exception(refused)),
	} {
		t.Run(name, func(t *testing.T) {
			values, err := chunkValues(t, document)
			var invalid *ssas.InvalidChunkValuesError
			if values != nil || err == nil || errors.As(err, &invalid) || !strings.Contains(err.Error(), "Failed to resolve name 'Salez'.") {
				t.Errorf("got %v and the error %v", values, err)
			}
		})
	}
}

// The statement is read to its end, so its connection carries the next one.
func TestTheConnectionIsReusedAfterAValuesStatement(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{})
	srv.Reply(valuesStatement, valuesOf("xsd:long", "1"))
	srv.Reply(statement, xmlatest.Rowset(ids, row(ids, "1")))
	conn := open(t, srv)
	if _, err := conn.ChunkValues(context.Background(), valuesStatement, time.Hour); err != nil {
		t.Fatal(err)
	}
	st, err := conn.Query(context.Background(), statement, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	st.Close()
}

// The time limit covers the rows of a values statement as well as the wait
// for its schema block.
func TestTheTimeLimitAppliesToAValuesStatement(t *testing.T) {
	whole := valuesOf("xsd:long", "1", "2")
	for name, sent := range map[string]string{
		"before the schema block": "",
		"among the rows":          whole[:strings.LastIndex(whole, "<row>")],
	} {
		t.Run(name, func(t *testing.T) {
			srv := xmlatest.Start(t, xmlatest.Options{})
			srv.Stall(valuesStatement, sent)
			_, err := open(t, srv).ChunkValues(context.Background(), valuesStatement, 300*time.Millisecond)
			isTheTimeLimit(t, err, 300*time.Millisecond)
		})
	}
}
