package cutover

import (
	"fmt"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// ssasSource is the SSAS source, from the fake server on loopback. No
// cutover changes how it is read; it shares the check and the load.
func ssasSource(t *testing.T) group {
	f := testdb.New(t)
	srv := xmlatest.Start(t, xmlatest.Options{})
	fields := []xmlatest.Field{
		{Name: "Sales[Id]", Type: "xsd:long"}, {Name: "Sales[Amount]", Type: "xsd:decimal"}, {Name: "Sales[Ratio]", Type: "xsd:double"},
		{Name: "Sales[Note]", Type: "xsd:string"}, {Name: "Sales[Sold]", Type: "xsd:dateTime"}, {Name: "Sales[Open]", Type: "xsd:boolean"},
	}
	row := func(values ...string) string {
		var out string
		for i, v := range values {
			name := xmlatest.ElementName(fields[i].Name)
			out += "<" + name + ">" + v + "</" + name + ">"
		}
		return out
	}
	srv.Reply("EVALUATE Sales", xmlatest.Rowset(fields,
		row("1", "12.5", "0.1", "één €", "2024-02-29T12:34:56.789", "true"), row("-2", "-0.0001", "1E-300", "", "1900-01-01T00:00:00", "false"), row("3")))
	return group{
		name: "ssas", on: f, environment: "test",
		sources: map[string]string{"cube": fmt.Sprintf("type: ssas\nhost: %s\nport: %d\ndatabase: Sales\nuser: %s\\%s\npassword: {env: CUBE_PASSWORD}\n",
			srv.Host(), srv.Port(), xmlatest.Domain, xmlatest.User)},
		vars: map[string]string{"CUBE_PASSWORD": xmlatest.Password},
		pipelines: []pipeline{
			{name: "cube_query", source: "cube", query: "EVALUATE Sales", yaml: "language: dax\n"},
			{name: "cube_over_length", source: "cube", query: "EVALUATE Sales", yaml: "language: dax\ncolumns:\n  Note: {type: nvarchar(3)}\n", fails: engine.FailCheckFailed},
			{name: "cube_fault", source: "cube", query: "EVALUATE Nothing", yaml: "language: dax\n", fails: engine.BlockSourceMetadataFailed},
		},
	}
}
