package state

import (
	"context"
	"fmt"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/numtext"
)

// The version checks. A run migrates the state schema or finds it current
// when it starts, and a newer engine may migrate it at any moment after
// that. So whatever changes scoot's records later checks the version again,
// by one of two reads:
//
//	CheckVersion  an ordinary read that holds nothing: a cheap early answer
//	HoldVersion   the first statement of a transaction that changes records;
//	              no migration can start until that transaction ends
//
// Migrate takes the version row exclusively before it changes any table.
// Both sides take that row first, so whichever comes second waits there,
// holding nothing the other needs. Checked last instead, the two deadlocked.

// CheckVersion reads the state schema's version, outside any transaction,
// and returns an error when it is not the engine's: the engine error
// state_schema_newer when a newer engine has migrated it since the run
// started. It holds no lock once it returns. Where the database's plain
// reads take locks it waits for a migration in progress, for at most wait;
// where they do not (READ_COMMITTED_SNAPSHOT) it sees the version from
// before that migration.
func CheckVersion(ctx context.Context, r mssql.Executor, wait time.Duration) error {
	return migrating(checkVersion(ctx, r, "", wait), wait)
}

// HoldVersion is CheckVersion inside a transaction, and keeps the version as
// it is until that transaction ends: a migration waits for it. Send it
// before the transaction reads or changes any other record. It waits at most
// wait for a migration in progress, which is then also the limit on every
// later lock wait of the transaction.
//
// HOLDLOCK is what holds the version, and what makes the read take a lock at
// all in a database with READ_COMMITTED_SNAPSHOT on.
func HoldVersion(ctx context.Context, tx *mssql.Tx, wait time.Duration) error {
	return migrating(checkVersion(ctx, tx, holding, wait), wait)
}

// holding is the hint of a read that keeps what it read as it is until its
// transaction ends.
const holding = " WITH (HOLDLOCK)"

// migrating words a version check that waited too long.
func migrating(err error, wait time.Duration) error {
	return timedOut(err, "a run of another engine was migrating the state schema and was not done", lockWaited(wait))
}

func checkVersion(ctx context.Context, r mssql.Executor, hint string, wait time.Duration) error {
	rows, err := r.Query(ctx, limited(wait, "SELECT MAX(version) AS version FROM _scoot.schema_version"+hint))
	if err != nil {
		return err
	}
	var version int64
	if len(rows) == 1 {
		version = mssql.Int(rows[0][0])
	}
	switch {
	case version > Version:
		return engine.Errorf(engine.CodeStateSchemaNewer, "the state schema moved to version %d while this run was going, and this engine (%s) knows version %d", version, engine.Version(), Version)
	case version < Version:
		return Older(version)
	}
	return nil
}

// recordsWait is the least a statement of WithLockWait waits. Runs that start
// or finish together hold each other's rows for a moment, and an environment
// that waits for no reader of a target should not fail over that.
const recordsWait = 5 * time.Second

// WithLockWait bounds what is read and written of scoot's records outside a
// control transaction, by a run and by plan, status and doctor. No version
// check covers it, so it can meet a migration that already has the table:
// each statement sent through what it returns waits at most lockWait for a
// lock, or recordsWait when that is longer, and its error then says what it
// waited for.
func WithLockWait(r mssql.Executor, lockWait time.Duration) mssql.Executor {
	return waiting(r, lockWait, "another session, such as a run that was migrating the state schema, held scoot's records and was not done")
}

// WithMetadataWait is WithLockWait for what is read of the environment's own
// metadata: whether a target exists, its columns, its index and how many rows
// it has. SQL Server keeps that in tables of its own, which a session that
// changes any table of the database, as another run's swap does, holds until
// it is done.
func WithMetadataWait(r mssql.Executor, lockWait time.Duration) mssql.Executor {
	return waiting(r, lockWait, "another session, such as a run that was changing its target, held the database's metadata and was not done")
}

func waiting(r mssql.Executor, lockWait time.Duration, held string) mssql.Executor {
	b := bounded{r: r, wait: lockWait, held: held, waited: lockWaited(lockWait)}
	if lockWait < recordsWait {
		b.wait = recordsWait
		b.waited = fmt.Sprintf("the %s scoot waits at the least (the environment's lock_wait_seconds is %d)", seconds(recordsWait), int64(lockWait/time.Second))
	}
	return b
}

type bounded struct {
	r    mssql.Executor
	wait time.Duration
	// held is who may have had the lock, as a message says it.
	held string
	// waited is that wait, as the message says it.
	waited string
}

func (b bounded) Exec(ctx context.Context, tsql string) (int64, error) {
	n, err := b.r.Exec(ctx, limited(b.wait, tsql))
	return n, b.timedOut(err)
}

func (b bounded) Query(ctx context.Context, tsql string) ([][]any, error) {
	rows, err := b.r.Query(ctx, limited(b.wait, tsql))
	return rows, b.timedOut(err)
}

func (b bounded) timedOut(err error) error {
	return timedOut(err, b.held, b.waited)
}

// limited is a statement that waits at most wait for a lock. It is run by an
// EXEC of its own: SQL Server compiles a batch whole before it runs the SET,
// and to compile a statement on a table a migration has altered it waits for
// the migration, with whatever limit there was before.
func limited(wait time.Duration, tsql string) string {
	return fmt.Sprintf("SET LOCK_TIMEOUT %d; EXEC (%s)", wait.Milliseconds(), lit(tsql))
}

// timedOut words a statement that waited too long for a lock by what it
// waited for and for how long. Any other error, and none, is returned as it
// is.
func timedOut(err error, what, waited string) error {
	if !mssql.LockTimedOut(err) {
		return err
	}
	return &mssql.Error{
		Number: mssql.LockTimeoutNumber, Cause: err,
		Text: fmt.Sprintf("%s after %s: %v", what, waited, err),
	}
}

// lockWaited is a wait of the environment's lock_wait_seconds as a message
// says it.
func lockWaited(wait time.Duration) string {
	return fmt.Sprintf("the %s scoot waits (the environment's lock_wait_seconds)", seconds(wait))
}

func seconds(d time.Duration) string { return numtext.Count(int64(d/time.Second), "second") }
