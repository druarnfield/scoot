// Package state owns the _scoot tables, their migrations, the marking of
// dead runs as interrupted, and the target and run locks. It is built on mssql
// and handed a control transaction; it never opens a connection.
package state
