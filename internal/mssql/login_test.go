package mssql_test

import (
	"context"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// Login is the server's name for the login a connection is on, which doctor
// gives under Windows authentication (issue #506). Here it is a SQL login:
// the Windows job reads an account's (cmd/scoot/exe_authentication_windows_test.go).
func TestLoginIsTheLoginTheServerNames(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	ctx := context.Background()
	want := testdb.Target(t).User

	got, err := mssql.Login(ctx, f.Server())
	if err != nil || !strings.EqualFold(got, want) {
		t.Errorf("on the environment's connections: %q, %v; want %q", got, err, want)
	}
	session, err := mssql.OpenSession(ctx, nil, testdb.Target(t))
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if got, err := mssql.Login(ctx, session); err != nil || !strings.EqualFold(got, want) {
		t.Errorf("on a source's connection: %q, %v; want %q", got, err, want)
	}
}
