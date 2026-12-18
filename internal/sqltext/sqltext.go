// Package sqltext is the one home of the quoting scoot does when it writes
// a name or a value into a statement: every package that builds T-SQL or a
// DuckDB statement quotes with these.
package sqltext

import "strings"

// Bracket is a T-SQL name in brackets, a ] in it doubled.
func Bracket(name string) string { return "[" + strings.ReplaceAll(name, "]", "]]") + "]" }

// NString is a T-SQL Unicode string literal, a quote in it doubled.
func NString(s string) string { return "N" + String(s) }

// String is a string literal as DuckDB and T-SQL both write one, a quote in
// it doubled.
func String(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// DuckName is a DuckDB name in double quotes, a quote in it doubled.
func DuckName(name string) string { return `"` + strings.ReplaceAll(name, `"`, `""`) + `"` }

// PlainName reports whether s is safe to write into a statement bare: lower
// case letters, digits and underscores, and not empty.
func PlainName(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !(r == '_' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}
