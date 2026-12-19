package pipelinerun

import (
	"context"
	"errors"
	"testing"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/ssas"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// onFirstUse is an environment that calls itself when it is first read and
// answers nothing.
type onFirstUse func()

var errNoEnvironment = errors.New("no environment")

func (f onFirstUse) Exec(context.Context, string) (int64, error) { f(); return 0, errNoEnvironment }

func (f onFirstUse) Query(context.Context, string) ([][]any, error) {
	f()
	return nil, errNoEnvironment
}

// With no row to read, an SSAS connection is closed as soon as the schema
// block is read: before the target is looked at, not when the plan ends.
func TestInspectForColumnsOnlyClosesTheSSASConnectionBeforeReadingTheTarget(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{})
	srv.Reply("EVALUATE Sales", xmlatest.Rowset([]xmlatest.Field{{Name: "Id", Type: "xsd:long"}}, "<Id>1</Id>"))
	conn, err := ssas.Open(context.Background(), ssas.Config{
		Host: srv.Host(), Port: srv.Port(), Database: "Sales", User: xmlatest.Domain + `\` + xmlatest.User, Password: xmlatest.Password,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	read := false
	_, err = Inspect(context.Background(), Subject{
		Environment: onFirstUse(func() { read = true; srv.AwaitDisconnect(t) }),
		Pipeline:    &project.Pipeline{Name: "sales", SQL: "EVALUATE Sales"},
		Source:      &project.Source{Name: "cube", Type: project.SourceSSAS},
		Connection:  SourceConnection{SSAS: conn},
		Target:      definition.Table{Database: "dw", Schema: "stg", Name: "sales"},
		ColumnsOnly: true,
	})
	if !errors.Is(err, errNoEnvironment) || !read {
		t.Errorf("err = %v, environment read %v; want the environment's error after it was read", err, read)
	}
}
