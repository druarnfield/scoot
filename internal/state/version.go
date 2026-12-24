package state

import (
	"context"
	"errors"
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
	return checkVersion(ctx, r, "", wait)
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
	return checkVersion(ctx, tx, " WITH (HOLDLOCK)", wait)
}

func checkVersion(ctx context.Context, r mssql.Executor, hint string, wait time.Duration) error {
	rows, err := r.Query(ctx, fmt.Sprintf("SET LOCK_TIMEOUT %d; SELECT MAX(version) AS version FROM _scoot.schema_version%s", wait.Milliseconds(), hint))
	if err != nil {
		return timedOut(err, "a run of another engine was migrating the state schema and was not done", wait)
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

// timedOut words a statement that waited too long for a lock by what it
// waited for. Any other error is returned as it is.
func timedOut(err error, what string, wait time.Duration) error {
	var sqlErr *mssql.Error
	if !errors.As(err, &sqlErr) || !sqlErr.Has(mssql.LockTimeoutNumber) {
		return err
	}
	return &mssql.Error{
		Number: mssql.LockTimeoutNumber, Cause: err,
		Text: fmt.Sprintf("%s after the %s scoot waits (the environment's lock_wait_seconds): %v", what, numtext.Count(int64(wait/time.Second), "second"), err),
	}
}
