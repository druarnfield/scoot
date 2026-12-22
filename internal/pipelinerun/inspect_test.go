package pipelinerun

import (
	"context"
	"errors"
	"testing"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/extract"
	"github.com/druarnfield/scoot/internal/project"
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
	ctx := context.Background()
	db, err := duck.Open(ctx, duck.Options{TempDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	at := project.Pos{Line: 1}
	src := &project.Source{Name: "cube", Type: project.SourceSSAS, SSAS: &project.SSASSource{
		Host: project.Value[string]{Literal: srv.Host(), Pos: at}, Port: project.Value[int]{Literal: srv.Port(), Pos: at},
		Database: project.Value[string]{Literal: "Sales", Pos: at},
		User:     project.Value[string]{Literal: xmlatest.Domain + `\` + xmlatest.User, Pos: at}, Password: project.Value[string]{Literal: xmlatest.Password, Pos: at},
	}}
	conn, err := extract.Connect(ctx, db, "src", src, func(string) (string, bool) { return "", false }, extract.ConnectOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	read := false
	_, err = Inspect(context.Background(), Subject{
		Environment: onFirstUse(func() { read = true; srv.AwaitDisconnect(t) }),
		Pipeline:    &project.Pipeline{Name: "sales", SQL: "EVALUATE Sales"},
		Source:      src,
		Connection:  conn,
		Target:      definition.Table{Database: "dw", Schema: "stg", Name: "sales"},
		ColumnsOnly: true,
	})
	if !errors.Is(err, errNoEnvironment) || !read {
		t.Errorf("err = %v, environment read %v; want the environment's error after it was read", err, read)
	}
}
