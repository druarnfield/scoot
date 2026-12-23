// Package mssql is the only importer of go-mssqldb in the product: it owns
// connecting, the error type, the control transaction, target metadata and
// the load (Go drivers spec #209, changes 6 and 7; ADR 0014).
//
// A Server is one sql.DB for the instance an environment is on, whose
// statements each run on a connection pinned from it, and a Tx is the
// control transaction on one. Target metadata, the state writes and the load
// table's DDL go through them. Load writes a load table: one scan of the
// extract in DuckDB, its chunks written by the bulk encoder (package
// encoder, beneath this one) into one atomic bulk copy a connection.
//
// A Session is one connection of the driver's for a SQL Server source, whose
// metadata reads are the driver's ordinary rows and whose extract goes
// through the driver's raw row sink into scoot's own decoders (Decoder) and
// on into DuckDB through the shared table function. Package sqlserver is the
// source kind built on it.
//
// Error is the one error type of all of it.
package mssql
