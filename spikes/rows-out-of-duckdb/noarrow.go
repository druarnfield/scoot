//go:build !duckdb_arrow

package main

import (
	"context"
	"database/sql"
	"errors"
)

func readArrow(context.Context, *sql.Conn, string, bool) (sum, error) {
	return sum{}, errors.New("built without -tags duckdb_arrow")
}

func printArrowTypes(context.Context, *sql.DB) {}
