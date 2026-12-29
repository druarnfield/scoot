package workbook

// parts.go: the parts of a workbook beside its cells: the relationships
// that name every other part, the workbook part, the styles and the tables.
// A part is opened only when a relationship of a type the reader uses names
// it, so a macro's part is never opened.

import (
	"bytes"
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"
)

type rel struct {
	typ, target string
	external    bool
}

// isType reports whether a relationship is of one of the types the reader
// uses. The type's last word is the same in the transitional and the
// strict namespaces.
func (r rel) isType(word string) bool {
	return !r.external && strings.HasSuffix(r.typ, "/relationships/"+word)
}

// small reads one of the small parts whole.
func (b *Book) small(name, what string, start func(e element) (bool, error), text func(e element, t []byte) error) error {
	r, err := b.open(name, otherPartLimit, what)
	if err == nil {
		err = walk(r, start, text)
	}
	return err
}

// rels reads the relationships of a part ("" for the package's own), by
// their Ids. A part with no relationships part has none.
func (b *Book) rels(of string) (map[string]rel, error) {
	dir, base := path.Split(of)
	name := dir + "_rels/" + base + ".rels"
	out := map[string]rel{}
	if !b.has(name) {
		return out, nil
	}
	err := b.small(name, "the relationships", func(e element) (bool, error) {
		if !e.is("Relationships", "Relationship") {
			return false, nil
		}
		id, _, err := e.attr("Id")
		if err != nil {
			return false, err
		}
		var r rel
		var mode string
		for _, a := range []struct {
			name string
			into *string
		}{{"Type", &r.typ}, {"Target", &r.target}, {"TargetMode", &mode}} {
			if *a.into, _, err = e.attr(a.name); err != nil {
				return false, err
			}
		}
		if r.external = mode == "External"; !r.external {
			if strings.HasPrefix(r.target, "/") {
				r.target = path.Clean(r.target)[1:]
			} else {
				r.target = path.Clean(dir + r.target)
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

// only gives the one part that relationships of a type name, or "" where
// none does.
func only(rels map[string]rel, word, what string) (string, error) {
	var target string
	for _, r := range rels {
		if r.isType(word) {
			if target != "" && target != r.target {
				return "", fmt.Errorf("two parts are named as %s", what)
			}
			target = r.target
		}
	}
	return target, nil
}

func (b *Book) readWorkbook() error {
	root, err := b.rels("")
	if err != nil {
		return err
	}
	main, err := only(root, "officeDocument", "the workbook part")
	if err != nil {
		return b.errAt("_rels/.rels", "", err)
	}
	switch {
	case main == "":
		return b.errAt("_rels/.rels", "", fmt.Errorf("%w: the package names no workbook part", ErrNotWorkbook))
	case strings.HasSuffix(strings.ToLower(main), ".bin"):
		return b.errAt(main, "", fmt.Errorf("%w scoot reads: it is an .xlsb workbook under another name, and only .xlsx and .xlsm are read", ErrNotWorkbook))
	}
	wrels, err := b.rels(main)
	if err != nil {
		return err
	}
	if err := b.small(main, "the workbook part", func(e element) (bool, error) { return b.workbookElement(e, wrels) }, func(e element, t []byte) error {
		b.Names[len(b.Names)-1].Refers = string(t)
		return nil
	}); err != nil {
		return b.errAt(main, "", err)
	}
	for _, d := range b.Names {
		if d.Sheet >= len(b.Sheets) {
			return b.errAt(main, "", fmt.Errorf("the defined name %q is local to sheet %d of %d", d.Name, d.Sheet+1, len(b.Sheets)))
		}
	}
	stylePart, err := only(wrels, "styles", "the styles")
	if err != nil {
		return b.errAt(main, "", err)
	}
	if stylePart != "" {
		if err := b.readStyles(stylePart); err != nil {
			return b.errAt(stylePart, "", err)
		}
	}
	sstPart, err := only(wrels, "sharedStrings", "the shared strings")
	if err != nil {
		return b.errAt(main, "", err)
	}
	if sstPart != "" {
		r, err := b.open(sstPart, b.lim.SharedStrings, "the shared strings")
		if err != nil {
			return b.errAt(sstPart, "", err)
		}
		if err := b.how.strings(r, &b.sst); err != nil {
			return b.errAt(sstPart, b.sst.place(), err)
		}
	}
	return b.readTables()
}

// workbookElement takes what the reader uses of the workbook part.
func (b *Book) workbookElement(e element, wrels map[string]rel) (wantText bool, err error) {
	switch {
	case len(e.path) == 1:
		if e.path[0] != "workbook" {
			return false, fmt.Errorf("%w: the root element is <%s>", ErrNotWorkbook, e.path[0])
		}
		b.Strict = bytes.Contains(e.attrs, []byte(`"http://purl.oclc.org/ooxml/spreadsheetml/main"`))
		if !b.Strict && !bytes.Contains(e.attrs, []byte(`"http://schemas.openxmlformats.org/spreadsheetml/2006/main"`)) {
			return false, fmt.Errorf("%w this reader knows: <workbook> is in neither of the two Open XML namespaces", ErrNotWorkbook)
		}
	case e.is("workbook", "workbookPr"):
		v, _, err := e.attr("date1904")
		b.Date1904 = truthy(v)
		return false, err
	case e.is("workbook", "sheets", "sheet"):
		return false, b.sheetElement(e, wrels)
	case e.is("workbook", "definedNames", "definedName"):
		name, _, err := e.attr("name")
		if err != nil {
			return false, err
		}
		d := DefinedName{Name: name}
		if d.Sheet, err = e.number("localSheetId", -1); err != nil {
			return false, err
		}
		h, _, err := e.attr("hidden")
		d.Hidden = truthy(h)
		b.Names = append(b.Names, d)
		return true, err
	}
	return false, nil
}

func (b *Book) sheetElement(e element, wrels map[string]rel) error {
	name, ok, err := e.attr("name")
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("sheet %d has no name", len(b.Sheets)+1)
	}
	state, ok, err := e.attr("state")
	if err != nil {
		return err
	}
	if !ok {
		state = Visible
	}
	id, _, err := e.attr("r:id")
	if err == nil && id == "" { // a prefix other than r: is allowed
		id, _, err = e.attr("id")
	}
	if err != nil {
		return err
	}
	r, ok := wrels[id]
	if !ok {
		return fmt.Errorf("sheet %q: no relationship %q", name, id)
	}
	s := Sheet{Name: name, State: state, part: r.target, Kind: UnknownSheet}
	switch {
	case r.isType("worksheet"):
		s.Kind = SheetOfCells
	case r.isType("chartsheet"):
		s.Kind = ChartSheet
	case r.isType("dialogsheet"):
		s.Kind = DialogSheet
	case strings.HasSuffix(strings.ToLower(r.typ), "macrosheet"):
		s.Kind = MacroSheet
	}
	b.Sheets = append(b.Sheets, s)
	return nil
}

func (b *Book) readStyles(part string) error {
	custom := map[int]string{}
	var ids []int
	err := b.small(part, "the styles", func(e element) (bool, error) {
		switch {
		case e.is("styleSheet", "numFmts", "numFmt"):
			n, err := e.number("numFmtId", -1)
			if err != nil {
				return false, err
			}
			if n < 0 {
				return false, errors.New("a number format with no numFmtId")
			}
			code, _, err := e.attr("formatCode")
			if err != nil {
				return false, err
			}
			custom[n] = code
		case e.is("styleSheet", "cellXfs", "xf"):
			n, err := e.number("numFmtId", 0)
			if err != nil {
				return false, fmt.Errorf("style %d: %w", len(ids), err)
			}
			ids = append(ids, n)
		}
		return false, nil
	}, nil)
	if err != nil {
		return err
	}
	byID := map[int]*Format{}
	b.formats = make([]*Format, len(ids))
	for i, id := range ids {
		f, ok := byID[id]
		if !ok {
			f = &Format{ID: id, Code: builtinFormats[id]}
			if c, ok := custom[id]; ok {
				f.Code = c
			}
			byID[id] = f
		}
		b.formats[i] = f
	}
	return nil
}

// builtinFormats are the codes ECMA-376 18.8.30 lists for the ids a styles
// part need not define, with the United States readings of 5 to 8 and 41 to
// 44 that every writer assumes. Any other id has no code in every language.
var builtinFormats = map[int]string{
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

// readTables reads the Excel tables of every sheet that holds cells, each
// sheet's in the order of their names.
func (b *Book) readTables() error {
	for i := range b.Sheets {
		s := &b.Sheets[i]
		if s.Kind != SheetOfCells {
			continue
		}
		srels, err := b.rels(s.part)
		if err != nil {
			return err
		}
		for _, r := range srels {
			if !r.isType("table") {
				continue
			}
			t, err := b.readTable(r.target)
			if err != nil {
				return b.errIn(i, r.target, "", err)
			}
			s.Tables = append(s.Tables, t)
		}
		sort.Slice(s.Tables, func(x, y int) bool { return s.Tables[x].Name < s.Tables[y].Name })
	}
	return nil
}

func (b *Book) readTable(part string) (Table, error) {
	t := Table{HeaderRows: 1}
	seen := false
	err := b.small(part, "a table", func(e element) (bool, error) {
		switch {
		case len(e.path) == 1 && e.path[0] == "table":
			seen = true
			return false, t.read(e)
		case e.is("table", "tableColumns", "tableColumn"):
			n, _, err := e.attr("name")
			if err != nil {
				return false, err
			}
			t.Columns = append(t.Columns, string(decodeEscapes([]byte(n))))
		}
		return false, nil
	}, nil)
	if err == nil && !seen {
		err = errors.New("the part holds no <table>")
	}
	return t, err
}

// read takes a table's own attributes.
func (t *Table) read(e element) error {
	var ref string
	var err error
	for _, a := range []struct {
		name string
		into *string
	}{{"name", &t.Name}, {"displayName", &t.DisplayName}, {"ref", &ref}} {
		if *a.into, _, err = e.attr(a.name); err != nil {
			return err
		}
	}
	if t.HeaderRows, err = e.number("headerRowCount", 1); err != nil {
		return err
	}
	if t.TotalsRows, err = e.number("totalsRowCount", 0); err != nil {
		return err
	}
	if t.Ref, err = parseRange(ref); err != nil {
		return fmt.Errorf("the table's ref: %w", err)
	}
	return nil
}
