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
