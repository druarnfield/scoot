package workbook

// walk.go: how a small part is read whole: the workbook part, the styles, a
// table, the relationships.

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
)

// element is what walk hands over for each start tag.
type element struct {
	path  []string // local names from the root down to this element
	attrs []byte
}

// attr gives one attribute's value, entities resolved. The name is matched
// without its prefix unless want has one.
func (e element) attr(want string) (string, bool, error) {
	rest := e.attrs
	for {
		name, val, r, ok := nextAttr(rest)
		if !ok {
			return "", false, fmt.Errorf("<%s>: the attributes will not parse", e.path[len(e.path)-1])
		}
		if name == nil {
			return "", false, nil
		}
		rest = r
		if !strings.Contains(want, ":") {
			if i := bytes.IndexByte(name, ':'); i >= 0 {
				name = name[i+1:]
			}
		}
		if string(name) != want {
			continue
		}
		out, err := appendAttr(nil, val)
		if err == nil {
			err = checkText(out)
		}
		if err != nil {
			return "", false, fmt.Errorf("<%s>: the attribute %s: %w", e.path[len(e.path)-1], want, err)
		}
		return string(out), true, nil
	}
}

// number gives an attribute that must be a whole number of nought or more,
// or def where the element has no such attribute.
func (e element) number(want string, def int) (int, error) {
	v, ok, err := e.attr(want)
	if err != nil || !ok {
		return def, err
	}
	n, ok := atoi([]byte(v), 1<<30)
	if !ok {
		return 0, fmt.Errorf("<%s>: %s %q is not a number", e.path[len(e.path)-1], want, v)
	}
	return n, nil
}

// is reports whether the element's path ends in the names given.
func (e element) is(names ...string) bool {
	if len(e.path) < len(names) {
		return false
	}
	for i, n := range names {
		if e.path[len(e.path)-len(names)+i] != n {
			return false
		}
	}
	return true
}

// How walk treats an open element.
const (
	walked  = iota // handed to start
	through        // looked through as if it were not there
	skipped        // stepped over with all it holds
)

type frame struct {
	raw  []byte // the element's name as written, prefix included
	kind int
}

// walker reads a small part whole. start is called for each element, and
// text for the character data of an element start returned true for. It
// checks that every element is closed by its own end tag and that the part
// ends with its one root closed.
//
// Markup compatibility is followed as a reader that knows no extension
// must: an AlternateContent and its Fallback are looked through as if they
// were not there, and a Choice is stepped over with all it holds.
type walker struct {
	start func(e element) (wantText bool, err error)
	text  func(e element, t []byte) error

	path     []string
	open     []frame
	cur      []byte
	want     bool
	rooted   bool
	skipping int
}

func walk(r io.Reader, start func(e element) (bool, error), text func(e element, t []byte) error) error {
	k := &walker{start: start, text: text}
	w := newWin(r)
	var lastCR bool
	for {
		t, more, ok := w.text()
		if k.want {
			var err error
			if k.cur, err = appendText(k.cur, t, &lastCR); err != nil {
				return err
			}
		}
		if more {
			continue
		}
		if !ok {
			if err := w.fail(); err != nil {
				return err
			}
			return k.finish()
		}
		tg, kind, err := w.tag()
		if err != nil {
			return err
		}
		switch kind {
		case tagCDATA:
			if k.want {
				k.cur = append(k.cur, tg...)
			}
		case tagElem:
			lastCR = false
			if tg[0] == '/' {
				err = k.end(tg)
			} else {
				err = k.begin(tg)
			}
			if err != nil {
				return err
			}
		}
	}
}

func (k *walker) finish() error {
	if len(k.open) > 0 {
		return fmt.Errorf("the part ends before </%s>", k.open[len(k.open)-1].raw)
	}
	if !k.rooted {
		return errors.New("the part holds no element")
	}
	return nil
}

func (k *walker) end(tg []byte) error {
	full := bytes.TrimRight(tg[1:], " \t\r\n")
	if len(k.open) == 0 || !bytes.Equal(full, k.open[len(k.open)-1].raw) {
		return fmt.Errorf("</%s> closes nothing that is open", full)
	}
	f := k.open[len(k.open)-1]
	k.open = k.open[:len(k.open)-1]
	switch f.kind {
	case skipped:
		k.skipping--
	case walked:
		if k.want {
			k.want = false
			if err := checkText(k.cur); err != nil {
				return err
			}
			if err := k.text(element{path: k.path}, k.cur); err != nil {
				return err
			}
		}
		k.path = k.path[:len(k.path)-1]
	}
	return nil
}

func (k *walker) begin(tg []byte) error {
	name, attrs, _, self := splitTag(tg)
	if len(k.open) == 0 && k.rooted {
		return errors.New("a second root element")
	}
	k.rooted = true
	full := bytes.TrimRight(tg[:len(tg)-len(attrs)-b2i(self)], " \t\r\n")
	kind := walked
	if k.skipping > 0 {
		kind = skipped
	} else if len(full) > len(name) { // only a prefixed element can be one of these
		switch string(name) {
		case "AlternateContent", "Fallback":
			kind = through
		case "Choice":
			kind = skipped
		}
	}
	if !self {
		k.open = append(k.open, frame{append([]byte(nil), full...), kind})
		if kind == skipped {
			k.skipping++
		}
	}
	if kind != walked {
		return nil
	}
	k.want = false
	k.path = append(k.path, string(name))
	e := element{path: k.path, attrs: attrs}
	wantText, err := k.start(e)
	if err != nil {
		return err
	}
	if self {
		k.path = k.path[:len(k.path)-1]
		if wantText && k.text != nil {
			return k.text(e, nil)
		}
		return nil
	}
	if wantText {
		k.want, k.cur = true, k.cur[:0]
	}
	return nil
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func truthy(s string) bool { return s == "1" || s == "true" || s == "on" }

// atoi reads a whole number of nought or more, no greater than max.
func atoi(v []byte, max int) (int, bool) {
	if len(v) == 0 || len(v) > 10 {
		return 0, false
	}
	n := 0
	for _, c := range v {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	return n, n <= max
}
