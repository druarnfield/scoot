//go:build !duckdb_arrow

package main

import (
	"context"
	"errors"

	"github.com/druarnfield/scoot/internal/duck"
)

const arrowBuilt = false

func stageArrow(context.Context, *duck.DB, *stream, string, string) (int64, error) {
	return 0, errors.New("built without the duckdb_arrow tag")
}
