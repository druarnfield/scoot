package ssas

// An MDX chunk with no row (#306). With no member on the row axis SSAS leaves
// that axis's columns out of the schema block, in both server modes, and only
// those of the column axis stay. The two are told apart by their types: the
// row axis's are always declared, and the column axis's never. A DAX result
// with no row has all its columns.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/druarnfield/scoot/internal/source"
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

func hasRowAxis(columns []xmla.Column) bool { return slices.ContainsFunc(columns, onRowAxis) }

// schema is the statement's columns: its schema block's, after those it was
// given for a row axis the schema block lacks.
func (s *Statement) schema() []xmla.Column {
	return append(slices.Clone(s.axis), s.rows.Columns()...)
}

// LacksRowAxis reports whether every chunk of an MDX extract has no row, so
// that no schema block said the columns of the row axis.
func (s *Statement) LacksRowAxis() bool { return s.empty }

// AddRowAxis gives a statement that lacks them the columns of its row axis,
// by the names the server gives them, before the columns it has. SSAS declares
// each such column a string.
func (s *Statement) AddRowAxis(names []string) {
	added := make([]source.Column, len(names))
	s.axis = make([]xmla.Column, len(names))
	for i, name := range names {
		s.axis[i] = xmla.Column{Name: name, Type: xmla.String, XSDType: rowAxisType}
		added[i] = source.Column{Name: name, Type: rowAxisType, Nullable: true}
	}
	s.columns = append(added, s.columns...)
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

// takesEmpty is nil for the columns of an MDX chunk with no row when they are
// the extract table's less the row axis's, and otherwise why the chunk is
// refused.
func (t *extractTable) takesEmpty(columns []xmla.Column) error {
	want := slices.DeleteFunc(slices.Clone(t.columns), onRowAxis)
	if sameNames(columns, want) {
		return nil
	}
	return fmt.Errorf("the chunk's statement returned no row, and an MDX result with no row has only the columns of the column axis: they are %s, and in that of %s, %s, they are %s. %s",
		listed(columns), t.fixes, t.first, listed(want), nonEmpty)
}

// nonEmpty is the way out for a chunk whose column axis differs from the
// other chunks', or has gone.
const nonEmpty = "NON EMPTY on the column axis leaves out a column with no value in the chunk: take it off that axis, and leave it on the row axis"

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
// returns, which it closes when one is refused.
func (c *Chunked) passedOver(st *Statement) error {
	table := c.table(st, Staging{})
	for _, e := range c.empties {
		if err := table.takesEmpty(e.columns); err != nil {
			st.Close()
			return c.failure(e.chunk, err)
		}
	}
	if st.empty && len(st.rows.Columns()) == 0 {
		st.Close()
		return c.failure(c.Chunks[c.at], errors.New("the chunk's statement returned no row and no column. "+nonEmpty))
	}
	return nil
}
