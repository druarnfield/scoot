package extract

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/druarnfield/scoot/internal/fetched"
	"github.com/druarnfield/scoot/internal/filesource"
	"github.com/druarnfield/scoot/internal/numtext"
)

// The fetched copies of a source query's data files (ADR 0020; file sources
// spec #394, section 13). A data file that is not on this machine is fetched
// whole, and the format reader reads the copy. The copies are in a folder of
// the query's own under the directory DuckDB spills to, which only scoot's
// account can read, and are deleted when the extract table is filled, when
// the extract fails or is cancelled, and when the query or its connection is
// closed. A process that is killed deletes nothing: its folder holds a lock
// that goes with the process, and the next fetch of any process removes the
// folders nobody holds.
//
// Everything here is above the driver interface, so every kind whose files
// are fetched has it: the check of the disk, the attempts at a file, the
// limit on a silent source, the count of the bytes against the listing, and
// the second listing.

// The numbers no setting changes (ADR 0020). silence and freeSpace are
// variables so that a test can wait less, and say how full the disk is.
const (
	// fetchAttempts is how many attempts are made at one data file whose
	// connection is lost, each on a new connection and from its first byte.
	fetchAttempts = 3
)

var (
	// silence is how long no byte of a fetch may arrive before its
	// connection is taken for lost.
	silence = time.Minute
	// freeSpace is the space left under the directory of the fetched copies.
	freeSpace = fetched.Free
)

// fetchedCopies is that folder and what is in it.
type fetchedCopies struct {
	// folder is the folder, which this process holds the lock of; nil until
	// the first fetch, and after remove.
	folder *fetched.Folder
	// byName is each copy by its data file's name under the root: the
	// copies of files that were fetched whole and were the same in a listing
	// after it.
	byName map[string]fetchedCopy
	// made is how many copies were begun, which numbers the next.
	made int
	// under is the directory the folder is in, as DuckDB names it.
	under string
}

// fetchedCopy is one data file's copy: where it is, and the file's hash,
// taken as its bytes arrived, under the listing it was fetched by.
type fetchedCopy struct {
	path   string
	hashed HashedFile
	// took is how long its fetch took.
	took time.Duration
}

// remove deletes the folder and every copy in it, and gives up its lock.
func (c *fetchedCopies) remove() {
	if c.folder != nil {
		// Best effort: what is left is removed by the next process that
		// fetches.
		c.folder.Remove()
	}
	c.folder, c.byName, c.made, c.under = nil, nil, 0, ""
}

// dir is the folder, made at the first call. Its mode keeps every other
// account out, and so does each copy's. Before it is made, the folders that
// processes which have ended left in the same directory are removed.
func (c *fetchedCopies) dir(ctx context.Context, s *fileSource) (string, error) {
	if c.folder != nil {
		return c.folder.Path(), nil
	}
	under, err := s.db.TempDir(ctx)
	if err != nil {
		return "", fmt.Errorf("the directory for fetched copies could not be read: %w", err)
	}
	if err := os.MkdirAll(under, 0o755); err != nil {
		return "", fmt.Errorf("the directory for fetched copies, %s, could not be made: %w", under, pathless(err))
	}
	fetched.Sweep(under)
	folder, err := fetched.NewFolder(under)
	if err != nil {
		return "", fmt.Errorf("a folder for fetched copies could not be made in %s: %w", under, pathless(err))
	}
	c.folder, c.byName, c.under = folder, map[string]fetchedCopy{}, under
	return folder.Path(), nil
}

// pathless is an error of the file system without the path it repeats.
func pathless(err error) error {
	var in *os.PathError
	if errors.As(err, &in) {
		return in.Err
	}
	return err
}

// copyName is the name of a data file's copy in the folder: its place among
// the copies, and then the file's own last name, which keeps the ending a
// reader looks at, with only the characters every file system takes.
func copyName(place int, name string) string {
	plain := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_':
			return r
		}
		return '_'
	}, path.Base(name))
	return fmt.Sprintf("%06d-%s", place, plain)
}

// copyOf is a data file's fetched copy, fetched now unless it has been.
func (l *listedFiles) copyOf(ctx context.Context, f ListedFile) (fetchedCopy, error) {
	if err := l.fetchThese(ctx, []ListedFile{f}); err != nil {
		return fetchedCopy{}, err
	}
	return l.source.copies.byName[f.Name], nil
}

// fetchThese fetches the data files given that have no copy yet, whole, and
// keeps the copies only if every one of them is, in a listing made after the
// last was fetched, as the listing it was fetched under had it (ADR 0020).
// Before the first byte it adds up their listed sizes and fails if the disk
// has less room.
func (l *listedFiles) fetchThese(ctx context.Context, files []ListedFile) error {
	copies := &l.source.copies
	var missing []ListedFile
	var need int64
	for _, f := range files {
		if _, have := copies.byName[f.Name]; !have {
			missing, need = append(missing, f), need+f.Size
		}
	}
	if len(missing) == 0 {
		return nil
	}
	dir, err := copies.dir(ctx, l.source)
	if err != nil {
		return err
	}
	// A disk whose free space cannot be read is not held to be full: a
	// fetch that runs out of it says so.
	if free, err := freeSpace(dir); err == nil && need > 0 && uint64(need) > free {
		return fmt.Errorf("the disk has too little room for the fetched copies: the %s to fetch %s, and %s has %s free; nothing was fetched: free that much under SCOOT_TEMP_DIR, or point it at a larger disk",
			numtext.Count(int64(len(missing)), "data file"), takes(len(missing), need), copies.under, numtext.Count(clamp(free), "byte"))
	}
	var got []fetchedCopy
	fail := func(err error) error {
		for _, copied := range got {
			_ = os.Remove(copied.path)
		}
		return err
	}
	for _, f := range missing {
		copied, err := l.fetchOne(ctx, dir, f)
		if err != nil {
			return fail(err)
		}
		got = append(got, copied)
	}
	if err := l.unchanged(ctx, missing); err != nil {
		return fail(err)
	}
	for _, copied := range got {
		copies.byName[copied.hashed.Name] = copied
	}
	return nil
}

// takes words the size of what is to be fetched.
func takes(files int, bytes int64) string {
	if files == 1 {
		return "takes " + numtext.Count(bytes, "byte")
	}
	return "take " + numtext.Count(bytes, "byte") + " together"
}

// clamp is a count of bytes as a signed number.
func clamp(n uint64) int64 {
	const most = 1<<63 - 1
	if n > most {
		return most
	}
	return int64(n)
}

// fetchOne fetches one data file to a new copy, with the attempts a lost
// connection is given. Its bytes go to the copy and through the hash at
// once. A fetch that fails leaves no copy. One that brought another count of
// bytes than the listing gave the file fails and is not tried again: the file
// changed or, where fewer arrived, its transfer may have been cut short with
// no word of it from the server.
func (l *listedFiles) fetchOne(ctx context.Context, dir string, f ListedFile) (fetchedCopy, error) {
	copies := &l.source.copies
	copies.made++
	at := filepath.Join(dir, copyName(copies.made, f.Name))
	started := time.Now()
	var sum string
	err := l.source.attempts(ctx, f.Name, l.progress.Retried, func(driver filesource.Driver) error {
		file, err := os.OpenFile(at, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return fmt.Errorf("the fetched copy of the data file %s could not be made: %w", f.Name, pathless(err))
		}
		hash := sha256.New()
		written := &writtenTo{to: file}
		arrived, err := fetchWhole(ctx, driver, filesource.File{Name: f.Name, Size: f.Size, Modified: f.Modified, ETag: f.ETag}, io.MultiWriter(written, hash))
		if closed := file.Close(); err == nil && closed != nil {
			written.err = closed
		}
		switch {
		case ctx.Err() != nil:
			err = context.Cause(ctx)
		case written.err != nil:
			// The disk's failure, whatever the driver made of it.
			err = fmt.Errorf("the data file %s could not be fetched: its copy could not be written to %s: %w", f.Name, dir, pathless(written.err))
		case err != nil:
			err = fmt.Errorf("the data file %w", err)
		case arrived < f.Size:
			// An FTP server without SIZE may call a cut transfer whole
			// (#456), and the count cannot tell that from a file that shrank.
			err = fmt.Errorf("the data file %s changed while it was fetched or its transfer was cut short: its listing gave it %s and %s arrived; nothing of it is loaded: run again, which cures both",
				f.Name, numtext.Count(f.Size, "byte"), numtext.Count(arrived, "byte"))
		case arrived > f.Size:
			err = fmt.Errorf("the data file %s changed while it was fetched: its listing gave it %s and %s arrived; nothing of it is loaded: run again once it is whole",
				f.Name, numtext.Count(f.Size, "byte"), numtext.Count(arrived, "byte"))
		}
		if err != nil {
			_ = os.Remove(at)
			return err
		}
		sum = hex.EncodeToString(hash.Sum(nil))
		return nil
	})
	if err != nil {
		return fetchedCopy{}, err
	}
	return fetchedCopy{path: at, took: time.Since(started), hashed: HashedFile{
		Name: f.Name, Size: f.Size, Modified: f.Modified, ETag: f.ETag, SHA256: sum,
	}}, nil
}

// attempts makes a call on the source's connection, and makes it again on a
// new connection when the one it was made on was lost: fetchAttempts times
// at most. file is the data file the call fetches, or empty. A failure of
// any other sort, a cancel and a login the source refuses end it at once: a
// refused login is asked once (ADR 0020). It leaves the source dead when the
// last attempt left it no connection that answers.
func (s *fileSource) attempts(ctx context.Context, file string, retried func(Retry), do func(filesource.Driver) error) error {
	for attempt := 1; ; attempt++ {
		err := s.reconnected(ctx, attempt > 1)
		if err == nil {
			err = do(s.driver)
		}
		// A cancel closes the connection under the call.
		s.dead = err != nil && (ctx.Err() != nil || errors.Is(err, filesource.ErrLost) || errors.Is(err, ErrLoginRefused))
		switch {
		case err == nil:
			return nil
		case ctx.Err() != nil:
			return context.Cause(ctx)
		case s.dial == nil || !errors.Is(err, filesource.ErrLost) || errors.Is(err, ErrLoginRefused):
			if attempt > 1 {
				return fmt.Errorf("after %d attempts: %w", attempt, err)
			}
			return err
		case attempt == fetchAttempts:
			return fmt.Errorf("after %d attempts: %w", attempt, err)
		}
		if retried != nil {
			retried(Retry{File: file, Attempt: attempt, Of: fetchAttempts, Err: err})
		}
	}
}

// reconnected gives the source a new connection in place of the one it has,
// when it is asked to. One that cannot be made is a lost connection too,
// unless the source refused the login.
func (s *fileSource) reconnected(ctx context.Context, anew bool) error {
	if !anew {
		return nil
	}
	_ = s.driver.Close()
	driver, err := s.dial(ctx)
	switch {
	case err == nil:
		s.driver = driver
		return nil
	case ctx.Err() != nil:
		return context.Cause(ctx)
	case errors.Is(err, ErrLoginRefused):
		return err
	}
	return filesource.Lost(fmt.Errorf("no new connection to the source could be made: %w", err))
}

// fetchWhole has a driver fetch one file and counts the bytes that arrive.
// Two things end a fetch from outside, and both by closing the connection
// under it, which is the one way every driver's library stops: the context,
// and a source that sends no byte for the limit, which is a lost connection.
func fetchWhole(ctx context.Context, driver filesource.Driver, listed filesource.File, into io.Writer) (int64, error) {
	name := listed.Name
	to := &arriving{to: into}
	to.last.Store(time.Now().UnixNano())
	stop := context.AfterFunc(ctx, func() { _ = driver.Close() })
	defer stop()
	limit := silence
	done := make(chan struct{})
	var silent atomic.Bool
	go func() {
		tick := time.NewTicker(max(limit/8, time.Millisecond))
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case <-tick.C:
				// A disk that is slow to take the bytes is not a silent
				// source.
				if !to.writing.Load() && time.Since(time.Unix(0, to.last.Load())) > limit {
					silent.Store(true)
					_ = driver.Close()
					return
				}
			}
		}
	}()
	var err error
	if asks, ok := driver.(filesource.ListedFetcher); ok {
		// The file as it was listed, where the source can be held to that.
		err = asks.FetchListed(ctx, listed, to)
	} else {
		err = driver.Fetch(ctx, name, to)
	}
	close(done)
	if err != nil && ctx.Err() == nil && silent.Load() {
		err = filesource.Lost(fmt.Errorf("%s could not be fetched: no byte of it arrived for %s, so the connection was taken for lost", name, limit))
	}
	return to.count.Load(), err
}

// arriving counts the bytes of a fetch as they arrive, and knows when the
// last came.
type arriving struct {
	to      io.Writer
	count   atomic.Int64
	last    atomic.Int64
	writing atomic.Bool
}

func (a *arriving) Write(p []byte) (int, error) {
	a.writing.Store(true)
	n, err := a.to.Write(p)
	a.count.Add(int64(n))
	a.last.Store(time.Now().UnixNano())
	a.writing.Store(false)
	return n, err
}

// unchanged is nil when each of the data files that were just fetched is, in
// a listing made now, as the listing it was fetched under had it: the same
// size, the same modified time and the same ETag. Otherwise it is the
// failure of a file that changed while it was fetched, which is not tried
// again. Size and time are compared between two listings only: no clock of
// this machine and no other answer of the source is set beside them.
func (l *listedFiles) unchanged(ctx context.Context, files []ListedFile) error {
	// One file is listed by its name. More are listed as the file set was.
	under, deep := files[0].Name, false
	if len(files) > 1 {
		under, deep = l.pattern.From()
	}
	var now []filesource.File
	err := l.source.attempts(ctx, "", l.progress.Retried, func(driver filesource.Driver) error {
		var err error
		now, err = driver.List(ctx, under, deep)
		return err
	})
	switch {
	case ctx.Err() != nil:
		return context.Cause(ctx)
	case err != nil:
		return fmt.Errorf("the data files could not be listed again once they were fetched, so nothing shows that they did not change meanwhile: %w", err)
	}
	after := make(map[string]filesource.File, len(now))
	for _, f := range now {
		after[f.Name] = f
	}
	const stamp = "2006-01-02 15:04:05.000000 UTC"
	for _, f := range files {
		is, listed := after[f.Name]
		switch {
		case !listed:
			return fmt.Errorf("the data file %s changed while it was fetched: it is no longer there; nothing of it is loaded", f.Name)
		case is.Size != f.Size || !is.Modified.Equal(f.Modified) || is.ETag != f.ETag:
			return fmt.Errorf("the data file %s changed while it was fetched: it was %s, modified at %s, before and %s, modified at %s, after; nothing of it is loaded: run again once it is whole",
				f.Name, numtext.Count(f.Size, "byte"), f.Modified.UTC().Format(stamp), numtext.Count(is.Size, "byte"), is.Modified.UTC().Format(stamp))
		}
	}
	return nil
}

// writtenTo keeps the first error of writing a copy, so that a full disk is
// told apart from a failed fetch.
type writtenTo struct {
	to  io.Writer
	err error
}

func (w *writtenTo) Write(p []byte) (int, error) {
	n, err := w.to.Write(p)
	if err != nil && w.err == nil {
		w.err = err
	}
	return n, err
}

// fetch fetches the whole of a file set before any of it is read, so that a
// lost connection fails before a row is read (ADR 0020). A file that was
// fetched while the file set was decided, for its hash or for its footer, is
// not fetched again: its copy is read, and what is told of the fetch counts
// it and the time it took then. A local source's files are read where they
// are, and nothing is fetched or told.
func (l *listedFiles) fetch(ctx context.Context, set []ListedFile) error {
	if l.source.local != nil {
		return nil
	}
	if err := l.fetchThese(ctx, set); err != nil {
		return err
	}
	var fetched Fetched
	for _, f := range set {
		fetched.Files, fetched.Bytes, fetched.Took = fetched.Files+1, fetched.Bytes+f.Size, fetched.Took+l.source.copies.byName[f.Name].took
	}
	if told := l.progress.FilesFetched; told != nil {
		told(fetched)
	}
	return nil
}
