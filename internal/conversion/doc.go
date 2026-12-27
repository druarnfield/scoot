// Package conversion turns a value of a data file that arrives as text into
// a value of the SQL Server type its column declares, by the rules of ADR
// 0026: the one conversion for every format, so that a CSV field and an Excel
// cell of the same text cannot be read by two sets of rules.
//
// A Column holds the values of one declared column, a batch at a time, in
// typed storage, and every value that did not fit. It never stops at one:
// the caller converts every column of the whole file set and then reports.
//
// It is pure: it imports neither DuckDB nor a driver, and reads no file.
//
// So far it takes what needs no key: text, plain numbers, ISO dates and
// times, and the fixed words for yes and no.
package conversion
