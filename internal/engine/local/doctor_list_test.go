package local

import (
	"context"
	"testing"

	"github.com/druarnfield/scoot/internal/mssql"
)

// refusingServer refuses every query with an error of these numbers in turn,
// the last again and again, and 0 is none.
type refusingServer struct {
	numbers []int
	queries int
}

func (r *refusingServer) Exec(context.Context, string) (int64, error) { return 0, nil }

func (r *refusingServer) Query(context.Context, string) ([][]any, error) {
	number := r.numbers[min(r.queries, len(r.numbers)-1)]
	r.queries++
	if number == 0 {
		return [][]any{{"dbo", "scoot_load_a"}}, nil
	}
	return nil, &mssql.Error{Number: number, Text: "refused"}
}

// Only a deadlock is worth reading the list again for, and not for ever.
func TestTheListOfLoadTablesIsReadAgainAfterADeadlockAloneAndAFewTimes(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		numbers []int
		queries int
		read    bool
	}{
		"read at once":           {[]int{0}, 1, true},
		"a victim once":          {[]int{1205, 0}, 2, true},
		"a victim three times":   {[]int{1205, 1205, 1205, 0}, 4, true},
		"a victim every time":    {[]int{1205}, 4, false},
		"a wait that ran out":    {[]int{1222, 0}, 1, false},
		"a login with no rights": {[]int{916, 0}, 1, false},
		"a victim, then a wait":  {[]int{1205, 1222, 0}, 2, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			server := &refusingServer{numbers: tc.numbers}
			rows, err := loadTables(context.Background(), server, "db")
			if server.queries != tc.queries || (err == nil) != tc.read || (len(rows) == 1) != tc.read {
				t.Errorf("%d queries, %d rows, %v; want %d queries, and the list read: %v", server.queries, len(rows), err, tc.queries, tc.read)
			}
		})
	}
}
