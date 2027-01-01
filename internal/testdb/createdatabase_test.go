package testdb

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"strings"
	"testing"

	mssqldb "github.com/microsoft/go-mssqldb"
)

// waitedTooLong is what SQL Server 2019 answers a CREATE DATABASE that waited
// too long for others to be done with the database model (#512): 1802, the
// last error, is the one the driver names, and 1807 is before it.
func waitedTooLong() error {
	locked := mssqldb.Error{Number: 1807, State: 3, Class: 16, Message: "Could not obtain exclusive lock on database 'model'. Retry the operation later."}
	failed := mssqldb.Error{Number: 1802, State: 4, Class: 16, Message: "CREATE DATABASE failed. Some file names listed could not be created. Check related errors."}
	failed.All = []mssqldb.Error{locked, failed}
	return failed
}

// answering is a server that gives each statement the next of its answers,
// and the last of them from then on.
type answering struct {
	statements
	answers []error
	asked   []string
}

func (a *answering) ExecContext(_ context.Context, query string, _ ...any) (sql.Result, error) {
	answer := a.answers[min(len(a.asked), len(a.answers)-1)]
	a.asked = append(a.asked, query)
	return nil, answer
}

// Many test binaries that make their databases at once wait for each other,
// and SQL Server gives up on the last of them with error 1807.
func TestADatabaseIsAskedForAgainWhileOthersAreBeingMade(t *testing.T) {
	t.Parallel()
	server := &answering{answers: []error{waitedTooLong(), waitedTooLong(), nil}}
	if err := createDatabase(context.Background(), server, "one]more", ""); err != nil {
		t.Fatalf("the database was not made: %v", err)
	}
	if len(server.asked) != 3 {
		t.Errorf("asked %d times, want 3: two refusals and the one that worked", len(server.asked))
	}
	for _, tsql := range server.asked {
		if tsql != "CREATE DATABASE [one]]more]" {
			t.Errorf("the statement was %q", tsql)
		}
	}
}

// One of another collation waits for the others as any does, and is asked for
// again in the same words.
func TestADatabaseOfAnotherCollationIsAskedForAgainToo(t *testing.T) {
	t.Parallel()
	server := &answering{answers: []error{waitedTooLong(), nil}}
	if err := createDatabase(context.Background(), server, "x", "Japanese_CI_AS"); err != nil {
		t.Fatalf("the database was not made: %v", err)
	}
	const tsql = "CREATE DATABASE [x] COLLATE Japanese_CI_AS"
	if want := []string{tsql, tsql}; !reflect.DeepEqual(server.asked, want) {
		t.Errorf("asked %q, want %q", server.asked, want)
	}
}

// A lock on model that nobody lets go of is not waited for without end, and
// the test is told what the server said.
func TestADatabaseIsNotAskedForWithoutEnd(t *testing.T) {
	t.Parallel()
	server := &answering{answers: []error{waitedTooLong()}}
	err := createDatabase(context.Background(), server, "x", "")
	if err == nil || !strings.Contains(err.Error(), "(1807)") {
		t.Errorf("the error is %v, want the server's 1807", err)
	}
	if len(server.asked) != 5 {
		t.Errorf("asked %d times, want 5", len(server.asked))
	}
}

// Error 1807 alone is worth another try. 1802 comes with it and also comes
// without it, when a file cannot be made.
func TestADatabaseThatCannotBeMadeIsAskedForOnce(t *testing.T) {
	t.Parallel()
	for name, answer := range map[string]error{
		"made":                     nil,
		"1802 without 1807":        mssqldb.Error{Number: 1802, Message: "CREATE DATABASE failed.", All: []mssqldb.Error{{Number: 5170}, {Number: 1802}}},
		"there is one of the name": mssqldb.Error{Number: 1801, Message: "Database 'x' already exists."},
		"a lost connection":        errors.New("connection reset by peer"),
	} {
		t.Run(name, func(t *testing.T) {
			server := &answering{answers: []error{answer}}
			if err := createDatabase(context.Background(), server, "x", ""); !reflect.DeepEqual(err, answer) {
				t.Errorf("the error is %v, want the server's own: %v", err, answer)
			}
			if len(server.asked) != 1 {
				t.Errorf("asked %d times, want once", len(server.asked))
			}
		})
	}
}
