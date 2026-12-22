// Package mssql is the only caller of the mssql extension's functions: the
// control transaction, the bulk write, the SQL error type, and the metadata of
// tables. Package sqlserver reads a SQL Server source through it.
//
// It also holds scoot's own decoders of the bytes go-mssqldb's raw row sink
// hands over (Decoder), which nothing in the product uses yet: the SQL
// Server read moves onto them with the cutover of the Go drivers spec #209,
// change 6.
package mssql
