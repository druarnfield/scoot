//go:build pristine

package main

import (
	"context"
	"database/sql"
	"errors"

	"github.com/druarnfield/scoot/internal/source"
)

// Built against go-ora as upstream has it, which has no raw sink.
type rawColumn struct{}

func oraRawPlan(source.OracleObject, []source.Column, []string) (string, string, []string, []kind, []rawColumn, error) {
	return "", "", nil, nil, nil, errors.New("this binary has the unchanged go-ora, which has no raw sink")
}

func (s *stream) startRaw(context.Context, *sql.Conn, string, []string, []kind, []rawColumn, mode) {}
