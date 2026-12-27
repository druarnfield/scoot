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
	"time"
)

// The fetched copies of a source query's data files (ADR 0020; file sources
// spec #394, section 13). A data file that is not on this machine is fetched
// whole, and the format reader reads the copy. The copies are in a folder of
// the query's own under the directory DuckDB spills to, which only scoot's
// account can read, and are deleted when the extract table is filled, when
// the extract fails or is cancelled, and when the query or its connection is
// closed.

// fetchedCopies is that folder and what is in it.
type fetchedCopies struct {
	// dir is the folder; empty until the first fetch, and after remove.
	dir string
	// byName is each copy by its data file's name under the root.
	byName map[string]fetchedCopy
}

// fetchedCopy is one data file's copy: where it is, and the file's hash,
// taken as its bytes arrived, under the listing it was fetched by.
type fetchedCopy struct {
	path   string
	hashed HashedFile
	// took is how long its fetch took.
	took time.Duration
}

// remove deletes the folder and every copy in it.
func (c *fetchedCopies) remove() {
	if c.dir != "" {
		// Best effort: what is left is in the directory DuckDB spills to.
		_ = os.RemoveAll(c.dir)
	}
	c.dir, c.byName = "", nil
}

// folder is the folder, made at the first call. Its mode keeps every other
// account out, and so does each copy's.
func (c *fetchedCopies) folder(ctx context.Context, s *fileSource) (string, error) {
	if c.dir != "" {
		return c.dir, nil
	}
	under, err := s.db.TempDir(ctx)
	if err != nil {
		return "", fmt.Errorf("the directory for fetched copies could not be read: %w", err)
	}
	if err := os.MkdirAll(under, 0o755); err != nil {
		return "", fmt.Errorf("the directory for fetched copies, %s, could not be made: %w", under, pathless(err))
	}
	dir, err := os.MkdirTemp(under, "fetched-")
	if err != nil {
		return "", fmt.Errorf("a folder for fetched copies could not be made in %s: %w", under, pathless(err))
	}
	c.dir, c.byName = dir, map[string]fetchedCopy{}
	return dir, nil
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

// copyOf is a data file's fetched copy, fetched now unless it has been: its
// bytes go to the folder and through the hash at once. A fetch that fails
// leaves no copy.
func (l *listedFiles) copyOf(ctx context.Context, f ListedFile) (fetchedCopy, error) {
	copies := &l.source.copies
	if have, ok := copies.byName[f.Name]; ok {
		return have, nil
	}
	dir, err := copies.folder(ctx, l.source)
	if err != nil {
		return fetchedCopy{}, err
	}
	at := filepath.Join(dir, copyName(len(copies.byName)+1, f.Name))
	file, err := os.OpenFile(at, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fetchedCopy{}, fmt.Errorf("the fetched copy of the data file %s could not be made: %w", f.Name, pathless(err))
	}
	started := time.Now()
	sum := sha256.New()
	written := &writtenTo{to: file}
	err = l.source.driver.Fetch(ctx, f.Name, io.MultiWriter(written, sum))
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
	}
	if err != nil {
		_ = os.Remove(at)
		return fetchedCopy{}, err
	}
	copied := fetchedCopy{path: at, took: time.Since(started), hashed: HashedFile{
		Name: f.Name, Size: f.Size, Modified: f.Modified, ETag: f.ETag, SHA256: hex.EncodeToString(sum.Sum(nil)),
	}}
	copies.byName[f.Name] = copied
	return copied, nil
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
	var fetched Fetched
	for _, f := range set {
		copied, err := l.copyOf(ctx, f)
		if err != nil {
			return err
		}
		fetched.Files, fetched.Bytes, fetched.Took = fetched.Files+1, fetched.Bytes+f.Size, fetched.Took+copied.took
	}
	if told := l.progress.FilesFetched; told != nil {
		told(fetched)
	}
	return nil
}
