package oracle

import (
	"context"
	"database/sql/driver"

	"github.com/sijms/go-ora/v3/configurations"

	"github.com/druarnfield/scoot/internal/duck"
)

// ConnectFetching is Connect with another number of rows a fetch than
// prefetchRows, for the measurement of it alone: scoot has no such setting.
func ConnectFetching(ctx context.Context, db *duck.DB, cfg Config, rows int) (*Database, error) {
	return connectBy(ctx, db, cfg, func(ctx context.Context, c *configurations.ConnectionConfig) (driver.Conn, error) {
		c.PrefetchRows = rows
		return open(ctx, c)
	})
}
