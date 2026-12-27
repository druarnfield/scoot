package project

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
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
// declares, with its type and whether it may be NULL. The record beside a
// target's list of loaded files holds it, so that a later run can tell that
// the loaded files were read another way. It is the SHA-256, as 64
// lower-case hexadecimal characters, of one line for each, each ended by a
// line feed: "format" and the format, then for each column, in the order
// the pipeline lists them, "column", its name, its type as written and
// "null" or "not null", with one tab between the parts. A key that changes
// how a file is read is a further line here.
//
// A pipeline of format excel adds, after those: "sheet" and the sheet key as
// written; "every_row_has", "drop_rows" and "null_words", each followed by
// its entries; "ends_at" and its text; "ends_at_blank_row" and true or
// false; "block" and the block's keys of the conversion; and for each column
// that gives a key of the conversion or is optional, "keys", its name,
// "optional" or "required", and its keys. A list is written with the count
// of its entries first, so that no entry can be taken for the next key, and
// a list that is not given as "-".
func (p *Pipeline) ReadingSHA256() string {
	var text strings.Builder
	text.WriteString("format\t" + p.File.Format + "\n")
	for _, c := range p.FileColumns() {
		null := "not null"
		if c.Nullable {
			null = "null"
		}
		text.WriteString("column\t" + c.Name + "\t" + c.Type + "\t" + null + "\n")
	}
	if p.File.Format == FormatExcel {
		p.sheetReading(&text)
	}
	sum := sha256.Sum256([]byte(text.String()))
	return hex.EncodeToString(sum[:])
}

// sheetReading writes the lines of ReadingSHA256 that a pipeline of format
// excel adds.
func (p *Pipeline) sheetReading(text *strings.Builder) {
	listed := func(list []string) string {
		if list == nil {
			return "-"
		}
		out := strconv.Itoa(len(list))
		for _, entry := range list {
			out += "\t" + strconv.Quote(entry)
		}
		return out
	}
	sheet, block := p.SheetTable(), p.FileBlock()
	fmt.Fprintf(text, "sheet\t%s\n", strconv.Quote(sheet.Sheet))
	fmt.Fprintf(text, "every_row_has\t%s\n", listed(sheet.EveryRowHas))
	fmt.Fprintf(text, "drop_rows\t%s\n", listed(sheet.DropRows))
	fmt.Fprintf(text, "ends_at\t%s\n", strconv.Quote(sheet.EndsAt))
	fmt.Fprintf(text, "ends_at_blank_row\t%t\n", sheet.EndsAtBlankRow)
	fmt.Fprintf(text, "null_words\t%s\n", listed(block.NullWords))
	fmt.Fprintf(text, "block\t%s\t%s\t%s\t%s\t%s\n", strconv.Quote(block.DecimalMark), strconv.Quote(block.ThousandsMark),
		listed(block.Negative), listed(block.Symbols), listed(block.Formats))
	for _, c := range p.FileColumns() {
		k := c.Keys
		keys := fmt.Sprintf("%s\t%s\t%s\t%s\t%t\t%s\t%s\t%t\t%s\t%s", strconv.Quote(k.DecimalMark), strconv.Quote(k.ThousandsMark),
			listed(k.Negative), listed(k.Symbols), k.Percent, strconv.Quote(k.Duration), listed(k.Formats), k.NoSerials, listed(k.Yes), listed(k.No))
		if !c.Optional && keys == noKeys {
			continue
		}
		need := "required"
		if c.Optional {
			need = "optional"
		}
		fmt.Fprintf(text, "keys\t%s\t%s\t%s\n", c.Name, need, keys)
	}
}

// noKeys is how sheetReading writes a column that gives no key of the
// conversion.
const noKeys = `""` + "\t" + `""` + "\t-\t-\tfalse\t" + `""` + "\t-\tfalse\t-\t-"
