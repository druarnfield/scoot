// Package mssql is the only importer of go-mssqldb in the product, and the
// only caller of the mssql extension's functions.
//
// Through go-mssqldb it holds everything an environment is asked but the
// load (Go drivers spec #209, change 7; ADR 0014): a Server is one sql.DB
// for the environment's instance, whose statements each run on a connection
// pinned from it, and a Tx is the control transaction on one. Target
// metadata, the state writes and the load table's DDL go through them.
//
// Through go-mssqldb it also reads a SQL Server source (change 6): a Session
// is one connection of the driver's, whose metadata reads are the driver's
// ordinary rows and whose extract goes through the driver's raw row sink
// into scoot's own decoders (Decoder) and on into DuckDB through the shared
// table function. Package sqlserver is the source kind built on it.
//
// Through the extension it holds the load alone, until the load cutover: a
// Server also attaches its instance to a DuckDB, and BulkInsert writes
// through that catalog.
//
// Error is the one error type of all three.
package mssql
