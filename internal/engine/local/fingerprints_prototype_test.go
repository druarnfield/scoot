//go:build scoot_stagepoints

package local_test

// PROTOTYPE (#260): throwaway. `make prototype-fingerprints` runs every
// scenario against the compose databases and writes what happened to
// prototypes/fingerprints/transcript/. The checks hold what the README
// claims, losses included.

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/cli"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/state"
	"github.com/druarnfield/scoot/internal/testdb"
)

const printed = "source: src\ntable: {s}.src\ntarget: {s}.dst\nstrategy: group_replace\ngroup_by: [region]\nfingerprints: true\n"
const printedFull = "source: src\ntable: {s}.src\ntarget: {s}.dst\nstrategy: full\nfingerprints: true\n"
const salesSrc = "CREATE TABLE {s}.src (region nvarchar(20) NULL, id int NOT NULL, amount decimal(9,2) NULL)"

// wrote checks how many rows and groups a run wrote and left.
func (d *demo) wrote(p engine.PipelineResult, rows, unchanged int64) {
	d.t.Helper()
	d.want(p, rows)
	if p.Fingerprints == nil || p.Fingerprints.Unchanged != unchanged {
		d.t.Errorf("fingerprints: %+v; want %d groups unchanged", p.Fingerprints, unchanged)
	}
}

func (d *demo) status() {
	var out, errs bytes.Buffer
	app := cli.App{Stdout: &out, Stderr: &errs, LookupEnv: env(d.vars()), Engine: func(o engine.Options) engine.Engine { return local.New(o) }}
	app.Run(context.Background(), []string{"status", "--project-dir", writeProject(d.t, d.files)})
	fmt.Fprintf(&d.out, "\n    $ scoot status\n    %s\n", strings.ReplaceAll(strings.TrimSpace(out.String()+errs.String()), "\n", "\n    "))
}

// kept shows the fingerprint table's rows for the target.
func (d *demo) kept() {
	id := state.FingerprintTarget(d.f.Project, testdb.Database()+"."+d.f.Table("dst"))
	for _, r := range d.f.Query("SELECT CONVERT(varchar(40), group_key, 2), rows, CONVERT(varchar(40), hash, 2) FROM _scoot.fingerprints WHERE target_id = 0x" + id + " ORDER BY group_key") {
		fmt.Fprintf(&d.out, "    _scoot.fingerprints: group %s… | %d rows | hash %s…\n", mssql.String(r[0])[:8], mssql.Int(r[1]), mssql.String(r[2])[:8])
	}
}

const rowText = "COALESCE(region, N'NULL') + N'/' + CAST(id AS nvarchar(9)) + N'/' + COALESCE(CAST(amount AS nvarchar(20)), N'NULL')"

func TestPrototypeFingerprints(t *testing.T) {
	t.Run("01-ordinary-life", func(t *testing.T) {
		d := newDemo(t, "First run, nothing changed, one group changed, a new group, a vanished one, a failed run, a full refresh")
		d.exec(salesSrc)
		d.exec("INSERT INTO {s}.src VALUES (N'north', 1, 10), (N'north', 2, 20), (N'south', 3, 30), (NULL, 4, 40)")
		d.pipeline("sales", printed)
		d.plan()
		d.wrote(d.run(), 4, 0)
		d.kept()
		d.plan()
		d.wrote(d.run(), 0, 3)
		d.exec("UPDATE {s}.src SET amount = 11 WHERE id = 1")
		d.exec("INSERT INTO {s}.src VALUES (N'west', 5, 50)")
		d.say("The run fails inside the control transaction. The target and its fingerprints stay as they were.")
		d.point = engine.StagePointBeforeCommit
		d.fails(d.run(), engine.FailApplyFailed)
		d.wrote(d.run(), 3, 2)
		d.status()
		d.exec("DELETE FROM {s}.src WHERE region = N'south'")
		d.wrote(d.run(), 0, 3)
		d.say("South comes back as it was: its fingerprint was kept, so nothing is written.")
		d.exec("INSERT INTO {s}.src VALUES (N'south', 3, 30)")
		d.wrote(d.run(), 0, 4)
		d.holds(rowText, "north/1/11.00 north/2/20.00 NULL/4/40.00 south/3/30.00 west/5/50.00")
		d.plan("--full-refresh")
		d.wrote(d.run(true), 5, 0)
	})
	t.Run("02-full", func(t *testing.T) {
		d := newDemo(t, "One fingerprint for a whole full extract")
		d.exec(salesSrc)
		d.exec("INSERT INTO {s}.src VALUES (N'north', 1, 10), (N'south', 2, 20)")
		d.pipeline("sales", printedFull)
		d.wrote(d.run(), 2, 0)
		d.plan()
		d.wrote(d.run(), 0, 1)
		d.status()
		d.exec("UPDATE {s}.src SET amount = 11 WHERE id = 1")
		d.wrote(d.run(), 2, 0)
		d.exec("DELETE FROM {s}.dst WHERE id = 1")
		d.plan()
		d.wrote(d.run(), 2, 0)
		d.holds(rowText, "north/1/11.00 south/2/20.00")
		d.exec("DELETE FROM {s}.src")
		d.fails(d.run(), engine.FailEmptyExtract)
		d.pipeline("sales", printedFull+"allow_empty: true\n")
		d.want(d.run(), 0)
		d.holds(rowText, "")
		d.wrote(d.run(), 0, 1)
	})
	t.Run("03-deleted-by-hand", func(t *testing.T) {
		d := newDemo(t, "Rows changed on the target by hand: what the row count catches and what it does not")
		d.exec(salesSrc)
		d.exec("INSERT INTO {s}.src VALUES (N'north', 1, 10), (N'north', 2, 20), (N'south', 3, 30)")
		d.pipeline("sales", printed)
		d.wrote(d.run(), 3, 0)
		d.say("CAUGHT: a group deleted. Without the count it would never come back, as the source has not changed.")
		d.exec("DELETE FROM {s}.dst WHERE region = N'south'")
		d.plan()
		d.wrote(d.run(), 3, 0)
		d.holds(rowText, "north/1/10.00 north/2/20.00 south/3/30.00")
		d.wrote(d.run(), 0, 2)
		d.say("LOSS: a value edited. The count is the same, so the edit stays until the group changes at the source.")
		d.exec("UPDATE {s}.dst SET amount = 999 WHERE id = 3")
		d.wrote(d.run(), 0, 2)
		d.holds(rowText, "north/1/10.00 north/2/20.00 south/3/999.00")
		d.say("LOSS: one row deleted and another added. The same.")
		d.exec("DELETE FROM {s}.dst WHERE id = 2; INSERT INTO {s}.dst VALUES (N'east', 9, 90)")
		d.wrote(d.run(), 0, 2)
		d.say("When the source next changes north, the count of its rows is wrong and every group is written.")
		d.exec("UPDATE {s}.src SET amount = 12 WHERE id = 1")
		d.wrote(d.run(), 3, 0)
		d.holds(rowText, "east/9/90.00 north/1/12.00 north/2/20.00 south/3/30.00")
	})
	t.Run("04-equal-by-collation", func(t *testing.T) {
		d := newDemo(t, "Two groups to scoot that are one to the target: North and north")
		d.exec(salesSrc)
		d.exec("INSERT INTO {s}.src VALUES (N'North', 1, 10), (N'north', 2, 20), (N'south', 3, 30)")
		d.pipeline("sales", printed)
		d.wrote(d.run(), 3, 0)
		d.wrote(d.run(), 0, 3)
		d.exec("UPDATE {s}.src SET amount = 21 WHERE id = 2")
		d.say("Only north changed. Deleting it on the target deletes North too, which would not be loaded again. The rows deleted are not the rows recorded, so the run undoes the delete and writes everything.")
		d.wrote(d.run(), 3, 0)
		d.holds(rowText, "North/1/10.00 north/2/21.00 south/3/30.00")
	})
	t.Run("05-no-usable-fingerprints", func(t *testing.T) {
		d := newDemo(t, "Fingerprints added to a target, a new column, a damaged record, fingerprints taken out")
		d.exec(salesSrc)
		d.exec("INSERT INTO {s}.src VALUES (N'north', 1, 10), (N'south', 2, 20)")
		d.pipeline("sales", strings.Replace(printed, "fingerprints: true\n", "", 1))
		d.want(d.run(), 2)
		d.pipeline("sales", printed)
		d.plan()
		d.wrote(d.run(), 2, 0)
		d.exec("ALTER TABLE {s}.src ADD note nvarchar(10) NULL")
		d.plan()
		d.wrote(d.run(), 2, 0)
		d.wrote(d.run(), 0, 2)
		d.f.Exec("UPDATE _scoot.load_state SET format = 99 WHERE project = N'" + d.f.Project + "'")
		d.say("The record's format is set to 99 by hand.")
		d.plan()
		d.wrote(d.run(), 2, 0)
		d.f.Exec("DELETE TOP (1) FROM _scoot.fingerprints WHERE target_id = 0x" + state.FingerprintTarget(d.f.Project, testdb.Database()+"."+d.f.Table("dst")))
		d.say("One row is deleted from _scoot.fingerprints by hand.")
		d.wrote(d.run(), 2, 0)
		d.pipeline("sales", strings.Replace(printed, "fingerprints: true\n", "", 1))
		d.want(d.run(), 2)
		d.kept()
		d.pipeline("sales", printed)
		d.wrote(d.run(), 2, 0)
	})
	t.Run("07-what-counts-as-a-change", func(t *testing.T) {
		d := newDemo(t, "Row order, column order, duplicate rows, NULL beside text, a value the target rounds")
		d.exec(salesSrc)
		d.exec("INSERT INTO {s}.src VALUES (N'a', 1, 10), (N'a', 1, 10), (N'b', 2, NULL), (N'c', 3, 30)")
		d.pipeline("sales", printed)
		d.wrote(d.run(), 4, 0)
		d.say("The rows are written again in another order, and the columns are moved.")
		d.exec("DROP TABLE {s}.src; CREATE TABLE {s}.src (amount decimal(9,2) NULL, id int NOT NULL, region nvarchar(20) NULL)")
		d.exec("INSERT INTO {s}.src VALUES (30, 3, N'c'), (NULL, 2, N'b'), (10, 1, N'a'), (10, 1, N'a')")
		d.wrote(d.run(), 0, 3)
		d.say("The two equal rows of a become two other equal rows. An XOR of the hashes would see no change.")
		d.exec("UPDATE {s}.src SET amount = 11 WHERE region = N'a'")
		d.wrote(d.run(), 2, 2)
		d.say("NULL becomes the text n, which is how NULL is written into the hash.")
		d.exec("UPDATE {s}.src SET region = N'n' WHERE region = N'c'")
		d.wrote(d.run(), 1, 2)
		d.exec("UPDATE {s}.src SET region = NULL WHERE region = N'n'")
		d.wrote(d.run(), 1, 2)
	})
	t.Run("08-rounded-by-an-override", func(t *testing.T) {
		d := newDemo(t, "A change smaller than the target's type is no change")
		d.exec("CREATE TABLE {s}.src (region nvarchar(20) NOT NULL, amount decimal(18,6) NOT NULL)")
		d.exec("INSERT INTO {s}.src VALUES (N'a', 1.000001)")
		d.pipeline("sales", printed+"columns:\n  amount: {type: \"decimal(9,2)\"}\n")
		d.wrote(d.run(), 1, 0)
		d.exec("UPDATE {s}.src SET amount = 1.000002")
		d.wrote(d.run(), 0, 1)
	})
	t.Run("09-definition-change-alone", func(t *testing.T) {
		d := newDemo(t, "A new clustered index with no group changed")
		d.exec(salesSrc)
		d.exec("INSERT INTO {s}.src VALUES (N'a', 1, 10), (N'b', 2, 20)")
		d.pipeline("sales", printed)
		d.wrote(d.run(), 2, 0)
		d.pipeline("sales", printed+"clustered_index: [region]\n")
		d.wrote(d.run(), 0, 2)
		d.holds(rowText, "a/1/10.00 b/2/20.00")
		if n := d.f.Query("SELECT COUNT(*) FROM sys.indexes WHERE type = 1 AND object_id = OBJECT_ID(N'" + d.f.Table("dst") + "')"); mssql.Int(n[0][0]) != 1 {
			t.Error("the index was not built")
		}
		d.wrote(d.run(), 0, 2)
	})
	t.Run("10-oracle", func(t *testing.T) {
		d := newDemo(t, "An Oracle source: every kind of column")
		d.o = testdb.NewOracle(t)
		d.files["sources/ora.yaml"] = d.o.SourceFile()
		table := d.o.CreateTable("SRC", "REGION VARCHAR2(10), N NUMBER, F BINARY_DOUBLE, D DATE, T TIMESTAMP(6), C CLOB, R RAW(8)")
		d.o.Exec("INSERT INTO " + table + " VALUES ('a', 1.5, 0.1, DATE '2026-12-24', TIMESTAMP '2026-12-24 10:00:00.123456', 'text', HEXTORAW('00FF'))")
		d.o.Exec("INSERT INTO " + table + " VALUES ('b', NULL, NULL, NULL, NULL, NULL, NULL)")
		d.pipeline("sales", "source: ora\ntable: "+table+"\ntarget: {s}.dst\nstrategy: group_replace\ngroup_by: [REGION]\nfingerprints: true\n")
		d.wrote(d.run(), 2, 0)
		d.wrote(d.run(), 0, 2)
		d.o.Exec("UPDATE " + table + " SET T = TIMESTAMP '2026-12-24 10:00:00.123457' WHERE REGION = 'a'")
		d.wrote(d.run(), 1, 1)
	})
}

// Alone in a test of its own: it changes the format the engine writes.
func TestPrototypeFingerprintsUpgrade(t *testing.T) {
	t.Run("06-a-new-way-of-hashing", func(t *testing.T) {
		d := newDemo(t, "An engine upgrade that hashes another way")
		d.exec(salesSrc)
		d.exec("INSERT INTO {s}.src VALUES (N'north', 1, 10), (N'south', 2, 20), (N'west', 3, 30)")
		d.pipeline("sales", printed)
		d.wrote(d.run(), 3, 0)
		d.kept()
		d.exec("UPDATE {s}.src SET amount = 11 WHERE id = 1")
		d.exec("DELETE FROM {s}.src WHERE region = N'west'")
		state.FingerprintFormat = 2
		defer func() { state.FingerprintFormat = 1 }()
		d.say("The newer engine writes format 2. It compares by format 1, writes only north, and records format 2 for the groups it read.")
		d.plan()
		d.wrote(d.run(), 1, 1)
		d.kept()
		d.wrote(d.run(), 0, 2)
		d.say("West returns. Its fingerprint could not be carried over, so it counts as new; the target still holds its row, and the count of deleted rows has every group written.")
		d.exec("INSERT INTO {s}.src VALUES (N'west', 3, 30)")
		d.wrote(d.run(), 3, 0)
		d.holds(rowText, "north/1/11.00 south/2/20.00 west/3/30.00")
		state.FingerprintFormat = 1
		d.say("The older engine meets format 2. (The schema version would refuse it first.)")
		d.plan()
	})
}
