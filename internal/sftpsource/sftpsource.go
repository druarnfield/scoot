// Package sftpsource is the driver of the file source kind sftp (file
// sources spec #394, sections 3 and 13; ADR 0028): it connects to an SSH
// server, logs in with a password or with a private key's text, and lists
// and fetches the data files under a root over SFTP. It reads and never
// writes.
//
// It is the only package that imports the SFTP and SSH libraries, and it
// imports neither DuckDB nor anything of scoot's but the driver interface.
package sftpsource

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"

	"github.com/druarnfield/scoot/internal/filesource"
)

// Config is an sftp source with every value read.
type Config struct {
	Host string
	Port int
	User string
	// Root is the folder on the server every name is under.
	Root string
	// Exactly one login: Password, or PrivateKey, the key's text, with the
	// Passphrase it is encrypted under when it is.
	Password   string
	PrivateKey string
	Passphrase string
	// Exactly one way to check the server's host key: HostKeys, each a public
	// key as ssh-keyscan prints it; KnownHosts, the path of an OpenSSH
	// known_hosts file; or TrustHostKey, which checks nothing.
	HostKeys     []string
	KnownHosts   string
	TrustHostKey bool
}

// The limits no setting changes (ADR 0028, ADR 0020). They are variables so
// that a test can wait less.
var (
	// connectWithin is how long reaching the host, logging in and listing
	// the root may take together.
	connectWithin = 30 * time.Second
	// silence is how long the server may send nothing while it is asked for
	// something, before the connection is taken for lost.
	silence = time.Minute
	// closeWithin is how long the goodbye of a close may take, before the
	// connection is cut without one.
	closeWithin = 2 * time.Second
)

// Part is the part of connecting that a failure is of.
type Part string

const (
	// PartReach is reaching the host: its name, its port, the first bytes.
	PartReach Part = "reach the host"
	// PartHostKey is the check of the server's host key.
	PartHostKey Part = "check the host key"
	// PartLogin is the login, the reading of the private key included.
	PartLogin Part = "log in"
	// PartRoot is the listing of the root.
	PartRoot Part = "list the root"
)

// Error is why a source could not be connected to, and at which step.
type Error struct {
	Part Part
	// Refused says the server answered the login with a no: asking again
	// would be another bad login.
	Refused bool
	text    string
	err     error
}

func (e *Error) Error() string { return e.text }
func (e *Error) Unwrap() error { return e.err }

func failed(part Part, err error, format string, args ...any) *Error {
	return &Error{Part: part, text: fmt.Sprintf(format, args...), err: err}
}

// Driver is one connection to an sftp source. Its calls may be made one at a
// time; Close may be called beside any of them.
type Driver struct {
	cfg    Config
	conn   *watched
	ssh    *ssh.Client
	client *sftp.Client
	closed sync.Once
}

var _ filesource.Driver = (*Driver)(nil)

// Connect reaches the host, checks its host key and logs in. It lists
// nothing: Check does. The error is an *Error, or the context's cause.
func Connect(ctx context.Context, cfg Config) (*Driver, error) {
	auth, err := cfg.login()
	if err != nil {
		return nil, err
	}
	check, err := cfg.hostKeyCheck()
	if err != nil {
		return nil, err
	}
	address := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	ctx, done := context.WithTimeoutCause(ctx, connectWithin, fmt.Errorf("%s did not answer within %s", address, connectWithin))
	defer done()
	raw, err := (&net.Dialer{}).DialContext(ctx, "tcp", address)
	if err != nil {
		if ctx.Err() != nil {
			err = context.Cause(ctx)
		}
		if errors.Is(err, context.Canceled) {
			return nil, err
		}
		return nil, failed(PartReach, err, "could not reach %s: %s", address, dialReason(err))
	}
	conn := &watched{Conn: raw}
	// The libraries take no context: an ended one cuts the connection under
	// them.
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	clientConn, channels, requests, err := ssh.NewClientConn(conn, address, &ssh.ClientConfig{
		User: cfg.User, Auth: []ssh.AuthMethod{auth},
		HostKeyCallback: check.callback, HostKeyAlgorithms: check.algorithms,
	})
	if err != nil {
		_ = conn.Close()
		if cause := context.Cause(ctx); cause != nil {
			if errors.Is(cause, context.Canceled) {
				return nil, cause
			}
			return nil, failed(check.part(), cause, "%s, while scoot was to %s", cause, check.part())
		}
		return nil, cfg.handshakeFailure(address, check, err)
	}
	client := ssh.NewClient(clientConn, channels, requests)
	files, err := sftp.NewClient(client)
	if err != nil {
		_ = conn.Close()
		if cause := context.Cause(ctx); cause != nil {
			return nil, cause
		}
		return nil, failed(PartLogin, err, "%s logged in as %s, and the server gave it no SFTP session: %s", address, cfg.User, lost(err))
	}
	if !stop() {
		// The context ended as the last answer came.
		_ = conn.Close()
		return nil, context.Cause(ctx)
	}
	return &Driver{cfg: cfg, conn: conn, ssh: client, client: files}, nil
}

// dialReason is why a host could not be reached, without the address the
// message has already.
func dialReason(err error) string {
	var op *net.OpError
	if errors.As(err, &op) && op.Err != nil {
		var dns *net.DNSError
		if errors.As(op.Err, &dns) {
			return "the name " + dns.Name + " could not be looked up: " + dns.Err
		}
		return op.Err.Error()
	}
	return err.Error()
}

// handshakeFailure words a handshake the server or scoot ended, by how far
// it had come.
func (c Config) handshakeFailure(address string, check *hostKeyCheck, err error) *Error {
	var noCommon *ssh.AlgorithmNegotiationError
	switch {
	case check.refused != nil:
		return check.refused
	case !check.asked && errors.As(err, &noCommon) && check.algorithms != nil:
		return failed(PartHostKey, err, "%s has no host key of a type scoot was given a key of: scoot asked for %s, and the server offers %s",
			address, strings.Join(check.algorithms, ", "), strings.Join(noCommon.SupportedAlgorithms, ", "))
	case !check.asked:
		return failed(PartReach, err, "%s answered, and not as an SSH server scoot can talk to: %s", address, lost(err))
	case strings.Contains(err.Error(), "unable to authenticate"):
		out := failed(PartLogin, err, "%s refused the login of %s with %s", address, c.User, c.loginWith())
		out.Refused = true
		return out
	}
	return failed(PartLogin, err, "the login of %s at %s did not finish: %s", c.User, address, lost(err))
}

// lost is a library's error without its own prefix.
func lost(err error) string {
	return strings.TrimPrefix(strings.TrimPrefix(err.Error(), "ssh: handshake failed: "), "ssh: ")
}

// during runs one request, or several, under the two things that end a wait
// on the server: the context, and a minute in which it sent nothing. Either
// cuts the connection, which is the only way the libraries stop.
func (d *Driver) during(ctx context.Context, do func() error) error {
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	stop := context.AfterFunc(ctx, d.cut)
	defer stop()
	watching := d.conn.watch(silence, d.cut)
	defer watching()
	err := do()
	switch {
	case ctx.Err() != nil:
		return context.Cause(ctx)
	case err != nil && d.conn.silent.Load():
		return filesource.Lost(&silentError{host: d.cfg.Host, limit: silence})
	}
	return err
}

// silentError is the error of a call that was given up because the server
// sent nothing for the limit.
type silentError struct {
	host  string
	limit time.Duration
}

func (e *silentError) Error() string {
	return fmt.Sprintf("%s sent nothing for %s, so the connection was taken for lost", e.host, e.limit)
}

// cut closes the socket with no goodbye.
func (d *Driver) cut() { _ = d.conn.Close() }

// Close says goodbye to the server and closes the connection; a server that
// does not take the goodbye within closeWithin is cut off.
func (d *Driver) Close() error {
	d.closed.Do(func() {
		_ = d.conn.SetDeadline(time.Now().Add(closeWithin))
		_ = d.client.Close()
		_ = d.ssh.Close()
		_ = d.conn.Close()
	})
	return nil
}

// at is a name under the root as the server knows it.
func (d *Driver) at(name string) string { return path.Join(d.cfg.Root, name) }

// Check lists the root once.
func (d *Driver) Check(ctx context.Context) error {
	err := d.during(ctx, func() error {
		_, err := d.read(ctx, "")
		return err
	})
	var known *Error
	if err == nil || errors.As(err, &known) || ctx.Err() != nil {
		return err
	}
	return failed(PartRoot, err, "%s", err)
}

// read lists one folder, by its name under the root. A folder under the root
// that is not there, or is a file, is filesource.ErrNoFolder, which only the
// folder a listing begins at fails for; the root has to be there.
func (d *Driver) read(ctx context.Context, folder string) ([]os.FileInfo, error) {
	called := "the folder " + folder
	if folder == "" {
		called = "the root " + d.cfg.Root
	}
	entries, err := d.client.ReadDirContext(ctx, d.at(folder))
	if err == nil {
		return entries, nil
	}
	// A server answers a file where a folder was asked for as it likes, as
	// one that is not there or with no code at all.
	if info, statErr := d.client.Stat(d.at(folder)); statErr == nil && !info.IsDir() {
		if folder == "" {
			return nil, failed(PartRoot, err, "%s is not a folder", called)
		}
		return nil, d.noFolder(folder)
	}
	switch {
	case errors.Is(err, fs.ErrNotExist) && folder != "":
		return nil, d.noFolder(folder)
	case errors.Is(err, fs.ErrNotExist):
		return nil, failed(PartRoot, err, "%s does not exist on %s", called, d.cfg.Host)
	case errors.Is(err, fs.ErrPermission):
		return nil, failed(PartRoot, err, "%s cannot be listed: %s may not read it", called, d.cfg.User)
	}
	return nil, d.failure(called+" cannot be listed", err)
}

// failure is a failure of a request in words. A connection that was lost is
// said to be that, whatever the library wraps it in, and is marked as one
// (filesource.ErrLost): the call may be made again on a new connection. The
// library's own error is not in the chain: the end of a stream is under it,
// and nothing above is to meet that.
func (d *Driver) failure(what string, err error) error {
	var network net.Error
	if errors.Is(err, sftp.ErrSSHFxConnectionLost) || errors.Is(err, net.ErrClosed) || errors.As(err, &network) {
		return filesource.Lost(fmt.Errorf("%s: the connection to %s was lost", what, d.cfg.Host))
	}
	return fmt.Errorf("%s: %s", what, err)
}

// List lists the files of the prefix's folder, and with deep of every folder
// below it. A link to a file is listed as the file it leads to. A link to a
// folder is not followed: what it holds is listed where it is.
// noFolder is the failure of a folder under the root that is not there.
func (d *Driver) noFolder(folder string) error {
	return filesource.NoFolder(folder, "under the root "+d.cfg.Root+" on "+d.cfg.Host)
}

func (d *Driver) List(ctx context.Context, prefix string, deep bool) ([]filesource.File, error) {
	folder := path.Dir(prefix + "x") // the folder part: "" lists the root
	if folder == "." {
		folder = ""
	}
	var out []filesource.File
	err := d.during(ctx, func() error { return d.list(ctx, folder, prefix, deep, &out) })
	if err != nil {
		return nil, err
	}
	slices.SortFunc(out, func(a, b filesource.File) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

func (d *Driver) list(ctx context.Context, folder, prefix string, deep bool, out *[]filesource.File) error {
	entries, err := d.read(ctx, folder)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := path.Join(folder, entry.Name())
		info := entry
		if entry.Mode()&fs.ModeSymlink != 0 {
			if !strings.HasPrefix(name, prefix) {
				continue
			}
			info, err = d.client.Stat(d.at(name))
			switch {
			case errors.Is(err, fs.ErrNotExist):
				continue // a link that leads nowhere is not a file
			case err != nil:
				return d.failure(name+" cannot be read", err)
			case info.IsDir():
				continue
			}
		}
		switch {
		case info.IsDir():
			// A folder is on the way to the prefix, or under it.
			if deep && (strings.HasPrefix(name+"/", prefix) || strings.HasPrefix(prefix, name+"/")) {
				// One that went since it was listed holds nothing.
				if err := d.list(ctx, name, prefix, deep, out); err != nil && !errors.Is(err, filesource.ErrNoFolder) {
					return err
				}
			}
		case info.Mode().IsRegular() && strings.HasPrefix(name, prefix):
			*out = append(*out, filesource.File{Name: name, Size: info.Size(), Modified: info.ModTime().UTC()})
		}
	}
	return nil
}

// Fetch writes one file's bytes to into. A connection lost on the way is an
// error, though the library wraps the end of a stream in it: only a nil
// error is a whole file.
func (d *Driver) Fetch(ctx context.Context, name string, into io.Writer) error {
	err := d.fetch(ctx, name, into)
	var silent *silentError
	if errors.As(err, &silent) {
		return filesource.Lost(fmt.Errorf("%s could not be fetched: %w", name, silent))
	}
	return err
}

func (d *Driver) fetch(ctx context.Context, name string, into io.Writer) error {
	return d.during(ctx, func() error {
		file, err := d.client.Open(d.at(name))
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return fmt.Errorf("%s is no longer there", name)
		case errors.Is(err, fs.ErrPermission):
			return fmt.Errorf("%s could not be opened: %s may not read it", name, d.cfg.User)
		case err != nil:
			return d.failure(name+" could not be opened", err)
		}
		_, err = file.WriteTo(into)
		// The handle goes with the connection if this fails.
		_ = file.Close()
		if err != nil {
			return d.failure(name+" could not be fetched", err)
		}
		return nil
	})
}

// watched is the connection's socket, which knows when the server last sent
// a byte.
type watched struct {
	net.Conn
	last   atomic.Int64
	silent atomic.Bool
}

func (w *watched) Read(p []byte) (int, error) {
	n, err := w.Conn.Read(p)
	if n > 0 {
		w.last.Store(time.Now().UnixNano())
	}
	return n, err
}

// watch calls cut once the server has sent nothing for the limit, until it
// is stopped.
func (w *watched) watch(limit time.Duration, cut func()) (stop func()) {
	w.last.Store(time.Now().UnixNano())
	done := make(chan struct{})
	go func() {
		tick := time.NewTicker(max(limit/8, time.Millisecond))
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case <-tick.C:
				if time.Since(time.Unix(0, w.last.Load())) > limit {
					w.silent.Store(true)
					cut()
					return
				}
			}
		}
	}()
	return func() { close(done) }
}
