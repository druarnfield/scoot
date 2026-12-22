//go:build !rawsink

package main

import (
	"context"
	"database/sql"
)

// A build against a go-mssqldb without the raw sink (change 5) has no raw
// read.
const hasRawSink = false

func (s *stream) startRaw(context.Context, *sql.Conn, string, []string, mode) {}
