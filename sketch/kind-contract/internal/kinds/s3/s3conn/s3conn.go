// SKETCH for #527.
//
// Package s3conn is the connection of the s3 source kind: internal/s3source
// moved here whole (the driver, its Config and its tests), with connectS3
// from extract/s3.go beside it (#525, point 5). It is the only importer of
// the AWS SDK. Of scoot's own it imports filesource, its own description
// and the shared connected packages.
//
// In this sketch the driver is still imported from where it is today.
//
// A NAME TO MIND: this package imports both its description, package s3,
// and the SDK's service/s3. One of the two is renamed at the import. sftp
// (github.com/pkg/sftp) and ftp (github.com/jlaffaye/ftp) have the same
// clash.
package s3conn

import (
	"context"
	"errors"

	"github.com/druarnfield/scoot/internal/duck"
	driver "github.com/druarnfield/scoot/internal/s3source"
	"github.com/druarnfield/scoot/sketch/kind-contract/internal/filekind/fileconn"
	"github.com/druarnfield/scoot/sketch/kind-contract/internal/filesource"
	"github.com/druarnfield/scoot/sketch/kind-contract/internal/kinds/s3"
	"github.com/druarnfield/scoot/sketch/kind-contract/internal/sourcekind"
	"github.com/druarnfield/scoot/sketch/kind-contract/internal/sourcekind/connected"
)

// Connection is the line of extract's list.
var Connection = connected.Connection{Kind: s3.Kind, Connect: connect}

// connect reaches an s3 file source. It writes no read of its own: it hands
// its driver to the shared file source (#525, point 3). Beside
// extract/s3.go:19 it has lost the error wrapping (now fileconn.Dial) and
// the second copy of the connect call.
func connect(ctx context.Context, db *duck.DB, src connected.Declared, lookup sourcekind.Lookup, _ connected.ConnectOptions) (connected.Source, error) {
	cfg, problems := src.Declaration.(*s3.Source).ResolveAt(src.Path, lookup)
	if len(problems) > 0 {
		return nil, errors.New(problems[0].Message)
	}
	config := driver.Config{
		Bucket: cfg.Bucket, Root: cfg.Root, Region: cfg.Region, Endpoint: cfg.Endpoint, PathStyle: cfg.PathStyle,
		AccessKeyID: cfg.AccessKeyID, SecretAccessKey: cfg.SecretAccessKey, SessionToken: cfg.SessionToken,
		TrustServerCertificate: cfg.TrustServerCertificate, HostNameInCertificate: cfg.HostNameInCertificate,
		Certificate: cfg.Certificate, TLSMin: cfg.TLSMin,
	}
	first, again, err := fileconn.Dial(ctx, func(ctx context.Context) (filesource.Driver, error) {
		return driver.Connect(ctx, config)
	})
	if err != nil {
		return nil, err
	}
	reached := fileconn.Reached{
		DB: db, Kind: s3.Kind, Driver: first, Dial: again, Lookup: lookup,
		Address: connected.Address{Kind: s3.Kind.Name(), Host: host(cfg), Root: cfg.Root},
		// A store has no login: each request is signed with the key.
		Says: "reached the store with the access key and listed the root",
	}
	switch {
	case cfg.Unencrypted():
		reached.Note = "the endpoint is http://, so the connection is not encrypted"
	case cfg.TrustServerCertificate:
		reached.Note = "trust_server_certificate: true is in force, so the store's certificate was not checked"
	}
	return fileconn.New(reached)
}

// host: extract/s3.go:87 s3Host, unchanged. The value is recorded.
func host(s3.Resolved) string { panic("sketch") }
