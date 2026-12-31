// SKETCH for #527.
//
// Package oracleconn is the connection of the oracle source kind:
// internal/oracle moved here whole (30 files: the driver over go-ora, its
// decoders and their tests), with connectOracle from extract/oracle.go. It
// stays the only importer of go-ora.
//
// In this sketch the driver is still imported from where it is today, and
// the build proves one thing: *oracle.Database meets connected.Catalogued
// as exported, with no change.
//
// The driver's own Config is today a copy of project.ResolvedOracleSource,
// field for field, joined by a type conversion. Once the driver sits beside
// its description the two can be one struct. That is a simplification the
// refactor allows, not one it needs.
package oracleconn

import (
	"context"
	"errors"

	"github.com/druarnfield/scoot/internal/duck"
	driver "github.com/druarnfield/scoot/internal/oracle"
	"github.com/druarnfield/scoot/sketch/kind-contract/internal/kinds/oracle"
	"github.com/druarnfield/scoot/sketch/kind-contract/internal/sourcekind"
	"github.com/druarnfield/scoot/sketch/kind-contract/internal/sourcekind/connected"
)

// Connection is the line of extract's list.
var Connection = connected.Connection{Kind: oracle.Kind, Connect: connect}

// connect is extract/oracle.go:18 with three names changed.
func connect(ctx context.Context, db *duck.DB, src connected.Declared, lookup sourcekind.Lookup, _ connected.ConnectOptions) (connected.Source, error) {
	cfg, problems := src.Declaration.(*oracle.Source).ResolveAt(src.Path, lookup)
	if len(problems) > 0 {
		return nil, errors.New(problems[0].Message)
	}
	database, err := driver.Connect(ctx, db, config(cfg))
	if driver.LoginRefused(err) {
		return nil, connected.Failure(connected.ErrLoginRefused, err)
	}
	if err != nil {
		return nil, err
	}
	return &connected.CataloguedSource[oracle.Object]{
		Driver: database,
		Parse:  oracle.ParseObject,
		Missing: func(err error) bool {
			var missing *driver.ErrNoSuchObject
			return errors.As(err, &missing)
		},
		Note: database.NotFullyEncrypted,
	}, nil
}

// config is driver.Config(cfg) today.
func config(oracle.Resolved) driver.Config { panic("sketch") }
