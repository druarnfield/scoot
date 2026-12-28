package pipelinerun

import (
	"context"
	"slices"
	"sync/atomic"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/extract"
	"github.com/druarnfield/scoot/internal/mssql"
)

// fileMarks is how a merge over data files that fails on a key more than one
// row has (duplicate_keys: fail) says which files the rows came from (file
// sources spec #394, section 15). It is nil for any other pipeline run.
//
// Nothing of it costs a run that succeeds more than one INTEGER column of the
// staged extract. Only the server says which keys are one, so on the failure
// the key columns and that column are loaded into a table of their own, the
// key table's name, and the server is asked there.
type fileMarks struct {
	// column is the column of the staged extract that holds the place of
	// each row's data file among those read; empty when one file is read.
	column string
	// stage is the staged extract and rows how many it holds.
	stage string
	rows  int64
	// read are the data files the extract read, in its order.
	read []extract.HashedFile
	// def is the load table's definition, and from the staged column that
	// fills each of its columns.
	def  definition.Definition
	from []string
}

// markFiles has the extract of a merge over data files that fails on a
// repeated key keep which file each row came from. files is how many data
// files the run reads, and def the extract's definition.
func (f Facts) markFiles(def definition.Definition, files int, newest bool) (*fileMarks, error) {
	if files == 0 || newest || f.MarkFiles == nil {
		return nil, nil
	}
	marks := &fileMarks{}
	if files == 1 {
		return marks, nil
	}
	marks.column = "scoot_file"
	for def.Find(marks.column) >= 0 {
		marks.column += "_"
	}
	return marks, f.MarkFiles(marks.column)
}

// repeatedInFiles words the failure of a load table that has one key on more
// than one row, for a merge over data files: with the files each key's rows
// came from. Where those cannot be found the failure is said without them:
// it is the failure the run has to report.
func (r *run) repeatedInFiles(ctx context.Context, marks *fileMarks) repeated {
	return func(def definition.Definition, key []string, total int64, keys []definition.RepeatedKey) definition.Report {
		r.nameFiles(ctx, marks, key, keys)
		return definition.KeysRepeatedInFiles(r.Target.String(), def, key, total, keys)
	}
}

// nameFiles gives each repeated key the data files its rows came from.
func (r *run) nameFiles(ctx context.Context, marks *fileMarks, key []string, keys []definition.RepeatedKey) {
	if marks.column == "" {
		if len(marks.read) == 1 {
			for i := range keys {
				keys[i].Files = []string{marks.read[0].Name}
			}
		}
		return
	}
	// The key columns as the load table has them, and each row's file.
	narrow := definition.Definition{DefaultCollation: marks.def.DefaultCollation}
	var from []string
	for _, name := range key {
		at := marks.def.Find(name)
		if at < 0 {
			return
		}
		narrow.Columns = append(narrow.Columns, marks.def.Columns[at])
		from = append(from, marks.from[at])
	}
	held := narrow
	narrow.Columns = append(slices.Clone(narrow.Columns), definition.Column{Name: marks.column, Type: "int"})
	table := definition.KeyTable(r.Target)
	to := filling{table: table, called: "the table of each key's data file", def: narrow, from: append(from, marks.column)}
	if f := r.load(duck.CountRows(ctx, new(atomic.Int64)), to, marks.stage, marks.rows, false); f != nil {
		return
	}
	rows, err := r.Environment.Query(ctx, definition.RepeatedKeyFiles(table, held, key, marks.column, shownValues))
	if err != nil {
		return
	}
	for _, row := range rows {
		values := texts(row[2:])
		at := slices.IndexFunc(keys, func(k definition.RepeatedKey) bool { return slices.Equal(k.Values, values) })
		first, last := int(mssql.Int(row[0])), int(mssql.Int(row[1]))
		if at < 0 || first < 0 || last >= len(marks.read) {
			continue
		}
		keys[at].Files = []string{marks.read[first].Name}
		if last != first {
			keys[at].Files = append(keys[at].Files, marks.read[last].Name)
		}
	}
}
