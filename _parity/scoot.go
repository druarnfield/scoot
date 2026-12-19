package main

import (
	"context"
	"time"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/ssas"
)

// timeLimit is the most time one statement is given on either side.
const timeLimit = 2 * time.Hour

// scootRead is what scoot read of one query: the table "rows" of a DuckDB of
// its own, its columns under the server's names.
type scootRead struct {
	*duck.DB
	columns []source.Column
	rows    int64
	// bytes is the size of the server's answers, unsealed.
	bytes int64
	took  time.Duration
}

// readScoot reads the query as a pipeline run's extract stage does. The time
// is from before the connection is opened, as the fork's is, to the last row
// in the table.
func readScoot(ctx context.Context, dir string, q query) (_ *scootRead, err error) {
	db, err := duck.Open(ctx, duck.Options{TempDir: dir})
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			_ = db.Close()
		}
	}()
	var received int64
	cfg := q.server.config()
	cfg.Trace = func(ev ssas.TraceEvent) {
		if !ev.Sent {
			received += int64(len(ev.Bytes))
		}
	}
	start := time.Now()
	conn, err := ssas.Open(ctx, cfg)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	st, err := conn.Query(ctx, q.statement, timeLimit)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(st.Columns()))
	readings := make([]ssas.Reading, len(names))
	for i, c := range st.Columns() {
		names[i], readings[i] = c.Name, q.readings[c.Name]
	}
	rows, err := st.Stage(ctx, db, "rows", ssas.Staging{Names: names, Readings: readings})
	if err != nil {
		return nil, err
	}
	return &scootRead{DB: db, columns: st.Columns(), rows: rows, bytes: received, took: time.Since(start)}, nil
}
