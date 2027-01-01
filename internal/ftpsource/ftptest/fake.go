package ftptest

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"path"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/ftpsource"
)

// Fake is an FTP server in the test's own process, over plain FTP: enough of
// one for the driver to list and fetch from, and one that answers as a test
// says. What a real server does is the containers' to show.
type Fake struct {
	// MLSD says it lists with MLSD, and says so in its features. Without it
	// it lists as ls does.
	MLSD bool
	// Greeting is its first line; empty is a plain welcome.
	Greeting string
	// Listing, when set, gives a folder's listing in place of its own, by
	// the folder's path; false leaves it its own.
	Listing func(folder string) (string, bool)
	// Answer, when set, gives the reply to a command in place of its own:
	// whole lines without their ends; empty hangs up. False leaves it its
	// own.
	Answer func(command, argument string) (string, bool)
	// Cut, when set, says after how many bytes of a file the data connection
	// is closed, and what is then said of it; empty hangs up on the control
	// connection too.
	Cut func(name string) (after int, reply string, cut bool)

	mu    sync.Mutex
	files map[string]File
	conns []net.Conn
	said  []string
}

// Home is the folder a login of a Fake starts in.
const Home = "/home/drop"

// Serve starts the server with the files given under its root, whose names
// are under Home, and stops it when the test ends.
func (f *Fake) Serve(t testing.TB, files ...File) Server {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f.files = map[string]File{}
	for _, file := range files {
		f.Put(file)
	}
	t.Cleanup(func() {
		listener.Close()
		f.mu.Lock()
		defer f.mu.Unlock()
		for _, c := range f.conns {
			c.Close()
		}
	})
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			f.mu.Lock()
			f.conns = append(f.conns, conn)
			f.mu.Unlock()
			go f.session(conn)
		}
	}()
	return Server{Host: "127.0.0.1", Port: listener.Addr().(*net.TCPAddr).Port, Password: "Fake-server-0nly", Encrypt: ftpsource.Disable}
}

// Put puts a file on the server, over what is there.
func (f *Fake) Put(file File) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if file.Modified.IsZero() {
		file.Modified = time.Now()
	}
	f.files[path.Join(Home, file.Name)] = file
}

// Commands are the words of the commands it was sent, in order.
func (f *Fake) Commands() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.said)
}

// entries are what a folder holds: its files, and the folders in it, each a
// File with no Content. False says there is no such folder.
func (f *Fake) entries(folder string) (files []File, folders []string, there bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	there = folder == Home
	for at, file := range f.files {
		rest, under := strings.CutPrefix(at, strings.TrimSuffix(folder, "/")+"/")
		if !under {
			continue
		}
		there = true
		if name, _, deeper := strings.Cut(rest, "/"); deeper {
			if !slices.Contains(folders, name) {
				folders = append(folders, name)
			}
		} else {
			files = append(files, File{Name: name, Content: file.Content, Modified: file.Modified})
		}
	}
	return files, folders, there
}

func (f *Fake) list(folder string) string {
	if f.Listing != nil {
		if text, given := f.Listing(folder); given {
			return text
		}
	}
	files, folders, _ := f.entries(folder)
	var b strings.Builder
	if f.MLSD {
		b.WriteString("Type=cdir;Modify=20261220093000; .\r\nType=pdir;Modify=20261220093000; ..\r\n")
		for _, name := range folders {
			fmt.Fprintf(&b, "Type=dir;Modify=20261220093000; %s\r\n", name)
		}
		for _, file := range files {
			fmt.Fprintf(&b, "Type=file;Size=%d;Modify=%s; %s\r\n", len(file.Content), file.Modified.UTC().Format("20060102150405"), file.Name)
		}
		return b.String()
	}
	for _, name := range folders {
		fmt.Fprintf(&b, "drwxr-xr-x    2 1000     1000         4096 Dec 20 09:30 %s\r\n", name)
	}
	for _, file := range files {
		fmt.Fprintf(&b, "-rw-r--r--    1 1000     1000     %8d %s %s\r\n", len(file.Content), lsTime(file.Modified.UTC()), file.Name)
	}
	return b.String()
}

// lsTime is a time as ls writes it: one half a year old has its year, and no
// time of day.
func lsTime(at time.Time) string {
	if time.Since(at) > 180*24*time.Hour {
		return at.Format("Jan _2  2006")
	}
	return at.Format("Jan _2 15:04")
}

func (f *Fake) session(conn net.Conn) {
	defer conn.Close()
	say := func(line string) { _, _ = io.WriteString(conn, line+"\r\n") }
	greeting := f.Greeting
	if greeting == "" {
		greeting = "220 A server of the tests."
	}
	say(greeting)
	at := Home
	var data net.Listener
	defer func() {
		if data != nil {
			data.Close()
		}
	}()
	in := bufio.NewScanner(conn)
	for in.Scan() {
		command, argument, _ := strings.Cut(strings.TrimRight(in.Text(), "\r"), " ")
		f.mu.Lock()
		f.said = append(f.said, command)
		f.mu.Unlock()
		if f.Answer != nil {
			if reply, given := f.Answer(command, argument); given {
				if reply == "" {
					return
				}
				say(reply)
				continue
			}
		}
		switch command {
		case "USER":
			say("331 Please specify the password.")
		case "PASS":
			say("230 Login successful.")
		case "FEAT":
			if f.MLSD {
				say("211-Features:\r\n MLST Type*;Size*;Modify*;\r\n UTF8\r\n211 End")
			} else {
				say("211-Features:\r\n UTF8\r\n211 End")
			}
		case "TYPE", "OPTS", "NOOP":
			say("200 Done.")
		case "PWD":
			say(`257 "` + at + `" is the current directory`)
		case "CWD":
			if _, _, there := f.entries(path.Clean(argument)); !there {
				say("550 Failed to change directory.")
				continue
			}
			at = path.Clean(argument)
			say("250 Directory successfully changed.")
		case "EPSV":
			if data != nil {
				data.Close()
			}
			var err error
			if data, err = net.Listen("tcp", "127.0.0.1:0"); err != nil {
				say("425 No port.")
				continue
			}
			say(fmt.Sprintf("229 Entering Extended Passive Mode (|||%d|)", data.Addr().(*net.TCPAddr).Port))
		case "LIST", "MLSD":
			if data == nil || (command == "MLSD") != f.MLSD {
				say("500 Not now.")
				continue
			}
			say("150 Here comes the directory listing.")
			f.send(data, []byte(f.list(at)))
			say("226 Directory send OK.")
		case "SIZE":
			f.mu.Lock()
			file, there := f.files[path.Clean(argument)]
			f.mu.Unlock()
			if !there {
				say("550 Could not get file size.")
				continue
			}
			say(fmt.Sprintf("213 %d", len(file.Content)))
		case "RETR":
			f.mu.Lock()
			file, there := f.files[path.Clean(argument)]
			f.mu.Unlock()
			if !there || data == nil {
				say("550 Failed to open file.")
				continue
			}
			say("150 Opening BINARY mode data connection.")
			if f.Cut != nil {
				if after, reply, cut := f.Cut(file.Name); cut {
					f.send(data, file.Content[:after])
					if reply == "" {
						return
					}
					say(reply)
					continue
				}
			}
			f.send(data, file.Content)
			say("226 Transfer complete.")
		case "QUIT":
			say("221 Goodbye.")
			return
		default:
			say("502 Not here.")
		}
	}
}

func (f *Fake) send(data net.Listener, content []byte) {
	conn, err := data.Accept()
	if err != nil {
		return
	}
	defer conn.Close()
	_, _ = conn.Write(content)
}
