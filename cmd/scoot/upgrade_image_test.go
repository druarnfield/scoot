package main_test

// The upgrade test (spec #265, Testing Decisions, the fourth check): the
// scoot last released loads targets, and then a new image runs the same
// project against the same database, each as a user runs it. `make
// test-upgrade` runs it against an image that is there, and the release
// workflow before anything is published (docs/maintainers/releasing.md).

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/state"
	"github.com/druarnfield/scoot/internal/testdb"
)

const (
	releasesOf    = "druarnfield/scoot"
	releasedImage = "ghcr.io/druarnfield/scoot"
)

// githubRelease is a release as `gh release list` gives it.
type githubRelease struct {
	TagName      string
	IsDraft      bool
	IsPrerelease bool
}

// versionNumbers is a version's three numbers and what follows them.
var versionNumbers = regexp.MustCompile(`^(\d+)\.(\d+)\.(\d+)(-.+)?$`)

// lastRelease is the version an upgrade to the given one comes from: the
// highest that is released and below it, so that the rerun of a release half
// published does not find itself. A rehearsal's 0.0.0 is above none, and
// comes from the highest of all. What is not released to users is passed
// over: a draft, and a version with a suffix, such as 1.2.0-rc1.
func lastRelease(releases []githubRelease, version string) (string, error) {
	numbers := func(version string) []int {
		m := versionNumbers.FindStringSubmatch(version)
		if m == nil {
			return nil
		}
		var out []int
		for _, digits := range m[1:4] {
			n, _ := strconv.Atoi(digits)
			out = append(out, n)
		}
		return out
	}
	to := numbers(version)
	if to == nil {
		return "", fmt.Errorf("%q is not a version", version)
	}
	var highest, below string
	for _, r := range releases {
		v, tagged := strings.CutPrefix(r.TagName, "v")
		n := numbers(v)
		if !tagged || n == nil || strings.Contains(v, "-") || r.IsDraft || r.IsPrerelease {
			continue
		}
		if highest == "" || slices.Compare(n, numbers(highest)) > 0 {
			highest = v
		}
		if slices.Compare(n, to) < 0 && (below == "" || slices.Compare(n, numbers(below)) > 0) {
			below = v
		}
	}
	switch {
	case below != "":
		return below, nil
	case highest != "":
		return highest, nil
	}
	return "", fmt.Errorf("none of the %d releases is one to upgrade from", len(releases))
}

func TestTheLastReleaseIsTheHighestBelowTheNewOne(t *testing.T) {
	released := []githubRelease{
		{TagName: "v0.9.0"}, {TagName: "v0.10.1"}, {TagName: "v0.10.0"}, {TagName: "v0.2.0"},
		{TagName: "v0.11.0-rc1"}, {TagName: "v0.12.0", IsDraft: true}, {TagName: "v0.13.0", IsPrerelease: true}, {TagName: "nightly"},
	}
	for version, want := range map[string]string{
		"0.11.0":          "0.10.1",
		"0.10.1":          "0.10.0", // a rerun: it is there already
		"0.9.1":           "0.9.0",  // a fix of an older line
		"0.10.0-rc2":      "0.9.0",
		"0.0.0-rehearsal": "0.10.1",
	} {
		if got, err := lastRelease(released, version); got != want || err != nil {
			t.Errorf("the last release before %s: %q, %v; want %s", version, got, err, want)
		}
	}
	if got, err := lastRelease(released[4:], "1.0.0"); err == nil {
		t.Errorf("with nothing released: %q, want an error", got)
	}
	if got, err := lastRelease(released, "dev"); err == nil {
		t.Errorf("for an image with no version: %q, want an error", got)
	}
}

// upgradeTest is a database that both engines work in, with the sources and
// the targets.
type upgradeTest struct {
	t *testing.T
	d *testdb.OwnDatabase
	// env is the variables the project's files refer to.
	env map[string]string
}

func (u upgradeTest) exec(batches ...string) {
	u.t.Helper()
	for _, tsql := range batches {
		if _, err := u.d.Exec(context.Background(), tsql); err != nil {
			u.t.Fatalf("%s: %v", tsql, err)
		}
	}
}

func (u upgradeTest) query(tsql string) [][]any {
	u.t.Helper()
	rows, err := u.d.Query(context.Background(), tsql)
	if err != nil {
		u.t.Fatalf("%s: %v", tsql, err)
	}
	return rows
}

func (u upgradeTest) schemaVersion() int64 {
	u.t.Helper()
	return mssql.Int(u.query("SELECT version FROM _scoot.schema_version")[0][0])
}

// holds checks every row of every target: one loaded twice shows twice.
func (u upgradeTest) holds(when, products, orders, stock string) {
	u.t.Helper()
	for _, target := range []struct{ name, row, want string }{
		{"products", "CONCAT(product_id, ':', name)", products},
		{"orders", "CONCAT(order_id, ':', amount)", orders},
		{"stock", "CONCAT(CONVERT(char(10), stock_date, 23), ':', item, ':', on_hand)", stock},
	} {
		var rows []string
		for _, row := range u.query("SELECT " + target.row + " AS r FROM mart." + target.name + " ORDER BY 1") {
			rows = append(rows, mssql.String(row[0]))
		}
		if got := strings.Join(rows, " "); got != target.want {
			u.t.Errorf("%s mart.%s holds %q, want %q", when, target.name, got, target.want)
		}
	}
}

// everything is every table of the database and every row in it.
func (u upgradeTest) everything() []string {
	u.t.Helper()
	var all []string
	for _, table := range u.query("SELECT CONCAT(QUOTENAME(OBJECT_SCHEMA_NAME(object_id)), '.', QUOTENAME(name)) FROM sys.tables") {
		name := mssql.String(table[0])
		all = append(all, name)
		for _, row := range u.query("SELECT (SELECT s.* FOR JSON PATH, INCLUDE_NULL_VALUES, WITHOUT_ARRAY_WRAPPER) AS r FROM " + name + " AS s") {
			all = append(all, name+" "+mssql.String(row[0]))
		}
	}
	slices.Sort(all)
	return all
}

// scootUser is one image, and the project with the `engine` key it needs.
type scootUser struct {
	u        upgradeTest
	img, dir string
}

// run is a run that must succeed. It returns the run's id and its log.
func (s scootUser) run(key, summary string) (id, log string) {
	s.u.t.Helper()
	r := scootRun(s.u.t, s.img, s.dir, s.u.env, "--run-key", key)
	closing := regexp.MustCompile(`run ([0-9a-f-]{36}) succeeded in .*: ` + regexp.QuoteMeta(summary) + `\n$`).FindStringSubmatch(r.stderr)
	if r.code != 0 || closing == nil {
		s.u.t.Fatalf("%s under the run key %s: exit %d, want 0 and %q:\n%s", s.img, key, r.code, summary, r.stderr)
	}
	return closing[1], r.stderr
}

// document reads what a command prints as JSON.
func (s scootUser) document(into any, command string, args ...string) {
	s.u.t.Helper()
	r := scootCommand(s.u.t, s.img, s.dir, s.u.env, command, append(args, "--format", "json")...)
	if err := json.Unmarshal([]byte(r.stdout), into); r.code != 0 || err != nil {
		s.u.t.Fatalf("%s %s %v: exit %d, %v\n%s%s", s.img, command, args, r.code, err, r.stdout, r.stderr)
	}
}

// showsNoSweep checks the status of a run a released engine made. None of
// them could sweep, so "no" is what happened: the run says so, and no pipeline
// run has anything of a sweep or calls it not recorded.
func showsNoSweep(t *testing.T, one engine.StatusResult) {
	t.Helper()
	if one.Run == nil {
		return
	}
	if one.Run.Sweep {
		t.Errorf("status --run %s says that a sweep was asked for", one.Run.RunID)
	}
	for _, p := range one.Pipelines {
		if p.Sweep != nil || slices.Contains(p.NotRecorded, "sweep") {
			t.Errorf("status --run %s: %s shows the sweep %+v, not recorded %v; want none, and not named", one.Run.RunID, p.Pipeline, p.Sweep, p.NotRecorded)
		}
	}
}

func TestUpgradeFromTheLastRelease(t *testing.T) {
	img := image(t)
	version := inspect(t, img).Config.Labels["org.opencontainers.image.version"]
	gh := exec.Command("gh", "release", "list", "--repo", releasesOf, "--limit", "1000", "--json", "tagName,isDraft,isPrerelease")
	var refusal strings.Builder
	gh.Stderr = &refusal
	listed, err := gh.Output()
	if err != nil {
		t.Fatalf("list the releases of %s, for which gh must be logged in: %v\n%s", releasesOf, err, refusal.String())
	}
	var releases []githubRelease
	if err := json.Unmarshal(listed, &releases); err != nil {
		t.Fatal(err)
	}
	last, err := lastRelease(releases, version)
	if err != nil {
		t.Fatalf("which release does %s upgrade? %v", img, err)
	}
	t.Logf("from the released %s to %s, version %s", last, img, version)
	// Pulled here, so that a run's stderr is scoot's alone.
	if r := docker(t, "pull", "--quiet", releasedImage+":"+last); r.code != 0 {
		t.Fatalf("pull the released image:\n%s", r.stderr)
	}

	// A database of its own: the released engine must find no state schema.
	f := testdb.New(t)
	u := upgradeTest{t, testdb.NewDatabase(t), f.Env()}
	in := func(file string) string { return strings.ReplaceAll(file, testdb.Database(), u.d.Database()) }
	user := func(img, version string) scootUser {
		return scootUser{u, img, projectDir(t, map[string]string{
			"scoot_project.yaml":      strings.Replace(in(f.ProjectFile()), "engine: 0.0.0", "engine: "+version, 1),
			"sources/shop.yaml":       in(f.SourceFile()),
			"pipelines/products.yaml": "source: shop\ntable: shop.products\ntarget: mart.products\nstrategy: full\nclustered_index: [product_id]\n",
			"pipelines/orders.yaml":   "source: shop\ntable: shop.orders\ntarget: mart.orders\nstrategy: append\n",
			"pipelines/stock.yaml":    "source: shop\ntable: shop.stock\ntarget: mart.stock\nstrategy: group_replace\ngroup_by: [stock_date]\n",
		})}
	}
	older, newer := user(releasedImage+":"+last, last), user(img, version)

	// Two nights of the released engine. The sources hold only the latest
	// night, so a target loaded again from nothing would lack the first.
	u.exec("CREATE SCHEMA shop",
		"CREATE TABLE shop.products (product_id int NOT NULL, name nvarchar(20) NULL)",
		"CREATE TABLE shop.orders (order_id int NOT NULL, amount decimal(9,2) NULL)",
		"CREATE TABLE shop.stock (stock_date date NOT NULL, item nvarchar(20) NOT NULL, on_hand int NOT NULL)",
		"INSERT INTO shop.products VALUES (1, N'lamp'), (2, N'desk')",
		"INSERT INTO shop.orders VALUES (1, 10.50), (2, 20.00)",
		"INSERT INTO shop.stock VALUES ('2026-12-01', N'lamp', 8), ('2026-12-02', N'lamp', 7)")
	first, _ := older.run("night-1", "3 succeeded")
	u.exec("DELETE FROM shop.products WHERE product_id = 2; INSERT INTO shop.products VALUES (3, N'chair')",
		"DELETE FROM shop.orders; INSERT INTO shop.orders VALUES (3, 30.25)",
		"DELETE FROM shop.stock; INSERT INTO shop.stock VALUES ('2026-12-02', N'lamp', 5), ('2026-12-03', N'desk', 4)")
	second, _ := older.run("night-2", "3 succeeded")
	const products, orders, stock = "1:lamp 3:chair", "1:10.50 2:20.00 3:30.25", "2026-12-01:lamp:8 2026-12-02:lamp:5 2026-12-03:desk:4"
	u.holds("after the released engine", products, orders, stock)
	before := u.schemaVersion()

	// The new engine's first run is a retry under a used run key. It
	// migrates, skips every pipeline and loads nothing twice.
	retry, log := newer.run("night-2", "0 succeeded, 3 skipped")
	if n := strings.Count(log, "skipped: already succeeded in run "+second+" at "); n != 3 {
		t.Errorf("%d pipelines were skipped for the run %s, want 3:\n%s", n, second, log)
	}
	u.holds("after the retry", products, orders, stock)
	after := u.schemaVersion()
	if after != state.Version {
		t.Errorf("the state schema is at version %d after the new engine ran, want %d", after, state.Version)
	}
	// Its log says so, and no later run's does.
	migrated := fmt.Sprintf("migrated the state schema from version %d to version %d in ", before, state.Version)
	if n := strings.Count(log, migrated); (before < state.Version) != (n == 1) {
		t.Errorf("the log says %q %d times, and the state schema was at version %d before:\n%s", migrated, n, before, log)
	}

	var plan engine.PlanResult
	newer.document(&plan, "plan")
	if len(plan.Pipelines) != 3 {
		t.Errorf("the plan has %d pipelines, want 3", len(plan.Pipelines))
	}
	for _, p := range plan.Pipelines {
		if p.Outcome != engine.PlanWouldRun || p.FirstRun || len(p.DefinitionChanges) != 0 {
			t.Errorf("the plan of %s after the upgrade: %+v; want it to load on", p.Pipeline, p)
		}
	}

	// The next night: every strategy loads on from what is there.
	u.exec("DELETE FROM shop.products WHERE product_id = 3; INSERT INTO shop.products VALUES (4, N'shelf')",
		"DELETE FROM shop.orders; INSERT INTO shop.orders VALUES (4, 40.00)",
		"DELETE FROM shop.stock; INSERT INTO shop.stock VALUES ('2026-12-03', N'desk', 6), ('2026-12-04', N'lamp', 2)")
	third, log := newer.run("night-3", "3 succeeded")
	if strings.Contains(log, "migrated the state schema") {
		t.Errorf("the run after the one that migrated says that it did too:\n%s", log)
	}
	u.holds("after the new engine", "1:lamp 4:shelf", "1:10.50 2:20.00 3:30.25 4:40.00",
		"2026-12-01:lamp:8 2026-12-02:lamp:5 2026-12-03:desk:6 2026-12-04:lamp:2")

	// Status shows the released engine's runs beside the new one's.
	var list engine.StatusResult
	newer.document(&list, "status", "--runs")
	var runs []string
	for _, r := range list.Runs {
		runs = append(runs, r.RunID+" "+string(r.Outcome))
	}
	if want := []string{third + " succeeded", retry + " succeeded", second + " succeeded", first + " succeeded"}; !slices.Equal(runs, want) {
		t.Errorf("status --runs lists %q, want %q", runs, want)
	}
	for _, id := range []string{first, second} {
		var one engine.StatusResult
		newer.document(&one, "status", "--run", id)
		if one.Run == nil || one.Run.EngineVersion != last || len(one.Pipelines) != 3 {
			t.Errorf("status --run %s: %+v with %d pipelines, want a run of scoot %s with 3", id, one.Run, len(one.Pipelines), last)
		}
		showsNoSweep(t, one)
		for _, p := range one.Pipelines {
			if p.Outcome == nil || *p.Outcome != engine.OutcomeSucceeded || p.RowsInserted == nil || *p.RowsInserted == 0 {
				t.Errorf("status --run %s: %+v, want it succeeded, with the rows it loaded", id, p)
			}
		}
	}

	// There is no way back past a migration.
	if state.Version == before {
		t.Logf("scoot %s knows this version of the state schema too, %d: nothing to refuse", last, before)
		return
	}
	left := u.everything()
	for _, command := range []string{"run", "plan", "status"} {
		message := wantExitTwo(t, scootCommand(t, older.img, older.dir, u.env, command))
		for _, says := range []string{"state_schema_newer", fmt.Sprintf("version %d", after), fmt.Sprintf("version %d", before)} {
			if !strings.Contains(message, says) {
				t.Errorf("the refusal of `scoot %s` by %s does not say %q: %s", command, last, says, message)
			}
		}
	}
	if now := u.everything(); !slices.Equal(now, left) {
		t.Errorf("scoot %s refused and still changed the database:\n got %s\nwant %s", last, strings.Join(now, "\n"), strings.Join(left, "\n"))
	}
}
