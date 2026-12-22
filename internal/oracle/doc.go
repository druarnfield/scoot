// Package oracle reads an Oracle source: its metadata, and the rows of a
// table or a query. It is the only caller of go-ora in the product.
//
// Rows do not pass through go-ora's own values. The server's bytes reach
// scoot through go-ora's raw sink and scoot's own decoders (Decoder), and
// go from there into DuckDB through the shared table function of package
// tablefunc (Go drivers spec #209, change 4; ADR 0015, ADR 0016).
package oracle
