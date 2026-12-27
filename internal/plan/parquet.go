package plan

import (
	"errors"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/numtext"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/source"
)

// A Parquet file set as a decision is made from it (file sources spec #394,
// sections 9 and 17, ADR 0025).

// ParquetFiles is what the footers of a Parquet file set said, where they
// had to be read: the pipeline lists no column, or one with no type.
// Source.Columns are then the columns the set loads, each with the type its
// files state.
type ParquetFiles struct {
	// Compared is how many footers were read, the whole file set's, and
	// Bytes the size of those files.
	Compared int
	Bytes    int64
	// NoFile says the file set is empty, so that no footer says what the
	// columns are.
	NoFile bool
	// Unread says why a footer could not be read; empty when each was.
	Unread string
	// Differ is the first column the files do not agree on; nil when they
	// agree on every column the pipeline loads.
	Differ *FilesDiffer
}

// FilesDiffer is a column two files of one file set disagree on. One has it
// as OneType; Other has it as OtherType, or lacks it when that is empty.
type FilesDiffer struct {
	Column           string
	One, OneType     string
	Other, OtherType string
}

// readsParquet says the pipeline reads Parquet files.
func (s Source) readsParquet() bool {
	return s.Files != nil && s.Files.Format == project.FormatParquet
}

// parquet decides what the footers of a Parquet file set settle before the
// columns are looked at: files that differ, a footer that could not be read,
// and an empty file set, whose columns nothing says. stop says the decision
// is made.
func (in Input) parquet() (d Decision, stop bool) {
	files := in.Source.Files
	if !in.Source.readsParquet() || files.Parquet == nil {
		return Decision{}, false
	}
	switch p := files.Parquet; {
	case p.NoFile, files.Unhashed != "":
		// Nothing is read, so there is nothing to define: the target stays
		// whatever it is. A loaded file that could not be hashed is said
		// there too.
		return in.files(Decision{}), true
	case p.Unread != "":
		return blocked(engine.FailExtractFailed, "the Parquet files of %s could not be compared before a row was read: %s", in.Pipeline, p.Unread), true
	case p.Differ != nil && p.Differ.OtherType == "":
		return blocked(engine.BlockFilesDiffer,
			"the %s of %s differ: %s has the column %s, as %s, and %s lacks it; list %s under the pipeline's columns as optional, which gives NULL where a file lacks it, or leave it out of columns",
			numtext.Count(p.Compared, "Parquet file"), in.Pipeline, p.Differ.One, p.Differ.Column, p.Differ.OneType, p.Differ.Other, p.Differ.Column), true
	case p.Differ != nil:
		return blocked(engine.BlockFilesDiffer,
			"the %s of %s differ: the column %s is %s in %s and %s in %s, and scoot widens nothing; give %s a type under the pipeline's columns, which every file's value is converted to, or leave it out of columns",
			numtext.Count(p.Compared, "Parquet file"), in.Pipeline, p.Differ.Column, p.Differ.OneType, p.Differ.One, p.Differ.OtherType, p.Differ.Other, p.Differ.Column), true
	}
	return Decision{}, false
}

// fromParquetColumns derives the definition of a Parquet pipeline: its
// columns of the data under the types their files state, and then its file
// columns, whose types are the pipeline's or scoot's.
func (s Source) fromParquetColumns(columns []source.Column) (definition.Definition, error) {
	data := max(0, len(columns)-len(s.Files.Parts)-s.Files.From)
	def, err := definition.FromParquetColumns(columns[:data])
	if err != nil {
		return definition.Definition{}, err
	}
	ofFiles, err := definition.FromFileColumns(columns[data:])
	if err != nil {
		return definition.Definition{}, err
	}
	def.Columns = append(def.Columns, ofFiles.Columns...)
	return def, nil
}

// untyped blocks a Parquet pipeline one of whose columns has no type: no
// file of the file set has it and the pipeline declares none for it.
func (in Input) untyped(def definition.Definition) Decision {
	if !in.Source.readsParquet() {
		return Decision{}
	}
	for _, c := range def.Columns {
		if c.Type != "" {
			continue
		}
		read := "no data file a run would read"
		if p := in.Source.Files.Parquet; p != nil && p.Compared > 0 {
			read = "none of the " + numtext.Count(p.Compared, "Parquet file") + " a run would read"
		}
		return blocked(engine.FailExtractFailed,
			"%s has the column %s, which the columns of %s list with no type: give %s a type and list it as optional, which gives NULL where a file lacks it, or take it out of columns",
			read, c.Name, in.Pipeline, c.Name)
	}
	return Decision{}
}

// parquetRefused words the refusal of Parquet types with no SQL Server
// type.
func parquetRefused(in Input, err error) Decision {
	return blocked(engine.BlockRefusedType, "the Parquet files of %s have %v", in.Pipeline, err)
}

// refusedType is the block of a pipeline whose source columns no target
// definition can be derived from.
func (in Input) refusedType(err error) Decision {
	var refused *definition.RefusedParquetTypes
	switch {
	case errors.As(err, &refused):
		return parquetRefused(in, err)
	case in.Source.readsFiles():
		return blocked(engine.BlockRefusedType, "the columns of %s declare a type scoot cannot write: %v", in.Pipeline, err)
	}
	return blocked(engine.BlockRefusedType, "%s has %v", in.Source.Object, err)
}
