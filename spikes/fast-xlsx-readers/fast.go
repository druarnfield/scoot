package main

// fast.go: the rough tokenizer of tok.go with the techniques read in other
// libraries, one switch each, so that each can be timed. A measurement aid:
// it knows only the XML that spreadsheet writers emit.

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"strconv"
	"sync"

	kflate "github.com/klauspost/compress/flate"
)

type opts struct {
	kp      bool // inflate with klauspost/compress/flate
	ahead   bool // inflate on its own goroutine
	sstPar  bool // read the shared strings beside the sheet
	parse   bool // parse each number to a float64
	workers int  // tokenize blocks of whole rows on this many goroutines
}

func openZip(p string, o opts) (*zip.ReadCloser, error) {
	z, err := zip.OpenReader(p)
	if err != nil {
		return nil, err
	}
	if o.kp {
		z.RegisterDecompressor(zip.Deflate, func(r io.Reader) io.ReadCloser { return kflate.NewReader(r) })
	}
	return z, nil
}

// ahead reads from r on another goroutine into a ring of blocks.
type ahead struct {
	full, free chan []byte
	cur, whole []byte
	err        error
}

func newAhead(r io.Reader) io.Reader {
	a := &ahead{full: make(chan []byte, 8), free: make(chan []byte, 8)}
	for range 8 {
		a.free <- make([]byte, 128<<10)
	}
	go func() {
		defer close(a.full)
		for b := range a.free {
			n, err := io.ReadFull(r, b)
			if n > 0 {
				a.full <- b[:n]
			}
			if err != nil {
				if err != io.EOF && err != io.ErrUnexpectedEOF {
					a.err = err
				}
				// io.ReadFull turns an early end inside a block into
				// ErrUnexpectedEOF, which is also what a cut deflate stream
				// gives; the checksum reader of archive/zip is asked again.
				if err == io.ErrUnexpectedEOF {
					if _, e2 := r.Read(b[:1]); e2 != io.EOF {
						a.err = e2
					}
				}
				return
			}
		}
	}()
	return a
}

func (a *ahead) Read(p []byte) (int, error) {
	if len(a.cur) == 0 {
		if a.whole != nil {
			a.free <- a.whole[:cap(a.whole)]
			a.whole = nil
		}
		b, ok := <-a.full
		if !ok {
			if a.err != nil {
				return 0, a.err
			}
			return 0, io.EOF
		}
		a.whole, a.cur = b, b
	}
	n := copy(p, a.cur)
	a.cur = a.cur[n:]
	return n, nil
}

// win is a window over the XML. Unlike tok.go's scanner it slides, so a tag
// or a value is always one contiguous slice and nothing is copied out.
type win struct {
	r        io.Reader
	buf      []byte
	pos, end int
	err      error
}

const maxToken = 8 << 20 // a tag or a text longer than this is refused

var errTooLong = errors.New("a tag or a text is too long")

func newWin(r io.Reader) *win { return &win{r: r, buf: make([]byte, 256<<10)} }

// more keeps what is unread and reads on.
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
		if len(w.buf) >= maxToken {
			w.err = errTooLong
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
		if n > 0 || err != nil {
			return n > 0
		}
	}
}

// text gives the raw text up to the next '<' and steps past it.
func (w *win) text() ([]byte, bool) {
	off := 0
	for {
		if i := bytes.IndexByte(w.buf[w.pos+off:w.end], '<'); i >= 0 {
			t := w.buf[w.pos : w.pos+off+i]
			w.pos += off + i + 1
			return t, true
		}
		off = w.end - w.pos
		if !w.more() {
			return w.buf[w.pos:w.end], false
		}
	}
}

// tag gives what is between '<' and '>'.
func (w *win) tag() ([]byte, error) {
	var q byte
	off := 0
	if w.pos >= w.end && !w.more() {
		return nil, errEOFInTag
	}
	if w.buf[w.pos] == '!' {
		return nil, w.bang()
	}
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
				return b[:off], nil
			} else if c == '"' || c == '\'' {
				q = c
			}
		}
		if !w.more() {
			if w.err != io.EOF {
				return nil, w.err
			}
			return nil, errEOFInTag
		}
	}
}

var errBang = errors.New("CDATA or a DOCTYPE, which this rough reader does not take")

// bang steps past a comment, which may hold '<' and '>'.
func (w *win) bang() error {
	for w.end-w.pos < 3 && w.more() {
	}
	if !bytes.HasPrefix(w.buf[w.pos:w.end], []byte("!--")) {
		return errBang
	}
	off := 3
	for {
		if i := bytes.Index(w.buf[w.pos+off:w.end], []byte("-->")); i >= 0 {
			w.pos += off + i + 3
			return nil
		}
		off = max(3, w.end-w.pos-2)
		if !w.more() {
			return errEOFInTag
		}
	}
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

// tagName gives a tag's local name and where its attributes start.
func tagName(t []byte) (name []byte, rest []byte) {
	i := 0
	start := 0
	for ; i < len(t); i++ {
		c := t[i]
		if c == ':' {
			start = i + 1
		}
		if isSpace(c) || (c == '/' && i > 0) {
			break
		}
	}
	if start > 0 && t[0] == '/' { // keep the slash of a prefixed end tag
		t[start-1] = '/'
		start--
	}
	return t[start:i], t[i:]
}

// attr gives the next attribute and what follows it.
func attr(t []byte) (name, val, rest []byte) {
	i := 0
	for i < len(t) && isSpace(t[i]) {
		i++
	}
	s := i
	for i < len(t) && t[i] != '=' {
		i++
	}
	if i+1 >= len(t) {
		return nil, nil, nil
	}
	name = t[s:i]
	q := t[i+1]
	i += 2
	v := i
	for i < len(t) && t[i] != q {
		i++
	}
	if i >= len(t) {
		return nil, nil, nil
	}
	return name, t[v:i], t[i+1:]
}

// arena holds the shared strings end to end, in chunks, with an offset for
// each. The garbage collector sees a few large blocks and no pointers.
const chunkBits = 14

type chunk struct {
	data []byte
	off  [1<<chunkBits + 1]uint32
}

type arena struct {
	mu     sync.Mutex
	cond   *sync.Cond
	chunks []*chunk
	n      int
	done   bool
	err    error

	cur  *chunk
	curN int
}

// view is one reader's own sight of the arena, refreshed only when it runs out.
type view struct {
	a     *arena
	seen  []*chunk
	seenN int
}

func newArena() *arena { a := &arena{}; a.cond = sync.NewCond(&a.mu); return a }

func (a *arena) add(b []byte) {
	if a.cur == nil {
		a.cur = &chunk{}
	}
	a.cur.data = append(a.cur.data, b...)
	a.curN++
	a.cur.off[a.curN] = uint32(len(a.cur.data))
	if a.curN == 1<<chunkBits {
		a.flush()
	}
}

func (a *arena) flush() {
	if a.cur == nil {
		return
	}
	a.mu.Lock()
	a.chunks = append(a.chunks, a.cur)
	a.n += a.curN
	a.mu.Unlock()
	a.cond.Broadcast()
	a.cur, a.curN = nil, 0
}

func (a *arena) finish(err error) {
	a.flush()
	a.mu.Lock()
	a.done, a.err = true, err
	a.mu.Unlock()
	a.cond.Broadcast()
}

func (v *view) get(i int) ([]byte, error) {
	if a := v.a; i >= v.seenN {
		a.mu.Lock()
		for i >= a.n && !a.done {
			a.cond.Wait()
		}
		v.seen, v.seenN = a.chunks, a.n
		err := a.err
		a.mu.Unlock()
		if err != nil {
			return nil, err
		}
		if i >= v.seenN {
			return nil, fmt.Errorf("shared string %d of %d", i, v.seenN)
		}
	}
	c := v.seen[i>>chunkBits]
	j := i & (1<<chunkBits - 1)
	return c.data[c.off[j]:c.off[j+1]], nil
}

func (a *arena) load(r io.Reader) error {
	w := newWin(r)
	var cur []byte
	inT, inPh, sawEnd := false, false, false
	for {
		raw, ok := w.text()
		if inT && !inPh {
			if hasAmp(raw) {
				cur = unescape(cur, raw)
			} else {
				cur = append(cur, raw...)
			}
		}
		if !ok {
			if w.err != nil && w.err != io.EOF {
				return w.err
			}
			if !sawEnd {
				return errors.New("shared strings end before </sst>")
			}
			return nil
		}
		t, err := w.tag()
		if err != nil {
			return err
		}
		if len(t) == 0 {
			continue
		}
		self := t[len(t)-1] == '/'
		name, _ := tagName(t)
		switch string(name) {
		case "si":
			cur = cur[:0]
			if self {
				a.add(nil)
			}
		case "/si":
			a.add(cur)
		case "t":
			inT = !self
		case "/t":
			inT = false
		case "rPh":
			inPh = !self
		case "/rPh":
			inPh = false
		case "/sst":
			sawEnd = true
		}
	}
}

type emitB func(row, col int, v []byte)

func readFast(p string, o opts, e emitB) error {
	z, err := openZip(p, o)
	if err != nil {
		return err
	}
	defer z.Close()
	ar := newArena()
	loadSST := func() {
		f, err := findPart(&z.Reader, "xl/sharedStrings.xml")
		if err != nil {
			ar.finish(nil)
			return
		}
		rc, err := f.Open()
		if err != nil {
			ar.finish(err)
			return
		}
		defer rc.Close()
		ar.finish(ar.load(rc))
	}
	if o.sstPar {
		go loadSST()
	} else {
		loadSST()
	}
	part, err := sheetPart(&z.Reader, sheetName)
	if err != nil {
		return err
	}
	rc, err := part.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	var r io.Reader = rc
	if o.ahead {
		r = newAhead(rc)
	}
	if o.workers > 0 {
		return readBlocks(r, ar, o, e)
	}
	return readSheet(newWin(r), &view{a: ar}, o, true, e)
}

type cellRef struct {
	row, col int32
	v        []byte
}

type block struct {
	xml   []byte
	last  bool
	cells []cellRef
	err   error
	done  chan struct{}
}

var endRow = []byte("</row>")

// readBlocks cuts the sheet after a "</row>" into blocks of about 512 kB,
// tokenizes them side by side and gives their cells in order. It relies on
// every row having its number, as Excel writes.
func readBlocks(r io.Reader, ar *arena, o opts, e emitB) error {
	const size = 512 << 10
	order := make(chan *block, 2*o.workers)
	work := make(chan *block, 2*o.workers)
	free := make(chan *block, 4*o.workers)
	for range o.workers {
		go func() {
			v := &view{a: ar}
			for b := range work {
				w := &win{buf: b.xml, end: len(b.xml), err: io.EOF}
				b.err = readSheet(w, v, o, b.last, func(row, col int, val []byte) {
					b.cells = append(b.cells, cellRef{int32(row), int32(col), val})
				})
				close(b.done)
			}
		}()
	}
	go func() {
		defer close(order)
		defer close(work)
		var rest []byte
		for {
			var b *block
			select {
			case b = <-free:
			default:
				b = &block{xml: make([]byte, 0, size+size/4)}
			}
			b.xml, b.cells, b.err, b.done = append(b.xml[:0], rest...), b.cells[:0], nil, make(chan struct{})
			n := len(b.xml)
			b.xml = append(b.xml, make([]byte, size)...)
			m, err := io.ReadFull(r, b.xml[n:])
			b.xml = b.xml[:n+m]
			if err != nil {
				b.last = true
				if err != io.EOF && err != io.ErrUnexpectedEOF {
					b.err = err
				}
			} else if i := bytes.LastIndex(b.xml, endRow); i >= 0 {
				rest = append(rest[:0], b.xml[i+len(endRow):]...)
				b.xml = b.xml[:i+len(endRow)]
			} else {
				b.last, b.err = true, errTooLong
			}
			order <- b
			if b.err != nil {
				close(b.done)
				return
			}
			work <- b
			if b.last {
				return
			}
		}
	}()
	for b := range order {
		<-b.done
		for _, c := range b.cells {
			e(int(c.row), int(c.col), c.v)
		}
		if b.err != nil {
			return b.err
		}
		select {
		case free <- b:
		default:
		}
	}
	return nil
}

func atoi(b []byte) (int, bool) {
	n := 0
	if len(b) == 0 || len(b) > 18 {
		return 0, false
	}
	for _, c := range b {
		d := c - '0'
		if d > 9 {
			return 0, false
		}
		n = n*10 + int(d)
	}
	return n, true
}

// readSheet reads a whole sheet, or with last false a block of whole rows.
func readSheet(w *win, ar *view, o opts, last bool, e emitB) error {
	row, col := 0, 0
	shared, inline, sawEnd, inIsT := false, false, false, false
	var val []byte
	for {
		raw, ok := w.text()
		if inIsT {
			val = unescape(val, raw)
		}
		if !ok {
			if w.err != nil && w.err != io.EOF {
				return fmt.Errorf("sheet XML near row %d: %w", row, w.err)
			}
			if !sawEnd && last {
				return fmt.Errorf("sheet XML ends near row %d before </sheetData>", row)
			}
			return nil
		}
		t, err := w.tag()
		if err != nil {
			return fmt.Errorf("sheet XML near row %d: %w", row, err)
		}
		if len(t) == 0 {
			continue
		}
		name, rest := tagName(t)
		if len(name) == 1 {
			switch name[0] {
			case 'c':
				col++
				shared, inline = false, false
				val = val[:0]
				if o.workers > 0 {
					val = nil
				}
				for {
					var n, v []byte
					n, v, rest = attr(rest)
					if n == nil {
						break
					}
					if len(n) != 1 {
						continue
					}
					switch n[0] {
					case 'r':
						col = 0
						for _, c := range v {
							if c < 'A' {
								break
							}
							if col = col*26 + int(c-'A'+1); col > 16384 {
								return fmt.Errorf("row %d: a column past XFD: %q", row, v)
							}
						}
					case 't':
						shared = len(v) == 1 && v[0] == 's'
						inline = string(v) == "inlineStr"
					}
				}
			case 'v':
				if t[len(t)-1] == '/' || inline {
					continue
				}
				raw, ok := w.text()
				if !ok {
					continue
				}
				switch {
				case len(raw) == 0:
				case shared:
					i, ok := atoi(raw)
					if !ok {
						return fmt.Errorf("row %d column %d: bad shared string index %q", row, col, raw)
					}
					s, err := ar.get(i)
					if err != nil {
						return fmt.Errorf("row %d column %d: %w", row, col, err)
					}
					e(row, col, s)
				case hasAmp(raw):
					if o.workers > 0 {
						val = nil
					}
					val = unescape(val[:0], raw)
					e(row, col, val)
				default:
					if o.parse {
						f, ok := shortFloat(raw)
						if !ok {
							f, _ = strconv.ParseFloat(string(raw), 64)
						}
						sink += f
					}
					e(row, col, raw)
				}
				if _, err := w.tag(); err != nil { // the </v>
					return fmt.Errorf("sheet XML near row %d: %w", row, err)
				}
			case 't':
				inIsT = inline && t[len(t)-1] != '/'
			}
			continue
		}
		switch string(name) {
		case "/c":
			if inline && len(val) > 0 {
				e(row, col, val)
			}
		case "/t":
			inIsT = false
		case "row":
			row++
			col = 0
			for {
				var n, v []byte
				n, v, rest = attr(rest)
				if n == nil {
					break
				}
				if len(n) == 1 && n[0] == 'r' {
					if i, ok := atoi(v); ok {
						row = i
					}
				}
			}
		case "/sheetData":
			sawEnd = true
		case "sheetData":
			sawEnd = t[len(t)-1] == '/'
		}
	}
}

var sink float64

var pow10 = [...]float64{1, 1e1, 1e2, 1e3, 1e4, 1e5, 1e6, 1e7, 1e8, 1e9, 1e10, 1e11, 1e12, 1e13, 1e14, 1e15}

// shortFloat parses a plain number of up to 15 digits, for which one division
// of two exact float64 values is correctly rounded. Anything else is for
// strconv.
func shortFloat(b []byte) (float64, bool) {
	neg := len(b) > 0 && b[0] == '-'
	if neg {
		b = b[1:]
	}
	if len(b) == 0 || len(b) > 16 {
		return 0, false
	}
	var m uint64
	digits, frac, dot := 0, 0, false
	for _, c := range b {
		if d := c - '0'; d <= 9 {
			m = m*10 + uint64(d)
			digits++
			if dot {
				frac++
			}
		} else if c == '.' && !dot {
			dot = true
		} else {
			return 0, false
		}
	}
	if digits == 0 || digits > 15 {
		return 0, false
	}
	f := float64(m) / pow10[frac]
	if neg {
		f = -f
	}
	return f, true
}
