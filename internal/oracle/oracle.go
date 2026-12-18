package oracle

import (
	"context"
	"fmt"
	"strings"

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
	_, err := db.ExecContext(ctx, fmt.Sprintf(
		"CREATE OR REPLACE SECRET %s (TYPE oracle, HOST %s, PORT %d, SERVICE_NAME %s, USER %s, PASSWORD %s)",
		name, literal(cfg.Host), cfg.Port, literal(cfg.ServiceName), literal(cfg.User), literal(cfg.Password)))
	if err != nil {
		return nil, err
	}
	d := &Database{db: db, name: name}
	if _, err := d.Query(ctx, "SELECT 1 AS OK FROM DUAL"); err != nil {
		return nil, err
	}
	return d, nil
}

// Query runs a query in Oracle's own SQL and returns all its rows.
func (d *Database) Query(ctx context.Context, sql string) ([][]any, error) {
	rows, err := d.db.QueryContext(ctx, fmt.Sprintf("SELECT * FROM oracle_query('%s', ?)", d.name), sql)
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
}

func literal(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
