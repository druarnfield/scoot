package extract

import (
	"context"
	"errors"
	"fmt"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/sftpsource"
)

// connectSFTP reaches an sftp file source: it connects, logs in and lists
// the root once, and fetches nothing. A failure says which of those failed.
func connectSFTP(ctx context.Context, db *duck.DB, src *project.Source, lookup project.Lookup) (connected, error) {
	cfg, problems := src.SFTP.ResolveAt(src.Path, lookup)
	if err := unresolved(problems); err != nil {
		return nil, err
	}
	driver, err := sftpsource.Connect(ctx, sftpsource.Config{
		Host: cfg.Host, Port: cfg.Port, User: cfg.User, Root: cfg.Root,
		Password: cfg.Password, PrivateKey: cfg.PrivateKey, Passphrase: cfg.PrivateKeyPassphrase,
		HostKeys: cfg.HostKeys, KnownHosts: cfg.KnownHosts, TrustHostKey: cfg.TrustHostKey,
	})
	if err == nil {
		if err = driver.Check(ctx); err != nil {
			_ = driver.Close()
		}
	}
	var failed *sftpsource.Error
	switch {
	case err == nil:
	case ctx.Err() != nil:
		return nil, context.Cause(ctx)
	case errors.As(err, &failed):
		err = fmt.Errorf("could not %s: %w", failed.Part, err)
		if failed.Refused {
			return nil, &failure{name: ErrLoginRefused, err: err}
		}
		return nil, err
	default:
		return nil, err
	}
	out := &fileSource{
		db: db, driver: driver,
		address: Address{Kind: project.SourceSFTP, Host: fmt.Sprintf("%s:%d", cfg.Host, cfg.Port), Root: cfg.Root},
	}
	if cfg.TrustHostKey {
		out.note = "trust_host_key: true is in force, so the server's host key was not checked"
	}
	return out, nil
}
