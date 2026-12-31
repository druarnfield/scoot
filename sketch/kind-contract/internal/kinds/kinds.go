// SKETCH for #527.
//
// Package kinds is the pure list of descriptions: the first of the two
// lists (#523, point 7). project, plan, state and cli read it. It imports
// each kind's description and no connection, so it imports no DuckDB.
package kinds

import (
	"github.com/druarnfield/scoot/sketch/kind-contract/internal/kinds/oracle"
	"github.com/druarnfield/scoot/sketch/kind-contract/internal/kinds/s3"
	"github.com/druarnfield/scoot/sketch/kind-contract/internal/kinds/ssas"
	"github.com/druarnfield/scoot/sketch/kind-contract/internal/sourcekind"
)

// All are the source kinds, in the order a message lists them: the order of
// project.SourceKinds today, which is in an error's wording.
//
// A NEW KIND IS ONE LINE HERE.
var All = []sourcekind.Description{
	oracle.Kind,
	// sqlserver.Kind,
	ssas.Kind,
	// local.Kind,
	// sftp.Kind,
	// ftp.Kind,
	s3.Kind,
}

// Named is the kind of a name, as a source file's `type`, the plan's
// source_type or a record's source_kind gives it.
func Named(name string) (sourcekind.Description, bool) {
	for _, k := range All {
		if k.Name() == name {
			return k, true
		}
	}
	return nil, false
}

// Names are project.SourceKinds, derived.
func Names() []string {
	out := make([]string, len(All))
	for i, k := range All {
		out[i] = k.Name()
	}
	return out
}

// Files are the file facts of a kind of file source, and false for any
// other: project.IsFileSource and FileSourceKinds, derived (#525, point 7).
func Files(k sourcekind.Description) (sourcekind.DataFiles, bool) {
	files, ok := k.Reads().(sourcekind.DataFiles)
	return files, ok
}
