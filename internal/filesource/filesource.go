// Package filesource is the driver interface of the file source kinds (file
// sources spec #394, section 13): list the names under a prefix, each with
// its size, its modified time and, where the kind has one, its ETag. A kind
// whose files are not on this machine also fetches one; local opens by path.
//
// It is pure: it imports neither DuckDB nor a database driver, and reads no
// data file's content. The driver of each remote kind is a package of its
// own, the only importer of its library.
package filesource

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// File is one data file as a listing gives it.
type File struct {
	// Name is the file's name under the root, with / between folders on
	// every kind.
	Name string
	// Size is its size in bytes.
	Size int64
	// Modified is when it was last modified.
	Modified time.Time
	// ETag is an S3 object's; empty on any other kind.
	ETag string
}

// Driver reaches the data files of one file source. Each kind has one.
type Driver interface {
	// Check lists the root once and reads nothing else: the error says
	// which step failed.
	Check(ctx context.Context) error
	// List gives the data files whose names start with the prefix, in the
	// order of their names, byte by byte. Without deep it leaves out the
	// files of folders below the prefix's own. A root or a folder that
	// cannot be listed is an error, and so is the prefix's own folder when it
	// is not there, with ErrNoFolder in its chain: a mistyped folder is no
	// empty one (file sources spec #394, section 5). A kind with no folders,
	// only names, cannot tell, and lists such a prefix as empty.
	List(ctx context.Context, prefix string, deep bool) ([]File, error)
	// Fetch writes one data file's bytes, from its first to its last, to
	// into: the file by its name under the root, as a listing gives it. An
	// error is of the file or of reaching it, never of into alone, and says
	// nothing of how much was written: a fetch that failed is thrown away
	// whole. No error whose cause is the end of a stream means the file is
	// whole: only a nil error does.
	Fetch(ctx context.Context, name string, into io.Writer) error
	// Close gives up whatever the driver holds on its source. It may be
	// called while another call is under way, which then fails: that is how
	// a fetch is stopped. It returns within seconds whatever the source
	// does, and so does the call it stopped; a second call does nothing.
	Close() error
}

// ListedFetcher is a driver whose source can be asked for a file exactly as
// a listing gave it, and refuses when the name holds another file by then:
// S3 with an object's ETag (ADR 0020). A fetch of a listed file goes through
// FetchListed where the driver has it, and through Fetch where it has not.
type ListedFetcher interface {
	// FetchListed is Fetch of the file a listing gave. A file that is no
	// longer the one listed is an error that says it changed while it was
	// fetched, and is not one of a lost connection.
	FetchListed(ctx context.Context, listed File, into io.Writer) error
}

// LocalRoot is the driver of a local file source: a folder of this machine,
// or of a share mounted on it. Its data files are read where they are.
type LocalRoot struct{ root string }

// Local is the driver of the local file source with this root.
func Local(root string) *LocalRoot { return &LocalRoot{root: root} }

// Path is where a data file is, by its name under the root.
func (l *LocalRoot) Path(name string) string {
	return filepath.Join(l.root, filepath.FromSlash(name))
}

// Stat is a data file's listing now, by its name under the root.
func (l *LocalRoot) Stat(name string) (File, error) {
	info, err := os.Stat(l.Path(name))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return File{}, fmt.Errorf("%s is no longer there", name)
	case err != nil:
		return File{}, fmt.Errorf("%s cannot be read: %w", name, cause(err))
	}
	return File{Name: name, Size: info.Size(), Modified: info.ModTime()}, nil
}

// Fetch reads a data file where it is. Scoot's readers open a local file by
// its Path; this is the read that takes its hash.
func (l *LocalRoot) Fetch(ctx context.Context, name string, into io.Writer) error {
	file, err := os.Open(l.Path(name))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("%s is no longer there", name)
	case err != nil:
		return fmt.Errorf("%s could not be opened: %w", name, cause(err))
	}
	defer file.Close()
	if _, err := io.Copy(into, untilDone{ctx, file}); err != nil {
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		return fmt.Errorf("%s could not be read: %w", name, cause(err))
	}
	return nil
}

// untilDone reads until its context is done.
type untilDone struct {
	ctx  context.Context
	from io.Reader
}

func (u untilDone) Read(p []byte) (int, error) {
	if err := u.ctx.Err(); err != nil {
		return 0, err
	}
	return u.from.Read(p)
}

// Close does nothing: a folder is not held.
func (l *LocalRoot) Close() error { return nil }

// Check checks that the root exists, is a folder and can be listed.
func (l *LocalRoot) Check(context.Context) error {
	_, err := l.read(l.root)
	return err
}

// read lists one folder. A folder under the root that is not there, or is a
// file, is ErrNoFolder, which only the folder a listing begins at fails for;
// the root has to be there.
func (l *LocalRoot) read(folder string) ([]fs.DirEntry, error) {
	isRoot := folder == l.root
	called := "the folder " + folder
	if isRoot {
		called = "the root " + folder
	}
	info, err := os.Stat(folder)
	switch {
	case errors.Is(err, fs.ErrNotExist) && !isRoot:
		// The root itself may be what is gone.
		if _, err := l.read(l.root); err != nil {
			return nil, err
		}
		return nil, l.noFolder(folder)
	case errors.Is(err, fs.ErrNotExist):
		return nil, fmt.Errorf("%s does not exist", called)
	case err != nil:
		return nil, fmt.Errorf("%s cannot be read: %w", called, cause(err))
	case !info.IsDir() && isRoot:
		return nil, fmt.Errorf("%s is not a folder", called)
	case !info.IsDir():
		return nil, l.noFolder(folder)
	}
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil, fmt.Errorf("%s cannot be listed: %w", called, cause(err))
	}
	return entries, nil
}

// noFolder is the failure of a folder under the root that is not there, by
// its path on this machine.
func (l *LocalRoot) noFolder(folder string) error {
	under, err := filepath.Rel(l.root, folder)
	if err != nil {
		under = folder
	}
	return NoFolder(filepath.ToSlash(under), "under the root "+l.root)
}

// cause is an error of the file system without the path it repeats.
func cause(err error) error {
	var in *fs.PathError
	if errors.As(err, &in) {
		return in.Err
	}
	return err
}

// List lists the files of the prefix's folder, and with deep of every folder
// below it. A link is followed, but for one that leads nowhere, which is not
// a file, and one that leads back to a folder it is in: what that holds is
// listed already.
func (l *LocalRoot) List(ctx context.Context, prefix string, deep bool) ([]File, error) {
	folder := path.Dir(prefix + "x") // the folder part: "" lists the root
	if folder == "." {
		folder = ""
	}
	var out []File
	if err := l.list(ctx, folder, prefix, deep, nil, &out); err != nil {
		return nil, err
	}
	slices.SortFunc(out, func(a, b File) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

// list lists one folder. within are the folders it is in, as far up as the
// listing began.
func (l *LocalRoot) list(ctx context.Context, folder, prefix string, deep bool, within []fs.FileInfo, out *[]File) error {
	if err := ctx.Err(); err != nil {
		return context.Cause(ctx)
	}
	if deep {
		// One that is not there, or cannot be read, is read's to report.
		if self, err := os.Stat(l.Path(folder)); err == nil {
			if slices.ContainsFunc(within, func(above fs.FileInfo) bool { return os.SameFile(above, self) }) {
				return nil
			}
			within = append(within[:len(within):len(within)], self)
		}
	}
	entries, err := l.read(l.Path(folder))
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := path.Join(folder, entry.Name())
		info, err := os.Stat(l.Path(name))
		switch {
		case errors.Is(err, fs.ErrNotExist):
			continue // gone since it was listed, or a link that leads nowhere
		case err != nil && strings.HasPrefix(name, prefix):
			return fmt.Errorf("%s cannot be read: %w", name, cause(err))
		case err != nil:
			continue // not one that was asked for
		case info.IsDir():
			// A folder is on the way to the prefix, or under it.
			// One that went since it was listed holds nothing.
			if deep && (strings.HasPrefix(name+"/", prefix) || strings.HasPrefix(prefix, name+"/")) {
				if err := l.list(ctx, name, prefix, deep, within, out); err != nil && !errors.Is(err, ErrNoFolder) {
					return err
				}
			}
		case info.Mode().IsRegular() && strings.HasPrefix(name, prefix):
			*out = append(*out, File{Name: name, Size: info.Size(), Modified: info.ModTime()})
		}
	}
	return nil
}

// ErrNoFolder is in the chain of the error of a listing whose prefix names a
// folder that is not there, or a file where it names a folder.
var ErrNoFolder = errors.New("the folder does not exist")

// NoFolder is that error for a folder, by its name under the root, with where
// the root is: "under the root /srv/in", "on drop.example".
func NoFolder(folder, where string) error {
	return &noFolder{fmt.Sprintf("the folder %s does not exist %s: a folder that the file pattern names has to be there, whatever no_files says", folder, where)}
}

type noFolder struct{ message string }

func (n *noFolder) Error() string        { return n.message }
func (n *noFolder) Is(target error) bool { return target == ErrNoFolder }

// ErrLost is in the chain of the error of a call that failed because the
// connection to the source was lost, or could not carry the call: what a new
// connection may cure. A listing or a fetch that failed with it is tried again
// on a new connection, a fetch from the first byte (ADR 0020). An error of the file itself,
// one that is gone or may not be read, is not one. A driver marks its
// library's errors with Lost.
var ErrLost = errors.New("the connection to the source was lost")

// Lost is err as the error of a lost connection: its text is err's, and
// ErrLost is in its chain beside it.
func Lost(err error) error { return &lost{err} }

type lost struct{ err error }

func (l *lost) Error() string   { return l.err.Error() }
func (l *lost) Unwrap() []error { return []error{ErrLost, l.err} }
