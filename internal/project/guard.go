package project

import (
	"fmt"
	"slices"
	"strings"
)

// The read-only guard (SSAS spec, section 2): the statement and the values
// statement of a pipeline on an SSAS source must each be one query. It is
// ported from RejectIfMutating in druarnfield/xmla-extension, which tested
// both languages alike. It lists what is let through, not what is refused,
// because the ways to change something on the server are many.
//
// The test, on the statement as written:
//
//   - DAX: the first word is EVALUATE or DEFINE, and EVALUATE is there at most
//     once. DAX takes several in a row with no separator, each giving a result
//     of its own.
//   - MDX: the first word is SELECT or WITH, and SELECT is not followed by
//     INTO, which is how DMX makes a mining model.
//   - Both: no semicolon with anything after it but space and comments; and no
//     comment, quote or bracket left open, since what follows one may or may
//     not be part of it.
//
// Words match ignoring case. Comments (//, -- and /* */) are skipped, and what
// stands in "…", '…' or […] is neither a word nor a separator; the closing
// character written twice stands for itself.
//
// So it refuses every command (UPDATE CUBE, ALTER, DROP, CLEAR, CALL, DMX's
// INSERT and DELETE, XMLA and TMSL). It refuses every CREATE, the
// session-scoped ones included: scoot sends nothing that would use what they
// make, and that they end with the session is not checked. It also refuses
// some statements that change nothing: DRILLTHROUGH, a DAX statement that
// begins with VAR, a schema rowset query (SELECT … FROM $SYSTEM…) declared as
// DAX, and two semicolons in a row.
//
// It lets through anything else that begins as a query does, right or wrong.
// It does not see what a chunk value puts in the placeholder's place, nor a
// second MDX statement that no semicolon sets apart. It catches a mistake; a
// read-only account is what protects the server.

// openings are the words a query of each language begins with.
var openings = map[string][]string{
	LanguageDAX: {"EVALUATE", "DEFINE"},
	LanguageMDX: {"SELECT", "WITH"},
}

// readOnly refuses a statement that is not one query, given under key.
func (c check) readOnly(pos Pos, key, statement, language string) {
	if strings.TrimSpace(statement) == "" || language == "" {
		return // it is missing or its language is not settled, which is reported
	}
	if fault := notOneQuery(statement, language); fault != "" {
		c.add(pos, "%s: %s", key, fault)
	}
}

// notOneQuery is why a statement is refused, or nothing. It names the first
// word and never repeats more of the statement.
func notOneQuery(statement, language string) string {
	tokens, open := scan(statement)
	first := ""
	if len(tokens) > 0 {
		first = tokens[0]
	}
	isQuery := slices.Contains(openings[language], first)
	switch {
	case open != "" && (isQuery || first == ""):
		return fmt.Sprintf("the statement cannot be checked, because %s is never closed", open)
	case !isQuery:
		article := "a"
		if language == LanguageMDX {
			article = "an"
		}
		fault := fmt.Sprintf("only a query may be sent to an ssas source, and %s %s query begins with %s",
			article, language, strings.Join(openings[language], " or "))
		if first != "" && wordByte(first[0]) {
			fault += "; this one begins with " + first
		}
		return fault
	case language == LanguageMDX && first == "SELECT" && len(tokens) > 1 && tokens[1] == "INTO":
		return "only a query may be sent to an ssas source, and SELECT INTO makes a mining model"
	}

	if i := slices.Index(tokens, ";"); i >= 0 && i < len(tokens)-1 {
		return "only one statement may be sent, and this one holds a ; with more after it"
	}
	if language == LanguageDAX {
		if i := slices.Index(tokens, "EVALUATE"); i >= 0 && slices.Contains(tokens[i+1:], "EVALUATE") {
			return "only one statement may be sent, and this one holds EVALUATE more than once"
		}
	}
	return ""
}

// scan is the statement's tokens: each a word in upper case, or one character
// of anything else, where the opening character stands for all of a quoted or
// bracketed text. Space and comments give none. When something is left open,
// open says what, and the tokens are those before it.
func scan(rest string) (tokens []string, open string) {
	for rest != "" {
		var n int
		switch c := rest[0]; {
		case strings.IndexByte(" \t\r\n\f\v", c) >= 0:
			rest = rest[1:]
			continue
		case strings.HasPrefix(rest, "//"), strings.HasPrefix(rest, "--"):
			end := strings.IndexAny(rest, "\r\n")
			if end < 0 {
				return tokens, ""
			}
			rest = rest[end:]
			continue
		case strings.HasPrefix(rest, "/*"):
			_, after, closed := strings.Cut(rest[2:], "*/")
			if !closed {
				return tokens, "a comment opened with /*"
			}
			rest = after
			continue
		case c == '"', c == '\'':
			if n = quotedLen(rest, c); n == 0 {
				return tokens, fmt.Sprintf("a quote (%c)", c)
			}
			tokens = append(tokens, rest[:1])
		case c == '[':
			if n = quotedLen(rest, ']'); n == 0 {
				return tokens, "a bracket ([)"
			}
			tokens = append(tokens, rest[:1])
		default:
			for n = 0; n < len(rest) && wordByte(rest[n]); {
				n++
			}
			n = max(n, 1)
			tokens = append(tokens, strings.ToUpper(rest[:n]))
		}
		rest = rest[n:]
	}
	return tokens, ""
}

// quotedLen is the length of the quoted text s begins with, both ends included,
// or 0 when it is not closed. Its closing character written twice does not
// close it.
func quotedLen(s string, closing byte) int {
	for i := 1; i < len(s); i++ {
		if s[i] != closing {
			continue
		}
		if i+1 == len(s) || s[i+1] != closing {
			return i + 1
		}
		i++
	}
	return 0
}

// wordByte reports whether b is part of a word. Every byte outside ASCII is,
// so that a letter there never sets a keyword apart.
func wordByte(b byte) bool {
	return b == '_' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= 0x80
}
