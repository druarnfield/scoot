// Package fakesource is a file source in this process, for the faults no
// container can be made to show at an exact byte (ADR 0020; file sources
// spec #394, Testing Decisions): a connection cut part way through a file, a
// server that goes silent, a file that changes while it is fetched, a fetch
// that ends short of its size, a login that is refused.
//
// A Server holds files in memory. Each Connect is a connection of its own,
// and a filesource.Driver that passes the shared suite of the kinds. Only
// tests import this package.
package fakesource

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/druarnfield/scoot/internal/filesource"
)

// ErrRefused is the error of a Connect whose login the server refuses.
var ErrRefused = errors.New("the fake server refused the login")

// ErrDown is the error of a Connect to a server that is down.
var ErrDown = errors.New("the fake server is down")

// What a fetch does once it has sent a fault's bytes.
const (
	// Whole sends the rest: no fault, but for what Do does.
	Whole = iota
	// Cut loses the connection, which every later call on it finds lost.
	Cut
	// Stall sends nothing more and does not return until the connection is
	// closed or, unless the server is Deaf, the context ends.
	Stall
	// EndOfFile returns an error whose cause is the end of a stream, as a
	// library does of a stream that ended early.
	EndOfFile
	// Short returns nil, as a driver that took the end of a stream for the
	// end of the file would.
	Short
	// Gone answers that the file is no longer there.
	Gone
)

// Fault is what one fetch of a file does in place of sending it whole.
type Fault struct {
	// After is how many bytes of the file are sent first.
	After int
	// Then is what happens next: Cut, Stall, EndOfFile, Short, Gone or
	// Whole.
	Then int
	// Do, when set, is called once those bytes are sent, before Then: it
	// may change the server's files.
	Do func()
}

type file struct {
	content  []byte
	modified time.Time
}

// Server is the fake source: its files, and what goes wrong.
type Server struct {
	mu          sync.Mutex
	files       map[string]file
	faults      map[string][]Fault
	connections int
	fetches     map[string]int
	refuses     bool
	down        int
	deaf        bool
	open        []*connection
}

// New is a server with no file.
func New() *Server {
	return &Server{files: map[string]file{}, faults: map[string][]Fault{}, fetches: map[string]int{}}
}

// Put writes a file whole, by its name under the root.
func (s *Server) Put(name string, content []byte, modified time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.files[name] = file{content: slices.Clone(content), modified: modified}
}

// Remove deletes a file.
func (s *Server) Remove(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.files, name)
}

// Fail has the next fetches of a file go wrong, one fault each, in order.
// The fetches after them are whole.
func (s *Server) Fail(name string, faults ...Fault) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.faults[name] = append(s.faults[name], faults...)
}

// RefuseLogins has every Connect from now on fail with ErrRefused.
func (s *Server) RefuseLogins() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refuses = true
}

// Down has the next n Connects fail with ErrDown.
func (s *Server) Down(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.down = n
}

// Deaf has a stalled fetch ignore its context, as a library that takes none
// does: only closing the connection ends it.
func (s *Server) Deaf() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deaf = true
}

// Drop loses every connection that is open: the next call on each finds it
// lost.
func (s *Server) Drop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.open {
		c.lost = true
	}
}

// Connections is how many times the server was connected to, the refused
// and the failed among them.
func (s *Server) Connections() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.connections
}

// Fetches is how many fetches of a file were begun.
func (s *Server) Fetches(name string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.fetches[name]
}

// Open is how many connections are open: made and not closed.
func (s *Server) Open() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	open := 0
	for _, c := range s.open {
		select {
		case <-c.closed:
		default:
			open++
		}
	}
	return open
}

// Connect is a new connection to the server.
func (s *Server) Connect(ctx context.Context) (filesource.Driver, error) {
	if ctx.Err() != nil {
		return nil, context.Cause(ctx)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.connections++
	switch {
	case s.refuses:
		return nil, ErrRefused
	case s.down > 0:
		s.down--
		return nil, ErrDown
	}
	c := &connection{server: s, closed: make(chan struct{})}
	s.open = append(s.open, c)
	return c, nil
}

// connection is one connection: a driver.
type connection struct {
	server *Server
	closed chan struct{}
	once   sync.Once
	lost   bool // under the server's mu
}

var _ filesource.Driver = (*connection)(nil)

func (c *connection) Close() error {
	c.once.Do(func() { close(c.closed) })
	return nil
}

// usable is nil for a connection a call can be made on.
func (c *connection) usable(ctx context.Context) error {
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	select {
	case <-c.closed:
		return filesource.Lost(errors.New("the connection to the fake server is closed"))
	default:
	}
	c.server.mu.Lock()
	defer c.server.mu.Unlock()
	if c.lost {
		return filesource.Lost(errors.New("the connection to the fake server was lost"))
	}
	return nil
}

func (c *connection) Check(ctx context.Context) error { return c.usable(ctx) }

func (c *connection) List(ctx context.Context, prefix string, deep bool) ([]filesource.File, error) {
	if err := c.usable(ctx); err != nil {
		return nil, err
	}
	c.server.mu.Lock()
	defer c.server.mu.Unlock()
	folder := prefix[:strings.LastIndex(prefix, "/")+1]
	var out []filesource.File
	for name, f := range c.server.files {
		if !strings.HasPrefix(name, prefix) || !deep && strings.Contains(name[len(folder):], "/") {
			continue
		}
		out = append(out, filesource.File{Name: name, Size: int64(len(f.content)), Modified: f.modified})
	}
	slices.SortFunc(out, func(a, b filesource.File) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

func (c *connection) Fetch(ctx context.Context, name string, into io.Writer) error {
	if err := c.usable(ctx); err != nil {
		return err
	}
	s := c.server
	s.mu.Lock()
	f, found := s.files[name]
	s.fetches[name]++
	fault := Fault{After: len(f.content)}
	if waiting := s.faults[name]; len(waiting) > 0 {
		fault, s.faults[name] = waiting[0], waiting[1:]
	}
	deaf := s.deaf
	s.mu.Unlock()
	if !found {
		return fmt.Errorf("%s is no longer there", name)
	}
	// The file is sent as it was when the fetch began.
	send := min(fault.After, len(f.content))
	const piece = 32 << 10
	for at := 0; at < send; at += piece {
		if err := c.usable(ctx); err != nil {
			return err
		}
		if _, err := into.Write(f.content[at:min(at+piece, send)]); err != nil {
			return err
		}
	}
	if fault.Do != nil {
		fault.Do()
	}
	switch fault.Then {
	case Cut:
		s.mu.Lock()
		c.lost = true
		s.mu.Unlock()
		return filesource.Lost(fmt.Errorf("%s could not be fetched: the connection to the fake server was lost", name))
	case Stall:
		done := ctx.Done()
		if deaf {
			done = nil
		}
		select {
		case <-c.closed:
			return filesource.Lost(fmt.Errorf("%s could not be fetched: the connection to the fake server is closed", name))
		case <-done:
			return context.Cause(ctx)
		}
	case EndOfFile:
		return fmt.Errorf("%s could not be fetched: %w", name, io.ErrUnexpectedEOF)
	case Short:
		return nil
	case Gone:
		return fmt.Errorf("%s is no longer there", name)
	}
	if _, err := into.Write(f.content[send:]); err != nil {
		return err
	}
	return nil
}
