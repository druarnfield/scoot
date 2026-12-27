package ftpsource

import (
	"bytes"
	"regexp"
)

// transcript follows what the two ends say on the control connection, which
// the library passes it as it is said: how far a login had come when it
// failed, and the server's own words, which the library does not always keep.
// It holds the word of a command and never what follows it: a password does.
type transcript struct {
	// command is the last command sent, but for a goodbye, and reply the
	// server's last line after it; empty when there is none.
	command, reply string
	// loggedIn says the server has taken the login.
	loggedIn bool
	line     []byte
}

var (
	commandLine = regexp.MustCompile(`^([A-Z]{3,4})( |$)`)
	replyLine   = regexp.MustCompile(`^[1-5][0-9][0-9][ -]`)
)

// Write takes what was said, whole lines or parts of them. A listing comes
// through it too, and holds no line of either sort.
func (t *transcript) Write(p []byte) (int, error) {
	for rest := p; len(rest) > 0; {
		part, after, ended := bytes.Cut(rest, []byte("\n"))
		t.line, rest = append(t.line, part...), after
		if ended {
			t.said(string(bytes.TrimRight(t.line, "\r")))
			clear(t.line)
			t.line = t.line[:0]
		}
	}
	return len(p), nil
}

func (t *transcript) said(line string) {
	if replyLine.MatchString(line) {
		t.reply = line
		if line[:3] == "230" {
			t.loggedIn = true
		}
		return
	}
	if word := commandLine.FindStringSubmatch(line); word != nil && word[1] != "QUIT" {
		t.command, t.reply = word[1], ""
	}
}
