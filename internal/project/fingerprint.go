package project

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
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
// "null" or "not null", with one tab between the parts, and after the line of
// a column a data file may lack, "optional" and its name. A column of a
// Parquet file that declares no type has an empty one, and a Parquet
// pipeline that lists no column has the format's line alone. A key that
// changes how a file is read is a further line here.
func (p *Pipeline) ReadingSHA256() string {
	var text strings.Builder
	text.WriteString("format\t" + p.File.Format + "\n")
	for _, c := range p.FileColumns() {
		null := "not null"
		if c.Nullable {
			null = "null"
		}
		text.WriteString("column\t" + c.Name + "\t" + c.Type + "\t" + null + "\n")
		if c.Optional {
			text.WriteString("optional\t" + c.Name + "\n")
		}
	}
	sum := sha256.Sum256([]byte(text.String()))
	return hex.EncodeToString(sum[:])
}
