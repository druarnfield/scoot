package workbook

// window.go: a window that slides over one XML part, and the few lexical rules
// of XML that spreadsheet writers use. A tag is always one contiguous slice
// of the window and is never copied; it is valid only until the next call.
//
// What is taken: UTF-8, with or without a byte-order mark; elements with or
// without a namespace prefix; comments and processing instructions, which
// are stepped over; CDATA; the five named entities and character numbers.
// What is refused, by name: a DOCTYPE, any other entity, UTF-16.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"unicode/utf16"
	"unicode/utf8"
)

// maxTag bounds one tag, comment or CDATA section, so that a part with no
// '>' in it cannot grow the window for ever. Text between tags is not held
// in the window as a whole and needs no bound here.
const maxTag = 8 << 20

var (
	errCut     = errors.New("the part ends in the middle of a tag")
	errDoctype = errors.New("a DOCTYPE declaration, which is refused")
	errUTF16   = errors.New("the part is UTF-16; only UTF-8 is read")
)

type win struct {
	r        io.Reader
	buf      []byte
	pos, end int
	err      error // the reader's error, io.EOF included, once it has given one
	started  bool
}

// windowSize is the window over a part that does not fit in one whole.
const windowSize = 256 << 10

// newWin makes the window over a part: no larger than the part where the
// zip says how large that is, so that a small part costs a small window.
func newWin(r io.Reader) *win {
	size := windowSize
	if p, ok := r.(*part); ok && p.size < windowSize {
		size = max(int(p.size)+1, 512)
	}
	return &win{r: r, buf: make([]byte, size)}
}

// more keeps what is unread, moves it to the front and reads on. It reports
// whether any byte was added.
func (w *win) more() bool {
	if w.err != nil {
		return false
	}
	if w.pos > 0 {
		copy(w.buf, w.buf[w.pos:w.end])
		w.end -= w.pos
		w.pos = 0
	}
	if w.end == len(w.buf) {
		if len(w.buf) >= maxTag {
			w.err = fmt.Errorf("a tag longer than %d bytes", maxTag)
			return false
		}
		w.buf = append(w.buf, make([]byte, len(w.buf))...)
	}
	for {
		n, err := w.r.Read(w.buf[w.end:])
		w.end += n
		if err != nil {
			w.err = err
		}
		if !w.started && (n > 0 || err != nil) {
			w.started = true
			b := w.buf[:w.end]
			switch {
			case bytes.HasPrefix(b, []byte{0xEF, 0xBB, 0xBF}):
				w.pos = 3
			case bytes.HasPrefix(b, []byte{0xFF, 0xFE}), bytes.HasPrefix(b, []byte{0xFE, 0xFF}):
				w.err = errUTF16
				return false
			}
		}
		if n > 0 || err != nil {
			return n > 0
		}
	}
}

// fail gives the reader's error if it was not a clean end.
func (w *win) fail() error {
	if w.err != nil && w.err != io.EOF {
		return w.err
	}
	return nil
}

// text gives the raw text up to the next '<' and steps past the '<'. At the
// end of the part ok is false and the text is what was left. A long text
// comes in pieces: text returns each piece with more set, and the caller
// asks again.
func (w *win) text() (t []byte, more, ok bool) {
	if w.pos >= w.end && !w.more() {
		return nil, false, false
	}
	if i := bytes.IndexByte(w.buf[w.pos:w.end], '<'); i >= 0 {
		t = w.buf[w.pos : w.pos+i]
		w.pos += i + 1
		return t, false, true
	}
	// No '<' in the window: hand over what is there, but keep back a tail
	// that could be the first half of an entity, a CR LF or an _xHHHH_.
	n := w.end - w.pos
	if w.err != nil {
		t = w.buf[w.pos:w.end]
		w.pos = w.end
		return t, false, false
	}
	if n > 16 {
		cut := w.end
		for i := w.end - 1; i >= w.end-12; i-- {
			if c := w.buf[i]; c == ';' {
				break
			} else if c == '&' {
				cut = i
				break
			}
		}
		t = w.buf[w.pos:cut]
		w.pos = cut
		return t, true, true
	}
	if !w.more() {
		t = w.buf[w.pos:w.end]
		w.pos = w.end
		return t, false, false
	}
	return nil, true, true
}

type tagKind uint8

const (
	tagElem  tagKind = iota // t is what stands between '<' and '>'
	tagSkip                 // a comment or a processing instruction
	tagCDATA                // t is the section's content, to be taken as text
)

// tag is called after text has stepped past a '<'.
func (w *win) tag() ([]byte, tagKind, error) {
	if w.pos >= w.end && !w.more() {
		return nil, 0, w.cut()
	}
	switch w.buf[w.pos] {
	case '!':
		return w.bang()
	case '?':
		t, err := w.until("?>", 1)
		if err == nil && bytes.HasPrefix(t, []byte("?xml")) && len(t) > 4 && isSpace(t[4]) {
			err = checkEncoding(t[4:])
		}
		return nil, tagSkip, err
	}
	var q byte
	off := 0
	for {
		b := w.buf[w.pos:w.end]
		for ; off < len(b); off++ {
			c := b[off]
			if q != 0 {
				if c == q {
					q = 0
				}
			} else if c == '>' {
				w.pos += off + 1
				if off == 0 {
					return nil, 0, errors.New("an empty tag")
				}
				return b[:off], tagElem, nil
			} else if c == '"' || c == '\'' {
				q = c
			} else if c == '<' {
				return nil, 0, errors.New("a '<' inside a tag")
			}
		}
		if !w.more() {
			return nil, 0, w.cut()
		}
	}
}

func (w *win) cut() error {
	if err := w.fail(); err != nil {
		return err
	}
	return errCut
}

// until steps past the next occurrence of end, looking from off, and gives
// what stood before it.
func (w *win) until(end string, off int) ([]byte, error) {
	for {
		if i := bytes.Index(w.buf[w.pos+off:w.end], []byte(end)); i >= 0 {
			t := w.buf[w.pos : w.pos+off+i]
			w.pos += off + i + len(end)
			return t, nil
		}
		off = max(off, w.end-w.pos-len(end)+1)
		if !w.more() {
			return nil, w.cut()
		}
	}
}

// bang handles what begins "<!": a comment, CDATA, or a DOCTYPE.
func (w *win) bang() ([]byte, tagKind, error) {
	for w.end-w.pos < 8 && w.more() {
	}
	b := w.buf[w.pos:w.end]
	switch {
	case bytes.HasPrefix(b, []byte("!--")):
		_, err := w.until("-->", 3)
		return nil, tagSkip, err
	case bytes.HasPrefix(b, []byte("![CDATA[")):
		t, err := w.until("]]>", 8)
		if err != nil {
			return nil, 0, err
		}
		return t[8:], tagCDATA, nil
	case len(b) < 8 && w.err != nil:
		return nil, 0, w.cut()
	}
	return nil, 0, errDoctype
}

// isXMLChar reports whether XML lets a document hold the character.
func isXMLChar(n uint32) bool {
	switch {
	case n < 0x20:
		return n == '\t' || n == '\n' || n == '\r'
	case n >= 0xD800 && n <= 0xDFFF, n == 0xFFFE, n == 0xFFFF:
		return false
	}
	return n <= utf8.MaxRune
}

var errNotText = errors.New("text that is not UTF-8, or holds a character XML forbids")

// checkText refuses a value that is not UTF-8 or that holds a control
// character written as itself. It is given the text before its _xHHHH_
// escapes are decoded, which is how a workbook writes such a character.
func checkText(b []byte) error {
	for _, c := range b {
		if c < 0x20 && c != '\t' && c != '\n' && c != '\r' {
			return errNotText
		}
	}
	if !utf8.Valid(b) {
		return errNotText
	}
	return nil
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

// splitTag gives a tag's local name, its attributes, and whether it is an
// end tag or closes itself. A namespace prefix is dropped.
func splitTag(t []byte) (name, attrs []byte, end, self bool) {
	if t[0] == '/' {
		end = true
		t = t[1:]
	} else if t[len(t)-1] == '/' {
		self = true
		t = t[:len(t)-1]
	}
	i, start := 0, 0
	for ; i < len(t); i++ {
		c := t[i]
		if c == ':' {
			start = i + 1
		} else if isSpace(c) {
			break
		}
	}
	return t[start:i], t[i:], end, self
}

// nextAttr gives the next attribute and what follows it. The name keeps its
// prefix; the value is raw, entities not yet resolved. ok is false if the
// attributes will not parse; at the end name is nil and ok is true.
func nextAttr(t []byte) (name, val, rest []byte, ok bool) {
	i := 0
	for i < len(t) && isSpace(t[i]) {
		i++
	}
	if i == len(t) {
		return nil, nil, nil, true
	}
	s := i
	for i < len(t) && t[i] != '=' && !isSpace(t[i]) {
		i++
	}
	name = t[s:i]
	for i < len(t) && isSpace(t[i]) {
		i++
	}
	if i >= len(t) || t[i] != '=' || len(name) == 0 {
		return nil, nil, nil, false
	}
	i++
	for i < len(t) && isSpace(t[i]) {
		i++
	}
	if i >= len(t) || (t[i] != '"' && t[i] != '\'') {
		return nil, nil, nil, false
	}
	q := t[i]
	i++
	v := i
	j := bytes.IndexByte(t[i:], q)
	if j < 0 {
		return nil, nil, nil, false
	}
	return name, t[v : i+j], t[i+j+1:], true
}

// plain reports whether text needs no work: no entity, no carriage return.
func plain(raw []byte) bool {
	return bytes.IndexByte(raw, '&') < 0 && bytes.IndexByte(raw, '\r') < 0
}

// appendText appends raw character data to dst as an XML parser must give
// it: entities resolved, and CR LF or a lone CR turned into LF. lastCR says
// whether the piece before this one ended in a CR, so that a CR LF split
// across two pieces still gives one LF.
func appendText(dst, raw []byte, lastCR *bool) ([]byte, error) {
	if len(raw) == 0 {
		return dst, nil
	}
	if *lastCR && raw[0] == '\n' {
		raw = raw[1:]
	}
	*lastCR = false
	if plain(raw) {
		return append(dst, raw...), nil
	}
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		switch c {
		case '\r':
			dst = append(dst, '\n')
			if i+1 < len(raw) {
				if raw[i+1] == '\n' {
					i++
				}
			} else {
				*lastCR = true
			}
		case '&':
			j := bytes.IndexByte(raw[i:min(len(raw), i+12)], ';')
			if j < 0 {
				return dst, fmt.Errorf("an '&' that begins no entity")
			}
			var err error
			if dst, err = appendEntity(dst, raw[i+1:i+j]); err != nil {
				return dst, err
			}
			i += j
		default:
			dst = append(dst, c)
		}
	}
	return dst, nil
}

// appendAttr is appendText for an attribute's value, where a parser turns
// each literal tab, CR and LF into a space.
func appendAttr(dst, raw []byte) ([]byte, error) {
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		switch c {
		case '\t', '\n':
			dst = append(dst, ' ')
		case '\r':
			dst = append(dst, ' ')
			if i+1 < len(raw) && raw[i+1] == '\n' {
				i++
			}
		case '&':
			j := bytes.IndexByte(raw[i:min(len(raw), i+12)], ';')
			if j < 0 {
				return dst, fmt.Errorf("an '&' that begins no entity")
			}
			var err error
			if dst, err = appendEntity(dst, raw[i+1:i+j]); err != nil {
				return dst, err
			}
			i += j
		default:
			dst = append(dst, c)
		}
	}
	return dst, nil
}

// badEntity is the fault of an entity that XML does not have. It is a part of
// a cell's text where an & in that text was not escaped.
func badEntity(e []byte, what string) error {
	return &cellError{fmt.Sprintf("the entity &%s; is not %s", e, what), "an entity that is not " + what}
}

// appendEntity appends the character an entity stands for.
func appendEntity(dst, e []byte) ([]byte, error) {
	switch string(e) {
	case "lt":
		return append(dst, '<'), nil
	case "gt":
		return append(dst, '>'), nil
	case "amp":
		return append(dst, '&'), nil
	case "quot":
		return append(dst, '"'), nil
	case "apos":
		return append(dst, '\''), nil
	}
	if len(e) >= 2 && e[0] == '#' {
		var n uint32
		d := e[1:]
		if d[0] == 'x' {
			d = d[1:]
			if len(d) == 0 {
				return dst, badEntity(e, "a character")
			}
			for _, c := range d {
				var h byte
				switch {
				case c >= '0' && c <= '9':
					h = c - '0'
				case c >= 'a' && c <= 'f':
					h = c - 'a' + 10
				case c >= 'A' && c <= 'F':
					h = c - 'A' + 10
				default:
					return dst, badEntity(e, "a character")
				}
				if n = n<<4 | uint32(h); n > utf8.MaxRune {
					return dst, badEntity(e, "a character")
				}
			}
		} else {
			for _, c := range d {
				if c < '0' || c > '9' {
					return dst, badEntity(e, "a character")
				}
				if n = n*10 + uint32(c-'0'); n > utf8.MaxRune {
					return dst, badEntity(e, "a character")
				}
			}
		}
		if !isXMLChar(n) {
			return dst, badEntity(e, "a character")
		}
		return utf8.AppendRune(dst, rune(n)), nil
	}
	return dst, badEntity(e, "one of XML's five")
}

// hasEscape reports whether text may hold an _xHHHH_ escape.
func hasEscape(s []byte) bool { return bytes.Contains(s, []byte("_x")) }

// decodeEscapes rewrites s in place, turning each _xHHHH_ into the UTF-16
// unit it names, as the Open XML string type says. Two escapes that make a
// surrogate pair give one character; a lone surrogate gives U+FFFD. An
// escaped underscore, _x005F_, shields what follows it. The result is never
// longer than s.
func decodeEscapes(s []byte) []byte {
	out := s[:0]
	var pend []uint16
	flush := func() {
		if len(pend) > 0 {
			for _, r := range utf16.Decode(pend) {
				out = utf8.AppendRune(out, r)
			}
			pend = pend[:0]
		}
	}
	for i := 0; i < len(s); {
		if s[i] == '_' && i+6 < len(s) && s[i+1] == 'x' && s[i+6] == '_' {
			if u, ok := hex4(s[i+2 : i+6]); ok {
				pend = append(pend, u)
				i += 7
				continue
			}
		}
		flush()
		out = append(out, s[i])
		i++
	}
	flush()
	return out
}

func hex4(b []byte) (uint16, bool) {
	var n uint16
	for _, c := range b {
		switch {
		case c >= '0' && c <= '9':
			n = n<<4 | uint16(c-'0')
		case c >= 'a' && c <= 'f':
			n = n<<4 | uint16(c-'a'+10)
		case c >= 'A' && c <= 'F':
			n = n<<4 | uint16(c-'A'+10)
		default:
			return 0, false
		}
	}
	return n, true
}

// checkEncoding refuses an XML declaration that names any encoding but UTF-8.
func checkEncoding(attrs []byte) error {
	for rest := attrs; ; {
		name, val, r, ok := nextAttr(rest)
		if !ok {
			return errors.New("an XML declaration that will not parse")
		}
		if name == nil {
			return nil
		}
		rest = r
		if string(name) == "encoding" && !bytes.EqualFold(val, []byte("UTF-8")) && !bytes.EqualFold(val, []byte("UTF8")) {
			return fmt.Errorf("the part declares the encoding %q; only UTF-8 is read", val)
		}
	}
}

// skipToEnd steps past the next end tag of the element named, with or
// without a prefix, keeping nothing on the way. It does not read what it
// steps over, so an end tag written inside a comment or a CDATA section
// would stop it early: what is read this way is checked against a full pass.
// ctx is asked at every windowful, and its cause is then what fail gives.
func (w *win) skipToEnd(ctx context.Context, name string) bool {
	pat := []byte(name + ">")
	// back is how far before the name its "</" and its prefix are looked for.
	const back = 64
	from := w.pos
	for {
		if ctx.Err() != nil {
			w.err = rowErr{context.Cause(ctx)}
			return false
		}
		for {
			i := bytes.Index(w.buf[from:w.end], pat)
			if i < 0 {
				break
			}
			at := from + i
			if endsInEndTag(w.buf[max(w.pos, at-back):at]) {
				w.pos = at + len(pat)
				return true
			}
			from = at + 1
		}
		if keep := back + len(pat); w.end-w.pos > keep {
			w.pos = w.end - keep
		}
		from = max(w.pos, w.end-len(pat)+1) - w.pos
		if !w.more() {
			return false
		}
		from += w.pos
	}
}

// endsInEndTag reports whether b ends in "</" or in "</" and a prefix.
func endsInEndTag(b []byte) bool {
	i := bytes.LastIndexByte(b, '<')
	if i < 0 || i+1 == len(b) || b[i+1] != '/' {
		return false
	}
	prefix := b[i+2:]
	if len(prefix) == 0 {
		return true
	}
	if prefix[len(prefix)-1] != ':' {
		return false
	}
	for _, c := range prefix[:len(prefix)-1] {
		if isSpace(c) || c == '>' || c == ':' || c == '/' {
			return false
		}
	}
	return true
}
