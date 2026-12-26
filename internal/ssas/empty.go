package ssas

// An MDX statement with no row: a chunk (#306), or one that is not
// chunked (#308). SSAS leaves an axis with no member out of the schema block,
// in both server modes: the row axis, the column axis when NON EMPTY is on it
// alone, or both. The columns of the two are told apart by their types: the
// row axis's are always declared, and the column axis's never. A DAX result
// with no row has all its columns.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/druarnfield/scoot/internal/xmla"
)

// emptyChunk is a chunk Begin found to have no row.
type emptyChunk struct {
	chunk   Chunk
	columns []xmla.Column
	took    time.Duration
}

// onRowAxis says whether a column of an MDX statement is of its row axis.
func onRowAxis(col xmla.Column) bool { return col.XSDType != "" }

// axes are the columns of an MDX statement, those of its row axis and those of
// its column axis apart.
func axes(columns []xmla.Column) (row, column []xmla.Column) {
	for _, col := range columns {
		if onRowAxis(col) {
			row = append(row, col)
		} else {
			column = append(column, col)
		}
	}
	return row, column
}

// lacksAxis says whether a schema block has no column of one axis or the
// other, as that of every MDX result with no row does.
func lacksAxis(columns []xmla.Column) bool {
	row, column := axes(columns)
	return row == nil || column == nil
}

// schema is the statement's columns: its schema block's, or those it was given
// when that lacks some.
func (s *Statement) schema() []xmla.Column {
	if s.given != nil {
		return s.given
	}
	return s.rows.Columns()
}

// NoRow reports whether an MDX extract has no row, in any of its chunks, so
// that no schema block said all of its columns.
func (s *Statement) NoRow() bool { return s.empty }

// AddColumns gives a statement with no row columns that no schema block said,
// by the names the server gives them, before the columns it has. Each is a
// string, which holds no value.
func (s *Statement) AddColumns(names []string) {
	added := make([]xmla.Column, len(names))
	for i, name := range names {
		added[i] = xmla.Column{Name: name, Type: xmla.String, XSDType: rowAxisType}
	}
	s.give(append(added, s.schema()...))
}

// give gives the statement these columns in place of its schema block's.
func (s *Statement) give(columns []xmla.Column) {
	s.given, s.columns = columns, sourceColumns(columns)
}

// rowAxisType is the type SSAS declares every column of a row axis.
const rowAxisType = "xsd:string"

// noRow reports whether the statement has no row, and reads its response to
// the end when it has none, so that the connection can carry another. Of a
// statement with rows it reads none.
func (s *Statement) noRow() (bool, error) {
	if s.rows.More() || s.rows.Next() {
		return false, nil
	}
	if err := s.rows.Err(); err != nil {
		return false, stopped(context.Cause(s.ctx), s.conn.rowsFailure(err, 0))
	}
	return true, nil
}

// has says whether these are the extract table's columns, by their names.
func (t *extractTable) has(columns []xmla.Column) bool { return sameNames(columns, t.columns) }

func sameNames(a, b []xmla.Column) bool {
	return slices.EqualFunc(a, b, func(a, b xmla.Column) bool { return a.Name == b.Name })
}

// takesEmpty is nil for the columns of an MDX chunk with no row when each axis
// is the extract table's or is gone, and otherwise why the chunk is refused.
func (t *extractTable) takesEmpty(columns []xmla.Column) error {
	if len(columns) == 0 {
		return errNoColumn
	}
	row, column := axes(columns)
	wantRow, wantColumn := axes(t.columns)
	if (row == nil || sameNames(row, wantRow)) && (column == nil || sameNames(column, wantColumn)) {
		return nil
	}
	return fmt.Errorf("the chunk's statement returned no row, and its columns are not those of the other chunks: they are %s, and the others' are %s. "+
		"Write the axes so that their columns are the same for every chunk value", listed(columns), listed(t.columns))
}

// errNoColumn refuses a result that says nothing of the statement's columns.
var errNoColumn = errors.New("the statement returned no row and no column. " +
	"NON EMPTY on the column axis leaves out a column with no value: take it off that axis, and leave it on the row axis")

func listed(columns []xmla.Column) string {
	if len(columns) == 0 {
		return "none"
	}
	names := make([]string, len(columns))
	for i, col := range columns {
		names[i] = col.Name
	}
	return strings.Join(names, ", ")
}

// passedOver checks the chunks Begin passed over against the statement it
// returns, which it closes when one is refused. When that one has no row
// either, it is first given the columns of an axis that only a chunk before it
// said.
func (c *Chunked) passedOver(st *Statement) error {
	if st.empty {
		row, column := axes(st.rows.Columns())
		for _, e := range c.empties {
			r, col := axes(e.columns)
			if row == nil {
				row = r
			}
			if column == nil {
				column = col
			}
		}
		st.give(append(row, column...))
	}
	table := c.table(st, Staging{})
	for _, e := range c.empties {
		if err := table.takesEmpty(e.columns); err != nil {
			st.Close()
			return c.failure(e.chunk, err)
		}
	}
	if st.empty && len(st.schema()) == 0 {
		st.Close()
		return c.failure(c.Chunks[c.at], errNoColumn)
	}
	return nil
}
