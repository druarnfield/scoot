// PROTOTYPE for issue #381. Throwaway code, not product code.

// Package xlsx is a prototype of scoot's own format reader for .xlsx and
// .xlsm workbooks (ADR 0027): from the zip to the cell, giving for each cell
// its stored value, its kind, its number format and its address, and for the
// workbook its date system, sheets, defined names, Excel tables, merged
// cells and hidden rows and columns.
//
// Nothing is read short and nothing is skipped: whatever the reader cannot
// follow fails, naming the workbook, the part and the place.
package xlsx

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strconv"
	"strings"

	kflate "github.com/klauspost/compress/flate"
)

// Limits on what a workbook may unpack to. Both are well above the design
// size (a sheet of 400,000 rows by 30 columns unpacks to about 0.5 GB).
type Limits struct {
	SheetBytes   uint64 // one sheet part, unpacked
	StringsBytes uint64 // the shared strings part, unpacked
	OtherBytes   uint64 // any other part scoot reads
}

var DefaultLimits = Limits{SheetBytes: 4 << 30, StringsBytes: 1 << 30, OtherBytes: 256 << 20}

type Options struct {
	Password string
	Limits   Limits
	// Decrypt opens an encrypted workbook. It is a seam so that this package
	// does not depend on the decryption while that is built last.
	Decrypt func(file []byte, password string) ([]byte, error)
	// StdInflate reads with Go's own inflate, not klauspost's. For timing.
	StdInflate bool
	// ViaXML reads the shared strings and the sheets through encoding/xml:
	// the reference reading of ADR 0027, for tests.
	ViaXML bool
}

// Error is every failure of the reader: it names the workbook and, where
// there is one, the part and the place in it.
type Error struct {
	File, Part, Place string
	Err               error
}

func (e *Error) Error() string {
	s := "workbook " + strconv.Quote(e.File)
	if e.Part != "" {
		s += ", part " + e.Part
	}
	if e.Place != "" {
		s += ", " + e.Place
	}
	return s + ": " + e.Err.Error()
}
func (e *Error) Unwrap() error { return e.Err }

// ErrEncrypted is wrapped when a workbook is encrypted and cannot be opened:
// no decryption was given, the password is wrong or none was declared.
var ErrEncrypted = errors.New("the workbook is encrypted")

type SheetKind uint8

const (
	Worksheet SheetKind = iota
	ChartSheet
	DialogSheet
	MacroSheet
	OtherSheet
)

func (k SheetKind) String() string {
	return [...]string{"worksheet", "chartsheet", "dialogsheet", "macrosheet", "other"}[k]
}

type Sheet struct {
	Name   string
	State  string // "visible", "hidden" or "veryHidden"
	Kind   SheetKind
	part   string
	Tables []Table // filled by Open
}

type Table struct {
	Name, DisplayName, Ref string
	HeaderRows, TotalsRows int
	Columns                []string
}

type DefinedName struct {
	Name   string
	Sheet  int // index of the sheet it is local to, or -1
	Hidden bool
	Refers string
}

type Book struct {
	File     string
	Date1904 bool
	Strict   bool // strict Open XML
	Sheets   []Sheet
	Names    []DefinedName

	z         *zip.Reader
	closer    io.Closer
	parts     map[string]*zip.File // by exact name
	lower     map[string][]*zip.File
	lim       Limits
	sst       sharedStrings
	hasStyles bool
	xfFmt     []int32          // cellXfs index → numFmtId
	custom    map[int32]string // numFmtId → format code, from the styles part
	fmtByXf   []string
	viaXML    bool
}

const cfbMagic = "\xD0\xCF\x11\xE0\xA1\xB1\x1A\xE1"

// Open reads everything of a workbook but its sheets' cells.
func Open(file string, o Options) (*Book, error) {
	b := &Book{File: file, lim: o.Limits, viaXML: o.ViaXML}
	if b.lim == (Limits{}) {
		b.lim = DefaultLimits
	}
	bad := func(err error) (*Book, error) {
		b.Close()
		var e *Error
		if errors.As(err, &e) {
			return nil, err
		}
		return nil, &Error{File: file, Err: err}
	}
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	b.closer = f
	st, err := f.Stat()
	if err != nil {
		return bad(err)
	}
	head := make([]byte, 8)
	n, _ := io.ReadFull(f, head)
	head = head[:n]
	var ra io.ReaderAt = f
	size := st.Size()
	switch {
	case size == 0:
		return bad(errors.New("the file is empty"))
	case string(head) == cfbMagic:
		if o.Decrypt == nil {
			return bad(fmt.Errorf("%w, and this build cannot decrypt", ErrEncrypted))
		}
		raw, err := os.ReadFile(file)
		if err != nil {
			return bad(err)
		}
		plain, err := o.Decrypt(raw, o.Password)
		if err != nil {
			return bad(fmt.Errorf("%w: %w", ErrEncrypted, err))
		}
		ra, size = bytes.NewReader(plain), int64(len(plain))
	case !bytes.HasPrefix(head, []byte("PK")):
		what := "it does not begin as a zip file does"
		if t := bytes.TrimLeft(head, " \t\r\n\xEF\xBB\xBF"); len(t) > 0 && t[0] == '<' {
			what = "it begins as a web page or an XML file does"
		}
		return bad(fmt.Errorf("not a workbook: %s", what))
	}
	if b.z, err = zip.NewReader(ra, size); err != nil {
		return bad(fmt.Errorf("the zip has no readable directory, so the file is cut short or is not a workbook: %w", err))
	}
	if !o.StdInflate {
		b.z.RegisterDecompressor(zip.Deflate, func(r io.Reader) io.ReadCloser { return kflate.NewReader(r) })
	}
	b.parts, b.lower = map[string]*zip.File{}, map[string][]*zip.File{}
	for _, zf := range b.z.File {
		name := strings.TrimPrefix(strings.ReplaceAll(zf.Name, `\`, "/"), "/")
		if _, dup := b.parts[name]; dup {
			return bad(fmt.Errorf("the zip holds two parts named %s", name))
		}
		b.parts[name] = zf
		b.lower[strings.ToLower(name)] = append(b.lower[strings.ToLower(name)], zf)
	}
	if err := b.readWorkbook(); err != nil {
		return bad(err)
	}
	return b, nil
}

func (b *Book) Close() error {
	if b.closer != nil {
		return b.closer.Close()
	}
	return nil
}

func (b *Book) errAt(part, place string, err error) error {
	var e *Error
	if errors.As(err, &e) {
		return err
	}
	return &Error{File: b.File, Part: part, Place: place, Err: err}
}

// find gives a part by name, whatever the case of its letters.
func (b *Book) find(name string) (*zip.File, error) {
	if zf, ok := b.parts[name]; ok {
		return zf, nil
	}
	switch l := b.lower[strings.ToLower(name)]; len(l) {
	case 0:
		return nil, b.errAt(name, "", errors.New("the part is not in the zip"))
	case 1:
		return l[0], nil
	}
	return nil, b.errAt(name, "", errors.New("several parts have this name in other cases, and none exactly"))
}

func (b *Book) has(name string) bool {
	_, ok := b.parts[name]
	return ok || len(b.lower[strings.ToLower(name)]) == 1
}

// open gives a part's bytes, refusing one that would unpack past limit. The
// declared size is a true bound: archive/zip stops a part that inflates past
// it, and fails one whose checksum does not match when its end is reached.
func (b *Book) open(name string, limit uint64, what string) (io.ReadCloser, error) {
	zf, err := b.find(name)
	if err != nil {
		return nil, err
	}
	if zf.UncompressedSize64 > limit {
		return nil, b.errAt(name, "", fmt.Errorf("%s would unpack to %d bytes, over the limit of %d", what, zf.UncompressedSize64, limit))
	}
	rc, err := zf.Open()
	if err != nil {
		return nil, b.errAt(name, "", err)
	}
	return rc, nil
}

// Verify reads every part of the zip to its end, which checks each part's
// checksum, and reads nothing else from them.
func (b *Book) Verify() error {
	buf := make([]byte, 256<<10)
	for _, zf := range b.z.File {
		rc, err := zf.Open()
		if err != nil {
			return b.errAt(zf.Name, "", err)
		}
		_, err = io.CopyBuffer(io.Discard, struct{ io.Reader }{rc}, buf)
		rc.Close()
		if err != nil {
			return b.errAt(zf.Name, "", err)
		}
	}
	return nil
}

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
		if string(name) == want {
			out, err := appendAttr(nil, val)
			return string(out), true, err
		}
	}
}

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

// walk reads a small part whole: start is called for each element and text
// for the character data of the element it returned true for. It checks
// that every element is closed by its own end tag and that the part ends
// with its root closed.
//
// Markup compatibility is followed as a reader that knows no extension
// must: an AlternateContent and its Fallback are looked through as if they
// were not there, and a Choice is stepped over with all it holds.
func walk(r io.Reader, start func(e element) (wantText bool, err error), text func(e element, t []byte) error) error {
	const (
		normal = iota
		through
		skipped
	)
	type frame struct {
		raw  []byte // the element's name as written, prefix included
		kind int
	}
	w := newWin(r)
	var path []string
	var open []frame
	var cur []byte
	var lastCR, want, rooted bool
	skipping := 0
	for {
		t, more, ok := w.text()
		if want {
			var err error
			if cur, err = appendText(cur, t, &lastCR); err != nil {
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
			if len(open) > 0 {
				return fmt.Errorf("the part ends before </%s>", open[len(open)-1].raw)
			}
			if !rooted {
				return errors.New("the part holds no element")
			}
			return nil
		}
		tg, kind, err := w.tag()
		if err != nil {
			return err
		}
		if kind == tagSkip {
			continue
		}
		if kind == tagCDATA {
			if want {
				cur = append(cur, tg...)
			}
			continue
		}
		name, attrs, end, self := splitTag(tg)
		if end {
			full := bytes.TrimRight(tg[1:], " \t\r\n")
			if len(open) == 0 || !bytes.Equal(full, open[len(open)-1].raw) {
				return fmt.Errorf("</%s> closes nothing that is open", full)
			}
			f := open[len(open)-1]
			open = open[:len(open)-1]
			switch f.kind {
			case skipped:
				skipping--
			case normal:
				if want {
					if err := text(element{path: path}, cur); err != nil {
						return err
					}
					want = false
				}
				path = path[:len(path)-1]
			}
			continue
		}
		if len(open) == 0 && rooted {
			return errors.New("a second root element")
		}
		rooted = true
		full := bytes.TrimRight(tg[:len(tg)-len(attrs)-b2i(self)], " \t\r\n")
		fk := normal
		if skipping > 0 {
			fk = skipped
		} else if len(full) > len(name) { // only a prefixed element can be one of these
			switch string(name) {
			case "AlternateContent", "Fallback":
				fk = through
			case "Choice":
				fk = skipped
			}
		}
		if !self {
			open = append(open, frame{append([]byte(nil), full...), fk})
			if fk == skipped {
				skipping++
			}
		}
		if fk != normal {
			continue
		}
		want = false
		path = append(path, string(name))
		e := element{path: path, attrs: attrs}
		wt, err := start(e)
		if err != nil {
			return err
		}
		if self {
			if wt && text != nil {
				if err := text(e, nil); err != nil {
					return err
				}
			}
			path = path[:len(path)-1]
			continue
		}
		if wt {
			want, cur, lastCR = true, cur[:0], false
		}
	}
}

type rel struct {
	typ, target string
	external    bool
}

// rels reads the relationships of a part ("" for the package's own).
func (b *Book) rels(of string) (map[string]rel, error) {
	dir, base := path.Split(of)
	name := dir + "_rels/" + base + ".rels"
	out := map[string]rel{}
	if !b.has(name) {
		return out, nil
	}
	rc, err := b.open(name, b.lim.OtherBytes, "the relationships")
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	err = walk(rc, func(e element) (bool, error) {
		if !e.is("Relationships", "Relationship") {
			return false, nil
		}
		id, _, err := e.attr("Id")
		if err != nil {
			return false, err
		}
		typ, _, _ := e.attr("Type")
		target, _, _ := e.attr("Target")
		mode, _, _ := e.attr("TargetMode")
		r := rel{typ: typ, target: target, external: mode == "External"}
		if !r.external {
			if strings.HasPrefix(target, "/") {
				r.target = path.Clean(target)[1:]
			} else {
				r.target = path.Clean(dir + target)
			}
		}
		if _, dup := out[id]; dup {
			return false, fmt.Errorf("two relationships with the Id %q", id)
		}
		out[id] = r
		return false, nil
	}, nil)
	if err != nil {
		return nil, b.errAt(name, "", err)
	}
	return out, nil
}

func isType(r rel, suffix string) bool {
	return !r.external && strings.HasSuffix(r.typ, "/relationships/"+suffix)
}

func truthy(s string) bool { return s == "1" || s == "true" || s == "on" }

func (b *Book) readWorkbook() error {
	root, err := b.rels("")
	if err != nil {
		return err
	}
	var main string
	for _, r := range root {
		if isType(r, "officeDocument") {
			if main != "" && main != r.target {
				return b.errAt("_rels/.rels", "", errors.New("the package names two workbook parts"))
			}
			main = r.target
		}
	}
	if main == "" {
		return b.errAt("_rels/.rels", "", errors.New("not a workbook: the package names no workbook part"))
	}
	wrels, err := b.rels(main)
	if err != nil {
		return err
	}
	rc, err := b.open(main, b.lim.OtherBytes, "the workbook part")
	if err != nil {
		return err
	}
	defer rc.Close()
	sawRoot := false
	err = walk(rc, func(e element) (bool, error) {
		switch {
		case len(e.path) == 1:
			if e.path[0] != "workbook" {
				return false, fmt.Errorf("not a workbook: the root element is <%s>", e.path[0])
			}
			sawRoot = true
			b.Strict = bytes.Contains(e.attrs, []byte(`"http://purl.oclc.org/ooxml/spreadsheetml/main"`))
			if !b.Strict && !bytes.Contains(e.attrs, []byte(`"http://schemas.openxmlformats.org/spreadsheetml/2006/main"`)) {
				return false, errors.New("not a workbook this reader knows: <workbook> is in neither of the two Open XML namespaces")
			}
		case e.is("workbook", "workbookPr"):
			v, _, err := e.attr("date1904")
			if err != nil {
				return false, err
			}
			b.Date1904 = truthy(v)
		case e.is("workbook", "sheets", "sheet"):
			name, ok, err := e.attr("name")
			if err != nil {
				return false, err
			}
			if !ok {
				return false, fmt.Errorf("sheet %d has no name", len(b.Sheets)+1)
			}
			state, ok, _ := e.attr("state")
			if !ok {
				state = "visible"
			}
			id, _, _ := e.attr("r:id")
			if id == "" { // a prefix other than r: is allowed; take any attribute named id but sheetId
				id, _, _ = e.attr("id")
			}
			r, ok := wrels[id]
			if !ok {
				return false, fmt.Errorf("sheet %q: no relationship %q", name, id)
			}
			s := Sheet{Name: name, State: state, part: r.target, Kind: OtherSheet}
			switch {
			case isType(r, "worksheet"):
				s.Kind = Worksheet
			case isType(r, "chartsheet"):
				s.Kind = ChartSheet
			case isType(r, "dialogsheet"):
				s.Kind = DialogSheet
			case strings.HasSuffix(strings.ToLower(r.typ), "macrosheet"):
				s.Kind = MacroSheet
			}
			b.Sheets = append(b.Sheets, s)
		case e.is("workbook", "definedNames", "definedName"):
			name, _, err := e.attr("name")
			if err != nil {
				return false, err
			}
			d := DefinedName{Name: name, Sheet: -1}
			if v, ok, _ := e.attr("localSheetId"); ok {
				n, err := strconv.Atoi(v)
				if err != nil || n < 0 {
					return false, fmt.Errorf("defined name %q: localSheetId %q is not a number", name, v)
				}
				d.Sheet = n
			}
			h, _, _ := e.attr("hidden")
			d.Hidden = truthy(h)
			b.Names = append(b.Names, d)
			return true, nil
		}
		return false, nil
	}, func(e element, t []byte) error {
		b.Names[len(b.Names)-1].Refers = string(t)
		return nil
	})
	if err != nil {
		return b.errAt(main, "", err)
	}
	if !sawRoot {
		return b.errAt(main, "", errors.New("no <workbook>"))
	}
	for _, d := range b.Names {
		if d.Sheet >= len(b.Sheets) {
			return b.errAt(main, "", fmt.Errorf("defined name %q is local to sheet %d of %d", d.Name, d.Sheet+1, len(b.Sheets)))
		}
	}
	var sstPart, stylePart string
	for _, r := range wrels {
		switch {
		case isType(r, "sharedStrings"):
			if sstPart != "" && sstPart != r.target {
				return b.errAt(main, "", errors.New("the workbook names two shared string parts"))
			}
			sstPart = r.target
		case isType(r, "styles"):
			if stylePart != "" && stylePart != r.target {
				return b.errAt(main, "", errors.New("the workbook names two style parts"))
			}
			stylePart = r.target
		}
	}
	if stylePart != "" && b.has(stylePart) {
		if err := b.readStyles(stylePart); err != nil {
			return err
		}
	}
	if sstPart != "" && b.has(sstPart) {
		rc, err := b.open(sstPart, b.lim.StringsBytes, "the shared strings")
		if err != nil {
			return err
		}
		if b.viaXML {
			err = b.sst.loadXML(rc)
		} else {
			err = b.sst.load(rc)
		}
		rc.Close()
		if err != nil {
			return b.errAt(sstPart, "", err)
		}
	}
	for i := range b.Sheets {
		if b.Sheets[i].Kind != Worksheet {
			continue
		}
		srels, err := b.rels(b.Sheets[i].part)
		if err != nil {
			return err
		}
		for _, r := range srels {
			if isType(r, "table") {
				t, err := b.readTable(r.target)
				if err != nil {
					return err
				}
				b.Sheets[i].Tables = append(b.Sheets[i].Tables, t)
			}
		}
	}
	return nil
}

func (b *Book) readStyles(part string) error {
	rc, err := b.open(part, b.lim.OtherBytes, "the styles")
	if err != nil {
		return err
	}
	defer rc.Close()
	b.custom = map[int32]string{}
	b.hasStyles = true
	err = walk(rc, func(e element) (bool, error) {
		switch {
		case e.is("styleSheet", "numFmts", "numFmt"):
			id, _, err := e.attr("numFmtId")
			if err != nil {
				return false, err
			}
			n, err := strconv.Atoi(id)
			if err != nil {
				return false, fmt.Errorf("a number format's numFmtId %q is not a number", id)
			}
			code, _, _ := e.attr("formatCode")
			b.custom[int32(n)] = code
		case e.is("styleSheet", "cellXfs", "xf"):
			id, ok, err := e.attr("numFmtId")
			if err != nil {
				return false, err
			}
			n := 0
			if ok {
				if n, err = strconv.Atoi(id); err != nil || n < 0 {
					return false, fmt.Errorf("style %d: numFmtId %q is not a number", len(b.xfFmt), id)
				}
			}
			b.xfFmt = append(b.xfFmt, int32(n))
		}
		return false, nil
	}, nil)
	if err != nil {
		return b.errAt(part, "", err)
	}
	b.fmtByXf = make([]string, len(b.xfFmt))
	for i, id := range b.xfFmt {
		b.fmtByXf[i] = b.formatOf(id)
	}
	return nil
}

func (b *Book) formatOf(id int32) string {
	if c, ok := b.custom[id]; ok {
		return c
	}
	if c, ok := builtinFormats[id]; ok {
		return c
	}
	return "builtin:" + strconv.Itoa(int(id))
}

// Format gives the number format code of a cell's style. A cell with no
// style, or a workbook with no styles part, is "General".
func (b *Book) Format(style int32) string {
	if style < 0 || !b.hasStyles {
		return "General"
	}
	return b.fmtByXf[style]
}

// builtinFormats are the codes ECMA-376 18.8.30 lists for the ids a styles
// part need not define, with the United States readings of 5 to 8 and 41 to
// 44 that every writer assumes. Any other id comes out as "builtin:N".
var builtinFormats = map[int32]string{
	0: "General", 1: "0", 2: "0.00", 3: "#,##0", 4: "#,##0.00",
	5: `"$"#,##0_);("$"#,##0)`, 6: `"$"#,##0_);[Red]("$"#,##0)`,
	7: `"$"#,##0.00_);("$"#,##0.00)`, 8: `"$"#,##0.00_);[Red]("$"#,##0.00)`,
	9: "0%", 10: "0.00%", 11: "0.00E+00", 12: "# ?/?", 13: "# ??/??",
	14: "mm-dd-yy", 15: "d-mmm-yy", 16: "d-mmm", 17: "mmm-yy", 18: "h:mm AM/PM",
	19: "h:mm:ss AM/PM", 20: "h:mm", 21: "h:mm:ss", 22: "m/d/yy h:mm",
	37: "#,##0 ;(#,##0)", 38: "#,##0 ;[Red](#,##0)", 39: "#,##0.00;(#,##0.00)", 40: "#,##0.00;[Red](#,##0.00)",
	41: `_(* #,##0_);_(* \(#,##0\);_(* "-"_);_(@_)`, 42: `_("$"* #,##0_);_("$"* \(#,##0\);_("$"* "-"_);_(@_)`,
	43: `_(* #,##0.00_);_(* \(#,##0.00\);_(* "-"??_);_(@_)`, 44: `_("$"* #,##0.00_);_("$"* \(#,##0.00\);_("$"* "-"??_);_(@_)`,
	45: "mm:ss", 46: "[h]:mm:ss", 47: "mmss.0", 48: "##0.0E+0", 49: "@",
}

func (b *Book) readTable(part string) (Table, error) {
	var t Table
	rc, err := b.open(part, b.lim.OtherBytes, "a table")
	if err != nil {
		return t, err
	}
	defer rc.Close()
	t.HeaderRows = 1
	err = walk(rc, func(e element) (bool, error) {
		switch {
		case len(e.path) == 1 && e.path[0] == "table":
			var err error
			if t.Name, _, err = e.attr("name"); err != nil {
				return false, err
			}
			t.DisplayName, _, _ = e.attr("displayName")
			t.Ref, _, _ = e.attr("ref")
			for _, a := range []struct {
				name string
				into *int
			}{{"headerRowCount", &t.HeaderRows}, {"totalsRowCount", &t.TotalsRows}} {
				if v, ok, _ := e.attr(a.name); ok {
					n, err := strconv.Atoi(v)
					if err != nil || n < 0 {
						return false, fmt.Errorf("%s %q is not a number", a.name, v)
					}
					*a.into = n
				}
			}
			if _, _, err := parseRange(t.Ref); err != nil {
				return false, fmt.Errorf("the table's ref: %w", err)
			}
		case e.is("table", "tableColumns", "tableColumn"):
			n, _, err := e.attr("name")
			if err != nil {
				return false, err
			}
			if hasEscape([]byte(n)) {
				n = string(decodeEscapes([]byte(n)))
			}
			t.Columns = append(t.Columns, n)
		}
		return false, nil
	}, nil)
	if err != nil {
		return t, b.errAt(part, "", err)
	}
	if t.Ref == "" {
		return t, b.errAt(part, "", errors.New("no <table> with a ref"))
	}
	return t, nil
}
