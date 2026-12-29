package extract

import (
	"context"
	"errors"
	"fmt"
	"net/url"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/filesource"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/s3source"
)

// connectS3 reaches an s3 file source: it lists the root once, with the
// source's own keys, and fetches nothing. A failure says which step failed:
// reaching the store, its certificate, the access key, the region or the
// bucket.
func connectS3(ctx context.Context, db *duck.DB, src *project.Source, lookup project.Lookup) (connected, error) {
	cfg, problems := src.S3.ResolveAt(src.Path, lookup)
	if err := unresolved(problems); err != nil {
		return nil, err
	}
	config := s3source.Config{
		Bucket: cfg.Bucket, Root: cfg.Root, Region: cfg.Region, Endpoint: cfg.Endpoint, PathStyle: cfg.PathStyle,
		AccessKeyID: cfg.AccessKeyID, SecretAccessKey: cfg.SecretAccessKey, SessionToken: cfg.SessionToken,
		TrustServerCertificate: cfg.TrustServerCertificate, HostNameInCertificate: cfg.HostNameInCertificate,
		Certificate: cfg.Certificate, TLSMin: cfg.TLSMin,
	}
	// The first driver lists the root. Each new one, which a fetch asks for
	// once its connection was lost, does not.
	driver, err := s3source.Connect(ctx, config)
	if err == nil {
		if err = driver.Check(ctx); err != nil {
			_ = driver.Close()
		}
	}
	if err != nil {
		return nil, s3Unreached(ctx, err)
	}
	out := &fileSource{
		db: db, driver: driver,
		dial: func(ctx context.Context) (filesource.Driver, error) {
			again, err := s3source.Connect(ctx, config)
			if err != nil {
				return nil, s3Unreached(ctx, err)
			}
			return again, nil
		},
		address: Address{Kind: project.SourceS3, Host: s3Host(cfg), Root: cfg.Root},
	}
	switch {
	case cfg.Unencrypted():
		out.note = "the endpoint is http://, so the connection is not encrypted"
	case cfg.TrustServerCertificate:
		out.note = "trust_server_certificate: true is in force, so the store's certificate was not checked"
	}
	return out, nil
}

// s3Unreached words why an s3 source was not reached, by the step that
// failed. A key the store refuses would be refused again, so it is the
// failure of a refused login, which is asked once in a run.
func s3Unreached(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	var failed *s3source.Error
	if !errors.As(err, &failed) {
		return err
	}
	err = fmt.Errorf("could not %s: %w", failed.Part, err)
	if failed.Refused {
		return &failure{name: ErrLoginRefused, err: err}
	}
	return err
}

// s3Host is what an s3 source records as its host: the bucket and where it
// is, as an address and no sentence, for the value is compared for ever.
// In S3 itself it is s3://BUCKET, and at a store of another address
// HOST:PORT/BUCKET. A source that moves to another bucket or another store
// has moved; one that goes from http:// to https:// at the same host, or to
// another region's name for the same S3 bucket, has not: a bucket's name is
// one bucket in all of S3.
func s3Host(cfg project.ResolvedS3Source) string {
	if cfg.Endpoint == "" {
		return "s3://" + cfg.Bucket
	}
	at, err := url.Parse(cfg.Endpoint)
	if err != nil || at.Host == "" {
		return cfg.Endpoint + "/" + cfg.Bucket
	}
	return at.Host + "/" + cfg.Bucket
}
