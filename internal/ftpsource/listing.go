package ftpsource

import (
	"bytes"
	"errors"
	"fmt"
	"github.com/druarnfield/scoot/internal/filesource"
	"net/textproto"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jlaffaye/ftp"
)

// kindOf is what an entry of a listing is.
type kindOf int

const (
	// aThing is neither of the other two: a link, a device, the folder itself.
	aThing kindOf = iota
	aFile
	aFolder
)

// entry is one line of a listing. size and modified are a file's.
type entry struct {
	name     string
	kind     kindOf
	size     int64
	modified time.Time
}

// read lists one folder, by its name under the root. A folder under the root
// that is not there, or is a file, is filesource.ErrNoFolder, which only the
// folder a listing begins at fails for; the root has to be there.
//
// It goes into the folder and lists where it is: a server that is asked to
// list a folder that is not there may answer with an empty listing, and may
// take a name for options or for a pattern.
func (d *Driver) read(folder string) ([]entry, error) {
	called := "the folder " + folder
	if folder == "" {
		called = "the root " + d.cfg.Root
	}
	err := d.conn.ChangeDir(path.Join(d.root, folder))
	var reply *textproto.Error
	switch {
	case errors.As(err, &reply) && reply.Code/100 == 5 && folder == "":
		return nil, fmt.Errorf("%s cannot be listed: %s; it does not exist on %s, is not a folder, or %s may not read it", called, d.answer(err), d.cfg.Host, d.cfg.User)
	case errors.As(err, &reply) && reply.Code/100 == 5:
		// One code stands for a folder that is not there and for one that may
		// not be read. The folder it would be in says which.
		within, name := path.Split(folder)
		entries, above := d.read(strings.TrimSuffix(within, "/"))
		gone := filesource.NoFolder(folder, "under the root "+d.cfg.Root+" on "+d.cfg.Host)
		if errors.Is(above, filesource.ErrNoFolder) {
			return nil, gone
		}
		if above != nil {
			return nil, above
		}
		for _, entry := range entries {
			if entry.name == name && entry.kind == aFolder {
				return nil, fmt.Errorf("%s cannot be listed: %s", called, d.answer(err))
			}
		}
		return nil, gone
	case err != nil:
		return nil, d.failure(called+" cannot be listed", err)
	}
	return d.here(called)
}

// here lists the folder the session is in.
func (d *Driver) here(called string) ([]entry, error) {
	var got bytes.Buffer
	d.copyTo(&got)
	defer d.copyTo(nil)
	parsed, err := d.conn.List("")
	d.transferred()
	err = whole(err)
	var reply *textproto.Error
	switch {
	case errors.As(err, &reply) && (reply.Code == 450 || reply.Code == 550) && noFiles.MatchString(reply.Msg):
		return nil, nil // how some servers list an empty folder
	case err != nil:
		return nil, d.failure(called+" cannot be listed", err)
	case unopened.MatchString(d.said.reply):
		// vsftpd ends the empty listing of a folder it may not read so.
		return nil, fmt.Errorf("%s cannot be listed: the server says %q", called, d.said.reply)
	}
	lines := strings.Split(got.String(), "\n")
	var entries []entry
	if d.OffersMLSD() {
		entries, err = machineEntries(lines)
	} else {
		entries, err = listedEntries(lines, parsed)
	}
	if err != nil {
		return nil, fmt.Errorf("%s cannot be listed: %w", called, err)
	}
	return entries, nil
}

var (
	noFiles  = regexp.MustCompile(`(?i)\bno files\b`)
	unopened = regexp.MustCompile(`(?i)failed to open directory`)
)

func (d *Driver) copyTo(to *bytes.Buffer) {
	d.mu.Lock()
	d.listing = to
	d.mu.Unlock()
}

// unreadLine is the error of a line of a listing that says nothing scoot can
// go by. It fails the listing: a data file may be behind it.
func unreadLine(line, why string) error {
	return fmt.Errorf("the server's listing has a line scoot cannot read, and a data file may be behind it: %q%s", line, why)
}

// machineEntries reads the lines of an MLSD listing (RFC 3659). The library
// reads them too, and takes a link, and an entry it is not told the type of,
// for a file, and a missing time for none: so they are read here.
func machineEntries(lines []string) ([]entry, error) {
	var out []entry
	for _, line := range lines {
		line = strings.TrimSuffix(line, "\r")
		if line == "" {
			continue
		}
		written, name, ok := strings.Cut(line, " ")
		if !ok || name == "" || !strings.Contains(written, "=") {
			return nil, unreadLine(line, "")
		}
		facts := map[string]string{}
		for fact := range strings.SplitSeq(written, ";") {
			if key, value, ok := strings.Cut(fact, "="); ok {
				facts[strings.ToLower(key)] = value
			}
		}
		one := entry{name: name}
		switch kind, given := facts["type"]; {
		case !given:
			return nil, unreadLine(line, ", which gives no type")
		case strings.EqualFold(kind, "file"):
			one.kind = aFile
		case strings.EqualFold(kind, "dir"):
			one.kind = aFolder
		default:
			continue // the folder itself, the one it is in, a link
		}
		if err := plainName(line, name); err != nil {
			return nil, err
		}
		if one.kind == aFile {
			var err error
			if one.size, err = strconv.ParseInt(facts["size"], 10, 64); err != nil || one.size < 0 {
				return nil, unreadLine(line, ", which gives no size")
			}
			// A fraction of a second is read too.
			if one.modified, err = time.ParseInLocation("20060102150405", facts["modify"], time.UTC); err != nil {
				return nil, unreadLine(line, ", which gives no time of its last change")
			}
		}
		out = append(out, one)
	}
	return out, nil
}

// listedEntries are the entries of a LIST listing, which has no one form: the
// library reads the three it knows and leaves a line it cannot read out,
// saying nothing. So each line is held against what it made of the listing,
// in order, and one it left out that is more than a heading or a device fails
// the listing.
//
// The times have the zone the server lists in, which it does not state: they
// are given as UTC's.
func listedEntries(lines []string, parsed []*ftp.Entry) ([]entry, error) {
	var out []entry
	for _, line := range lines {
		line = strings.TrimSuffix(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		if len(parsed) == 0 || !readAs(line, parsed[0]) {
			if heading.MatchString(line) || device.MatchString(line) {
				continue
			}
			return nil, unreadLine(line, "")
		}
		from := parsed[0]
		parsed = parsed[1:]
		one := entry{name: from.Name}
		switch {
		case from.Name == "." || from.Name == "..":
			continue
		case from.Type == ftp.EntryTypeFile:
			one.kind, one.size, one.modified = aFile, int64(from.Size), from.Time
			if one.size < 0 {
				return nil, unreadLine(line, ", which gives no size")
			}
		case from.Type == ftp.EntryTypeFolder:
			one.kind = aFolder
		default:
			continue
		}
		if err := plainName(line, from.Name); err != nil {
			return nil, err
		}
		out = append(out, one)
	}
	return out, nil
}

var (
	heading = regexp.MustCompile(`(?i)^total \d+$`)
	device  = regexp.MustCompile(`^[bcps][-rwxsStTlL]{9}`)
)

// readAs says an entry is what the library made of a line.
func readAs(line string, e *ftp.Entry) bool {
	name := e.Name
	if e.Type == ftp.EntryTypeLink && e.Target != "" {
		name += " -> " + e.Target
	}
	return name != "" && strings.HasSuffix(line, name)
}

// plainName holds that an entry is named by its own name alone: one with a
// folder in it would be looked for in the wrong place.
func plainName(line, name string) error {
	if strings.Contains(name, "/") {
		return unreadLine(line, ", which names more than the entry")
	}
	return nil
}
