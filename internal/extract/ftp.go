package extract

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/filesource"
	"github.com/druarnfield/scoot/internal/ftpsource"
	"github.com/druarnfield/scoot/internal/project"
)

// connectFTP reaches an ftp file source: it connects, turns TLS on, logs in
// and lists the root once, and fetches nothing. A failure says which of those
// failed.
func connectFTP(ctx context.Context, db *duck.DB, src *project.Source, lookup project.Lookup) (connected, error) {
	cfg, problems := src.FTP.ResolveAt(src.Path, lookup)
	if err := unresolved(problems); err != nil {
		return nil, err
	}
	config := ftpsource.Config{
		Host: cfg.Host, Port: cfg.Port, User: cfg.User, Password: cfg.Password, Root: cfg.Root, Encrypt: cfg.Encrypt,
		TrustServerCertificate: cfg.TrustServerCertificate, HostNameInCertificate: cfg.HostNameInCertificate,
		Certificate: cfg.Certificate, TLSMin: cfg.TLSMin,
	}
	driver, err := ftpsource.Connect(ctx, config)
	if err != nil {
		return nil, ftpFailure(ctx, err)
	}
	if err := driver.Check(ctx); err != nil {
		_ = driver.Close()
		return nil, ftpFailure(ctx, err)
	}
	out := &fileSource{
		db: db, driver: driver,
		// A new connection, once the one before was lost, lists no root.
		dial: func(ctx context.Context) (filesource.Driver, error) {
			again, err := ftpsource.Connect(ctx, config)
			if err != nil {
				return nil, ftpFailure(ctx, err)
			}
			return again, nil
		},
		address: Address{Kind: project.SourceFTP, Host: fmt.Sprintf("%s:%d", cfg.Host, cfg.Port), Root: cfg.Root},
	}
	var notes []string
	switch {
	case cfg.Encrypt == project.EncryptDisable:
		notes = append(notes, "encrypt: disable is in force, so the password and the data files are sent unencrypted")
	case cfg.TrustServerCertificate:
		notes = append(notes, "trust_server_certificate: true is in force, so the server's certificate was not checked")
	}
	if driver.OffersMLSD() {
		notes = append(notes, "the server offers MLSD")
	} else {
		out.ageUnknown = "the server does not offer MLSD, and its listing gives a file's time to the minute at best, in a time zone it does not state"
		notes = append(notes, "the server does not offer MLSD")
	}
	out.note = strings.Join(notes, "; ")
	return out, nil
}

// ftpFailure is a failure to connect with the step it is of, and marked where
// the server refused the login, which is then not asked again.
func ftpFailure(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	var failed *ftpsource.Error
	if !errors.As(err, &failed) {
		return err
	}
	err = fmt.Errorf("could not %s: %w", failed.Part, err)
	if failed.Refused {
		return &failure{name: ErrLoginRefused, err: err}
	}
	return err
}
