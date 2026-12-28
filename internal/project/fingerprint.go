package project

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/druarnfield/scoot/internal/definition"
)

// DeclarationFingerprint is the fingerprint of the pipeline's declaration: 64
// lower-case hexadecimal characters that change when the text of one of the
// pipeline's files does. It means something only in a project without
// problems.
//
// THE METHOD NEVER CHANGES. Runs already recorded hold what it returned, and
// a change would make every declaration look edited.
//
// It is the SHA-256 of these texts, those the pipeline has, in this order:
//
//	pipeline_file           the pipeline file
//	query_file              its query_file
//	values_statement_file   the query_file of its chunks
//
// each written as its name above, one space, its length in bytes in decimal,
// one LF, and then the text itself, with nothing between or after them. The
// text is the file's UTF-8 bytes, with one byte order mark at the start taken
// off and each CR LF replaced by LF; any other CR stays.
//
// So no name or path of a file is in it, but for what a file says itself, and
// nothing of the source or the environment. docs/maintainers/
// changing-the-records.md gives the same format, with how to work it out by
// hand.
func (p *Pipeline) DeclarationFingerprint() string {
	hash := sha256.New()
	add := func(name, text string) {
		text = strings.ReplaceAll(text, "\r\n", "\n")
		fmt.Fprintf(hash, "%s %d\n%s", name, len(text), text)
	}
	add("pipeline_file", p.text)
	if p.File.Has("query_file") {
		add("query_file", p.SQL)
	}
	if chunks := p.File.Chunks; chunks != nil && chunks.Has("query_file") {
		add("values_statement_file", p.ValuesStatement)
	}
	return hex.EncodeToString(hash.Sum(nil))
}

// QuerySHA256 is the SHA-256 of the text of the pipeline's query, as 64
// lower-case hexadecimal characters: what the record of a watermark holds of
// the query it was read with. The text is treated as DeclarationFingerprint
// treats it, so one byte order mark and the line endings count for nothing and
// an edited comment does. Recorded watermarks hold what it returned, so the
// method never changes either.
func (p *Pipeline) QuerySHA256() string {
	sum := sha256.Sum256([]byte(strings.ReplaceAll(p.SQL, "\r\n", "\n")))
	return hex.EncodeToString(sum[:])
}

// ReadingSHA256 is the hash of how a pipeline reads its data files (file
// sources spec #394, section 14): the format and each column the pipeline
// declares, with its type and whether it may be NULL, and every key of the
// format's block and of a column's entry that is not at its default. The
// record beside a target's list of loaded files holds it, so that a later
// run can tell that the loaded files were read another way. It is the
// SHA-256, as 64 lower-case hexadecimal characters, of one line for each,
// each ended by a line feed, with one tab between the parts:
//
//	format  the format
//	block   the name of a key of the format's block, its value as JSON
//	column  the column's name, its type as written, "null" or "not null"
//	key     the name of a key of the column above, its value as JSON
//
// The keys come in the order they are added below, the block's after the
// format and a column's after its column. The data's columns come first, as
// listed, then the name parts, in the pattern's order, and then the from:
// columns, as listed. A name part that is what it is with no entry has no
// line, and a from: column whose entry gives no type has the one it gets. A
// column of a Parquet file that declares no type has an empty one, and a
// Parquet pipeline that lists no column has no line for the data's.
// docs/maintainers/changing-the-records.md gives the same. A key that changes
// how a file is read is a further line here.
func (p *Pipeline) ReadingSHA256() string {
	var text strings.Builder
	text.WriteString("format\t" + p.File.Format + "\n")
	p.readingOfBlock(readingKeys{&text, "block"})
	column := func(name, typ string, nullable bool) readingKeys {
		null := "not null"
		if nullable {
			null = "null"
		}
		text.WriteString("column\t" + name + "\t" + typ + "\t" + null + "\n")
		return readingKeys{&text, "key"}
	}
	for _, c := range p.FileColumns() {
		c.readingOfEntry(column(c.Name, c.Type, c.Nullable))
	}
	for _, c := range p.NamePartColumns() {
		if c.Type != definition.NamePartType || !c.Nullable {
			column(c.Name, c.Type, c.Nullable).text("format", c.Format)
		}
	}
	for _, c := range p.SheetPartColumns() {
		column(c.Name, c.Type, c.Nullable).text("format", c.Format)
	}
	for _, c := range p.FromColumns() {
		column(c.Name, c.Type, c.Nullable).text("from", c.From)
	}
	sum := sha256.Sum256([]byte(text.String()))
	return hex.EncodeToString(sum[:])
}

// readingOfBlock writes the keys of the format's block. A default that is
// written out reads no other way than one left out, so neither has a line.
func (p *Pipeline) readingOfBlock(to readingKeys) {
	d, b := p.CSVKeys(), p.FileBlock()
	unless := func(byDefault, value string) string {
		if value == byDefault {
			return ""
		}
		return value
	}
	quote := cmp.Or(d.Quote, `"`)
	to.text("delimiter", unless(",", d.Delimiter))
	if d.NoQuote {
		to.text("quote", noQuoteWord)
	} else {
		to.text("quote", unless(`"`, quote))
	}
	to.text("escape", unless(quote, d.Escape))
	if d.NoHeader {
		to.add("header_rows", 0)
	}
	if d.SkipRows != 0 {
		to.add("skip_rows", d.SkipRows)
	}
	to.text("encoding", unless(encodings[0], d.Encoding))
	sheet := p.SheetTable()
	to.text("sheet", sheet.Sheet)
	to.text("sheets", sheet.Sheets)
	to.text("excel_table", sheet.ExcelTable)
	to.text("named_range", sheet.NamedRange)
	to.text("range", sheet.Range)
	if sheet.NoHeader || sheet.HeaderRows > 1 {
		to.add("header_rows", sheet.HeaderRows)
	}
	to.list("every_row_has", sheet.EveryRowHas)
	if len(sheet.DropRows) > 0 {
		to.list("drop_rows", sheet.DropRows)
	}
	to.text("ends_at", sheet.EndsAt)
	if sheet.EndsAtBlankRow {
		to.add("ends_at_blank_row", true)
	}
	to.text("decimal_mark", unless(".", b.DecimalMark))
	to.text("thousands_mark", b.ThousandsMark)
	for _, l := range []struct {
		key   string
		value []string
	}{{"negative", b.Negative}, {"symbols", b.Symbols}, {"formats", b.Formats}, {"null_words", b.NullWords}} {
		if len(l.value) > 0 {
			to.list(l.key, l.value)
		}
	}
	to.text("short_date", b.ShortDate)
}

// readingOfEntry writes the keys of an entry of columns. A mark or a list it
// gives replaces the block's, so one that is the default, or empty, still
// says something and has its line.
func (c FileColumn) readingOfEntry(to readingKeys) {
	to.list("header", c.Header)
	if c.Position != 0 {
		to.add("column", c.Position)
	}
	if c.Optional {
		to.add("optional", true)
	}
	if c.FillDown {
		to.add("fill_down", true)
	}
	to.text("heading_in", c.HeadingIn)
	to.text("like", c.Like)
	to.text("right_of", c.RightOf)
	to.text("decimal_mark", c.Keys.DecimalMark)
	to.text("thousands_mark", c.Keys.ThousandsMark)
	to.list("negative", c.Keys.Negative)
	to.list("symbols", c.Keys.Symbols)
	if c.Keys.Percent {
		to.add("percent", true)
	}
	to.text("duration", c.Keys.Duration)
	to.list("formats", c.Keys.Formats)
	to.list("yes", c.Keys.Yes)
	to.list("no", c.Keys.No)
	if c.Keys.NoSerials {
		to.add("serials", false)
	}
	to.text("short_date", c.Keys.ShortDate)
}

// readingKeys writes the lines of ReadingSHA256 for the keys of one mapping.
type readingKeys struct {
	to   *strings.Builder
	line string
}

// add writes a key's line. JSON keeps any character of a value, a tab or a
// line break too, apart from the lines and their parts.
func (k readingKeys) add(key string, value any) {
	k.to.WriteString(k.line + "\t" + key + "\t")
	out := json.NewEncoder(k.to)
	out.SetEscapeHTML(false)
	// It ends the line. A text, a number, true and a list of texts always
	// encode.
	_ = out.Encode(value)
}

// text writes a key whose value is a text, unless it is empty.
func (k readingKeys) text(key, value string) {
	if value != "" {
		k.add(key, value)
	}
}

// list writes a key whose value is a list, unless it was not given.
func (k readingKeys) list(key string, value []string) {
	if value != nil {
		k.add(key, value)
	}
}
