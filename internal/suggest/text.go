package suggest

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/druarnfield/scoot/internal/filepattern"
)

// Draft is a guessed declaration of one sheet table.
type Draft struct {
	// File is the workbook the draft was made from, and Sheet the sheet.
	File, Sheet string
	// Notes are what the person checking should know of the whole draft.
	Notes []string
	// Excel are the keys of the excel block, each as it is written, with
	// the note that follows it on its line.
	Excel   []string
	Columns []Column
}

// Written is what a draft's text is written with.
type Written struct {
	// Files is the pipeline's files key.
	Files string
	// Except are the pipeline's except patterns: the files it leaves out.
	Except []string
	// PasswordVar is the variable of the workbook's password; empty for a
	// workbook that needs none.
	PasswordVar string
	// Source, Target and Strategy fill the three keys a draft leaves blank.
	// They are given only to read the draft back, never to print it.
	Source, Target, Strategy string
}

// FilesOf is the files key of a draft of one workbook given by its path: the
// pattern that fits its name and no other.
func FilesOf(name string) string { return filepattern.Literal(name) }

// Text is the draft as a pipeline file. Its source, target and strategy
// are blank unless given, so validate refuses it as it stands.
func (d Draft) Text(w Written) string {
	var b strings.Builder
	file := d.File
	if strings.ContainsFunc(file, func(r rune) bool { return !unicode.IsPrint(r) }) {
		// A line break in it would end the comment.
		file = strconv.Quote(file)
	}
	fmt.Fprintf(&b, "# A draft by scoot suggest from %s, sheet %s.\n", file, strconv.Quote(d.Sheet))
	b.WriteString("# Every line is a guess, made once: check it against the preview below.\n")
	for _, note := range d.Notes {
		fmt.Fprintf(&b, "# %s\n", note)
	}
	blank := func(key, value string) {
		if value == "" {
			b.WriteString(key + ":\n")
		} else {
			b.WriteString(key + ": " + quote(value) + "\n")
		}
	}
	blank("source", w.Source)
	fmt.Fprintf(&b, "files: %s\n", quote(w.Files))
	if len(w.Except) > 0 {
		fmt.Fprintf(&b, "except: [%s]\n", quoteAll(w.Except))
	}
	b.WriteString("format: excel\nexcel:\n")
	if w.PasswordVar != "" {
		fmt.Fprintf(&b, "  password: {env: %s}\n", w.PasswordVar)
	}
	for _, line := range d.Excel {
		b.WriteString("  " + line + "\n")
	}
	b.WriteString("columns:\n")
	for _, c := range d.Columns {
		b.WriteString("  " + quote(c.Name) + ": ")
		if len(c.Keys) == 0 {
			b.WriteString(c.Type)
		} else {
			b.WriteString("{type: " + c.Type + ", " + strings.Join(c.Keys, ", ") + "}")
		}
		if c.Note != "" {
			b.WriteString("  # " + strings.Join(strings.Fields(c.Note), " "))
		}
		b.WriteString("\n")
	}
	blank("target", w.Target)
	blank("strategy", w.Strategy)
	return b.String()
}

var notWord = regexp.MustCompile(`[^\pL\pN]+`)

// plain is a header as a column's name: its words in lower case with _
// between them, a percent sign as pct, and a unit of thousands left out.
func plain(header string) string {
	header = strings.ReplaceAll(header, "%", " pct ")
	var parts []string
	for _, word := range notWord.Split(strings.ToLower(header), -1) {
		if word != "" && word != "000" {
			parts = append(parts, word)
		}
	}
	return strings.Join(parts, "_")
}

// yamlWords are the plain scalars YAML reads as something other than text.
var yamlWords = []string{"null", "yes", "no", "true", "false", "on", "off", "y", "n", "~"}

var plainScalar = regexp.MustCompile(`^[\pL\pN_][\pL\pN_ ./-]*$`)

// quote writes a text as a YAML scalar: as it is where that reads as the
// text, and in double quotes otherwise.
func quote(s string) string {
	if !plainScalar.MatchString(s) || strings.TrimSpace(s) != s || strings.Contains(s, "  ") ||
		slices.Contains(yamlWords, strings.ToLower(s)) || numeric.MatchString(s) || dateish.MatchString(s) {
		return strconv.Quote(s)
	}
	if _, err := strconv.ParseFloat(s, 64); err == nil {
		return strconv.Quote(s)
	}
	return s
}

func quoteAll(texts []string) string {
	out := make([]string, len(texts))
	for i, text := range texts {
		out[i] = quote(text)
	}
	return strings.Join(out, ", ")
}

// inQuotes writes each text in double quotes, as a word that stands for no
// value is clearest.
func inQuotes(texts []string) string {
	out := make([]string, len(texts))
	for i, text := range texts {
		out[i] = strconv.Quote(text)
	}
	return strings.Join(out, ", ")
}

// escaped is a text as a pattern in Excel's wildcards that fits it alone.
func escaped(text string) string {
	return strings.NewReplacer("~", "~~", "*", "~*", "?", "~?").Replace(text)
}

// letters is a column's number as Excel names it: 2 is B.
func letters(col int) string {
	var out []byte
	for ; col > 0; col = (col - 1) / 26 {
		out = append([]byte{byte('A' + (col-1)%26)}, out...)
	}
	return string(out)
}

// clip is a text of at most 30 characters.
func clip(s string) string {
	const most = 30
	if utf8.RuneCountInString(s) <= most {
		return s
	}
	return string([]rune(s)[:most]) + "..."
}

func lastRune(s string) (rune, int) { return utf8.DecodeLastRuneInString(s) }

// textType is the text type that holds so many characters with room to
// spare: the next of a few round lengths.
func textType(length int) string {
	for _, round := range []int{10, 20, 30, 50, 100, 255, 500, 1000, 4000} {
		if length <= round {
			return fmt.Sprintf("nvarchar(%d)", round)
		}
	}
	return "nvarchar(max)"
}
