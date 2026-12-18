// Package engine is the contract between the CLI and the engine: the options,
// the events, the error and its codes, and the versions. It imports the
// standard library only, so the contract compiles without DuckDB. The
// implementation is engine/local.
package engine
