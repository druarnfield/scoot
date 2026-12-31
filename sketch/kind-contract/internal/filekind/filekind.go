// SKETCH for #527.
//
// Package filekind is what the four kinds of file source share before
// anything connects: one pure value that each description embeds (#525,
// point 2). It is no kind and is in neither list.
package filekind

import "github.com/druarnfield/scoot/sketch/kind-contract/internal/sourcekind"

// Kind answers the four class-level questions of a Description. A file
// kind's description embeds it and writes only Name, Wording, New and
// Schema.
type Kind struct{ files sourcekind.DataFiles }

// Of is the shared value of a file kind with these two facts.
func Of(files sourcekind.DataFiles) Kind { return Kind{files} }

// Reads is data files, with the kind's two facts.
func (k Kind) Reads() sourcekind.Reads { return k.files }

// Derive is definition.FromFileColumns, or for Parquet plan's
// fromParquetColumns (plan/parquet.go:80), which moves here.
func (Kind) Derive(sourcekind.Extract) (sourcekind.Derived, error) { panic("sketch") }

// Watermark is the age of a row (ADR 0022).
func (Kind) Watermark() sourcekind.Watermark { return sourcekind.RowAge{} }

// OpeningProvesRead: listing the root with the account is the proof.
func (Kind) OpeningProvesRead() bool { return true }
