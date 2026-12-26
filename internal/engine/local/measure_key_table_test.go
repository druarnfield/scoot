package local_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
)

// What a sweep's key table could cost otherwise, by scoot's own statements on
// tables made for them: with a clustered index on the key, and with another
// hint or none. Nothing here is in scoot but the case called as built. Run by
// hand through `make measure-merge MEASURE=KeyTableOfASweep`.

// longestStatement is how long one of these statements may take: a plan that
// joins row by row would go on for hours.
const longestStatement = 10 * time.Minute

// keyTableCase is one way to compare a key table with its target.
type keyTableCase struct {
	name    string
	indexed bool
	// hint takes the place of the one scoot gives; empty leaves none.
	hint string
}

// asBuilt is the hint of definition.Found and definition.NotAtSource.
const asBuilt = " OPTION (HASH JOIN, MERGE JOIN)"

func TestMeasureMergeKeyTableOfASweep(t *testing.T) {
	rows, rounds := measured(t)
	d := testdb.NewDatabase(t)
	roomy(t, d, 2*rows)
	orders(t, d, rows)
	keepPlans(t, d)
	lines := ""
	defer func() {
		t.Logf("the statements on a key table of %d rows, 1%% changed together, %d rounds, in seconds:\n| Key, target and key table | Hint | Index built | One row for each key | Comparison and ranges | Rows not at source | Together |\n|---|---|---|---|---|---|---|\n%s", rows, rounds, lines)
	}()
	for _, key := range []string{"order_id", "order_code"} {
		for _, layout := range layouts(key)[:2] {
			t.Run(key+", "+layout.name, func(t *testing.T) {
				k := &keyTables{t: t, d: d, rows: rows, key: key}
				k.make(layout.index != "")
				defer k.drop()
				// A hash join alone, the hint tried for #307, is not among
				// them: SQL Server has no plan for the comparison with it
				// and refuses the statement (error 8622).
				for _, c := range []keyTableCase{
					{"no index", false, asBuilt}, {"no index", false, ""},
					{"index on the key", true, asBuilt}, {"index on the key", true, ""},
				} {
					line := k.measure(c, rounds)
					line = fmt.Sprintf("| %s, %s, %s | %s", key, layout.name, c.name, line)
					t.Log(line)
					lines += line + "\n"
				}
			})
		}
	}
}

// keyTables is a target and a key table of it, by one key.
type keyTables struct {
	t    *testing.T
	d    *testdb.OwnDatabase
	rows int
	key  string
}

func (k *keyTables) target() definition.Table {
	return definition.Table{Database: k.d.Database(), Schema: "dbo", Name: "compared"}
}

// exec runs a statement and returns how long it took, and whether it ended
// within the longest a statement may take.
func (k *keyTables) exec(statement string) (took time.Duration, ended bool) {
	k.t.Helper()
	whole, stop := inTime(k.t)
	defer stop()
	ctx, cancel := context.WithTimeout(whole, longestStatement)
	defer cancel()
	began := time.Now()
	_, err := k.d.Query(ctx, statement)
	if err != nil && (ctx.Err() == nil || whole.Err() != nil) {
		k.t.Fatal(err)
	}
	return time.Since(began), err == nil
}

// make makes a target that holds every order, a hundredth of them as they were
// before a change, and the key table a sweep of it would fill.
func (k *keyTables) make(indexed bool) {
	k.t.Helper()
	at := func(place int) string {
		return firstOrder(k.rows).Add(time.Duration(place) * orderEvery).Format("2006-01-02 15:04:05")
	}
	statements := []string{"SELECT * INTO dbo.compared FROM dbo.orders WHERE 1 = 0"}
	if indexed {
		statements = append(statements, "CREATE CLUSTERED INDEX ix_compared ON dbo.compared ("+k.key+")")
	}
	for _, statement := range append(statements,
		"INSERT INTO dbo.compared WITH (TABLOCK) SELECT * FROM dbo.orders",
		fmt.Sprintf("UPDATE dbo.compared SET changed_at = DATEADD(second, -1, changed_at) WHERE changed_at >= '%s' AND changed_at < '%s'", at(k.rows/2), at(k.rows/2+k.rows/100)),
		fmt.Sprintf("SELECT %s, changed_at, CASE WHEN changed_at < '%s' THEN CONVERT(datetime2(6), changed_at) END AS scoot_swept INTO %s FROM dbo.orders",
			k.key, from(k.rows, 1).Format("2006-01-02 15:04:05"), definition.KeyTable(k.target()).Quoted())) {
		if _, ended := k.exec(statement); !ended {
			k.t.Fatalf("did not end: %s", statement)
		}
	}
}

func (k *keyTables) drop() {
	for _, table := range []definition.Table{k.target(), definition.KeyTable(k.target())} {
		if _, err := k.d.Exec(context.Background(), "DROP TABLE IF EXISTS "+table.Quoted()); err != nil {
			k.t.Error(err)
		}
	}
}

// measure times the three statements in each round, with the key table's index
// made before them and dropped after where the case has one.
func (k *keyTables) measure(c keyTableCase, rounds int) string {
	k.t.Helper()
	keys, key := definition.KeyTable(k.target()), []string{k.key}
	hinted := func(statement string) string {
		if !strings.HasSuffix(statement, asBuilt) {
			k.t.Fatalf("the statement does not end in%s: %s", asBuilt, statement)
		}
		return strings.TrimSuffix(statement, asBuilt) + c.hint
	}
	def := definition.Definition{Columns: []definition.Column{{Name: "order_id", Type: "bigint"}, {Name: "order_code", Type: "varchar(20)"}}}
	statements := []string{
		definition.RepeatedKeys(keys, def, key, 5),
		hinted(definition.Found(k.target(), keys, key, "changed_at", "scoot_swept", "datetime2(6)", mostRanges)),
		hinted(definition.NotAtSource(k.target(), keys, key)),
	}
	var built, together []time.Duration
	each := make([][]time.Duration, len(statements))
	over := make([]bool, len(statements))
	for round := range rounds + 1 {
		var sum time.Duration
		if c.indexed {
			took, ended := k.exec("CREATE CLUSTERED INDEX ix_keys ON " + keys.Quoted() + " (" + k.key + ")")
			if !ended {
				k.t.Fatal("the index was not built in time")
			}
			sum = took
			if counted(round, rounds) {
				built = append(built, took)
			}
		}
		cold(k.t, k.d)
		for i, statement := range statements {
			if over[i] {
				continue
			}
			took, ended := k.exec(statement)
			over[i] = !ended
			sum += took
			if counted(round, rounds) || over[i] {
				each[i] = append(each[i], took)
			}
		}
		if counted(round, rounds) {
			together = append(together, sum)
		}
		if c.indexed {
			k.exec("DROP INDEX ix_keys ON " + keys.Quoted())
		}
	}
	hint, line := strings.TrimSpace(c.hint), "-"
	if hint == "" {
		hint = "none"
	}
	if c.indexed {
		line = spread(built)
	}
	line = hint + " | " + line
	for i := range statements {
		line += " | " + spread(each[i])
		if over[i] {
			line += ", stopped"
		}
	}
	k.t.Logf("%s, hint %s, the comparison: %s", c.name, hint, k.comparison())
	return line + " | " + spread(together) + " |"
}

// comparison is the plan the last comparison had, and what it took.
func (k *keyTables) comparison() string {
	k.t.Helper()
	b := &bench{t: k.t, src: k.d, dst: k.d}
	plan, took := b.planUsed(part{"comparison", "WITH k AS (SELECT k.%$keys] AS k%GROUP BY r.part"})
	return fmt.Sprintf("%s; %d MB of memory and %d MB of tempdb", plan, took.memory, took.tempdb)
}

// TestMeasureMergeLogOfASweep sweeps a target whose database is in FULL
// recovery, once for each kind of key: every other measurement here is in
// SIMPLE, where a load is hardly logged.
func TestMeasureMergeLogOfASweep(t *testing.T) {
	rows, _ := measured(t)
	b := newBench(t, rows)
	for _, key := range []string{"order_id", "order_code"} {
		t.Run(key, func(t *testing.T) {
			on, name := b.on(t), "logged_by_"+key
			dir := on.project(name, fmt.Sprintf("strategy: merge\nkey: [%s]\nwatermark: changed_at\noverlap: %d minutes\n", key, rows/10_000))
			on.first(dir)
			defer on.dropTarget(name)
			// A database is in FULL recovery from its first full backup on.
			if _, err := b.dst.Exec(context.Background(), fmt.Sprintf("ALTER DATABASE [%s] SET RECOVERY FULL; BACKUP DATABASE [%[1]s] TO DISK = N'NUL'", b.dst.Database())); err != nil {
				t.Fatal(err)
			}
			of := on.run(engine.RunRequest{ProjectDir: dir, Sweep: true}, rows/1000+1, rows/1000+1)
			t.Logf("in FULL recovery, %s: the key table was %s MB, its fill wrote %s MB to the log, and the whole run %s", key, spreadMB([]int64{of.space.keyTable}), spreadMB([]int64{of.space.fillLog}), spreadMB([]int64{of.space.runLog}))
			if of.space.fillLog < of.space.keyTable/2 {
				t.Errorf("a fill that is logged whole wrote less than half of the key table")
			}
			if _, err := b.dst.Exec(context.Background(), fmt.Sprintf("ALTER DATABASE [%s] SET RECOVERY SIMPLE", b.dst.Database())); err != nil {
				t.Fatal(err)
			}
		})
	}
}
