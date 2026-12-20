package ssas

import (
	"strconv"
	"strings"
	"time"
)

// The placeholder: where a chunk value goes in a statement, as a literal of
// the statement's language or as its bare text (SSAS spec #123, section 11).
const (
	placeholderLiteral = "<<chunk>>"
	placeholderRaw     = "<<chunk:raw>>"
)

// The types of a chunk value, and the one language whose date literal is
// its own.
const (
	chunkText    = "text"
	chunkInteger = "integer"
	chunkDate    = "date"
	languageMDX  = "mdx"
)

// ChunkValue is one chunk value: its type, which is text, integer or date,
// and its text. An integer's text is its digits and a date's is yyyy-mm-dd.
type ChunkValue struct {
	Type string
	Text string
}

// String is the chunk value as a log line and an error name it.
func (v ChunkValue) String() string { return v.text() }

// text is the value's text: a whole number without the zeros or the plus
// sign it may have been written with.
func (v ChunkValue) text() string {
	if v.Type == chunkInteger {
		if n, err := strconv.ParseInt(v.Text, 10, 64); err == nil {
			return strconv.FormatInt(n, 10)
		}
	}
	return v.Text
}

// literal is the value as a literal of the language.
func (v ChunkValue) literal(language string) string {
	switch v.Type {
	case chunkInteger:
		return v.text()
	case chunkDate:
		day, err := time.Parse(time.DateOnly, v.Text)
		if err != nil {
			break // not a date: it is quoted as it stands, and no statement is made of it
		}
		if language == languageMDX {
			return `CDate("` + day.Format(time.DateOnly) + `")`
		}
		return "DATE(" + strconv.Itoa(day.Year()) + "," + strconv.Itoa(int(day.Month())) + "," + strconv.Itoa(day.Day()) + ")"
	}
	return `"` + strings.ReplaceAll(v.Text, `"`, `""`) + `"`
}

// Render is the statement with the chunk value at each placeholder and
// nowhere else: at <<chunk>> as a literal of the language, dax or mdx, and
// at <<chunk:raw>> as its text with each ] doubled, for use inside a member
// key. Nothing else of the statement is read or changed, and what a value
// puts in is not read again.
func Render(statement, language string, value ChunkValue) string {
	return strings.NewReplacer(
		placeholderRaw, strings.ReplaceAll(value.text(), "]", "]]"),
		placeholderLiteral, value.literal(language),
	).Replace(statement)
}
