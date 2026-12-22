// Package mssql is the only caller of the mssql extension's functions and
// the only importer of go-mssqldb.
//
// Through the extension it holds what the target still needs (Server, Tx):
// the control transaction, the bulk write, and the metadata of tables.
//
// Through go-mssqldb it reads a SQL Server source (Go drivers spec #209,
// change 6): a Session is one connection of the driver's, whose metadata
// reads are the driver's ordinary rows and whose extract goes through the
// driver's raw row sink into scoot's own decoders (Decoder) and on into
// DuckDB through the shared table function. Package sqlserver is the source
// kind built on it.
//
// Error is the one error type of both.
package mssql
