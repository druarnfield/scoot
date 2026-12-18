package oracle

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/duck"
)

// Config is how to reach one Oracle database.
type Config struct {
	Host        string
	Port        int
	ServiceName string
	User        string
	Password    string
}

// Database is one Oracle database known to a DuckDB under a name.
type Database struct {
	db   *duck.DB
	name string

	mu sync.Mutex
	// leaving are the statements a cancelled caller went on without
	// (duck.Await): each channel is closed when its statement ends.
	leaving []<-chan struct{}
}

// await runs one statement under duck.Await: a cancelled caller is not kept
// waiting on Oracle while it is silent, before the first row of a slow
// query. A statement the caller went on without is remembered for Close.
func await[T any](ctx context.Context, d *Database, do func() (T, error)) (T, error) {
	v, err, left := duck.Await(ctx, d.db, do)
	if left != nil {
		d.mu.Lock()
		d.leaving = append(d.leaving, left)
		d.mu.Unlock()
	}
	return v, asError(err)
}

// Connect registers the database under a name and proves it answers a
// trivial query. The name is scoot's own: lower-case letters, digits and
// underscores. The oracle_scanner extension must be loaded.
func Connect(ctx context.Context, db *duck.DB, name string, cfg Config) (*Database, error) {
	for _, r := range name {
		if !(r == '_' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9') {
			return nil, fmt.Errorf("%q is not a connection name", name)
		}
	}
	// Before any Oracle read: a NUMBER that declares no precision is read as
	// the type it lands as, not the extension's default, text.
	if _, err := db.ExecContext(ctx, "SET GLOBAL oracle_unconstrained_number = "+literal(definition.UnconstrainedNumber)); err != nil {
		return nil, asError(err)
	}
	_, err := db.ExecContext(ctx, fmt.Sprintf(
		"CREATE OR REPLACE SECRET %s (TYPE oracle, HOST %s, PORT %d, SERVICE_NAME %s, USER %s, PASSWORD %s)",
		name, literal(cfg.Host), cfg.Port, literal(cfg.ServiceName), literal(cfg.User), literal(cfg.Password)))
	if err != nil {
		// The statement holds the password; asError drops DuckDB's echo of
		// it.
		return nil, asError(err)
	}
	d := &Database{db: db, name: name}
	if _, err := d.Query(ctx, "SELECT 1 AS OK FROM DUAL"); err != nil {
		d.Close()
		return nil, err
	}
	return d, nil
}

// Close forgets the database's connection values. While a statement a
// cancelled caller went on without is still in flight, Close returns at once
// and the values are forgotten when the last one ends.
func (d *Database) Close() {
	d.mu.Lock()
	leaving := d.leaving
	d.leaving = nil
	d.mu.Unlock()
	var pending []<-chan struct{}
	for _, left := range leaving {
		select {
		case <-left:
		default:
			pending = append(pending, left)
		}
	}
	if len(pending) == 0 {
		d.forget()
		return
	}
	release := d.db.Hold()
	go func() {
		defer release()
		for _, left := range pending {
			<-left
		}
		d.forget()
	}()
}

func (d *Database) forget() {
	ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
	defer cancel()
	d.db.ExecContext(ctx, "DROP SECRET IF EXISTS "+d.name)
}

// cleanupTimeout bounds the statements that tidy up, which run whatever
// became of the caller's context.
const cleanupTimeout = 10 * time.Second

// Query runs a query in Oracle's own SQL and returns all its rows.
func (d *Database) Query(ctx context.Context, sql string) ([][]any, error) {
	return d.query(ctx, "*", sql)
}

// query runs a query in Oracle's own SQL and returns its rows as a DuckDB
// select list makes them.
func (d *Database) query(ctx context.Context, selectList, sql string) ([][]any, error) {
	duck.Trace(ctx, sql)
	return await(ctx, d, func() ([][]any, error) {
		rows, err := d.db.QueryContext(ctx, fmt.Sprintf("SELECT %s FROM oracle_query('%s', ?)", selectList, d.name), sql)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		cols, err := rows.Columns()
		if err != nil {
			return nil, err
		}
		out := [][]any{}
		for rows.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				return nil, err
			}
			out = append(out, vals)
		}
		return out, rows.Err()
	})
}

func literal(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
