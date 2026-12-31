// SKETCH for #527.
//
// Package cli: the three literals of cli/plan.go:86-94 become three
// questions of the description, by the source_type of the plan's document
// (#524, point 10). cli imports the pure list for this and nothing else new.
package cli

import "github.com/druarnfield/scoot/sketch/kind-contract/internal/kinds"

// was: sourceType == sourceTypeSSAS
func cleanPlanProvesTheRead(sourceType string) bool {
	k, ok := kinds.Named(sourceType)
	return !ok || k.OpeningProvesRead()
}

// was: slices.Contains(fileSourceTypes, sourceType)
func readsFiles(sourceType string) bool {
	k, ok := kinds.Named(sourceType)
	if !ok {
		return false
	}
	_, files := kinds.Files(k)
	return files
}

// was: slices.Contains(fetchedSourceTypes, sourceType)
func fetched(sourceType string) bool {
	k, ok := kinds.Named(sourceType)
	if !ok {
		return false
	}
	files, is := kinds.Files(k)
	return is && !files.InPlace
}
