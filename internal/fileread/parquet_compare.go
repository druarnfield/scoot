package fileread

import (
	"fmt"
	"strings"

	"github.com/druarnfield/scoot/internal/definition"
)

// Disagreement is a column the Parquet files of one file set do not agree
// on: two of the files, and what each states of it.
type Disagreement struct {
	// Column is the column's name, as the pipeline lists it or as the first
	// file that has it writes it.
	Column string
	// One is a file that has the column, as OneType.
	One, OneType string
	// Other is a file that states another type, OtherType, or that lacks
	// the column: OtherType is then empty.
	Other, OtherType string
}

// Compare compares the footers of one file set by column name, whatever the
// order of the columns and the case of a name, and gives the columns the
// set loads (ADR 0025). Nothing is widened: two files agree on a column
// only when both state the same type.
//
// columns are the columns the pipeline lists; with none, the set loads
// every column its files have, in the order they are first met, and every
// file must have each. A listed column that declares no type must be of one
// type in every file, and in every file unless it is optional: its FileType
// is then that type. A column that declares a type is not compared, and its
// FileType is what a file states of it, a type with no SQL Server type
// before any other, so that such a type is seen whatever is declared.
//
// The disagreement is the first found, in the order of the columns. The
// error is of a file that has two columns of a name the set loads.
func Compare(columns []Column, footers []Footer) ([]Column, *Disagreement, error) {
	loaded := append([]Column(nil), columns...)
	if len(columns) == 0 {
		for _, footer := range footers {
			for _, has := range footer.Columns {
				known := false
				for _, c := range loaded {
					known = known || strings.EqualFold(c.Name, has.Name)
				}
				if !known {
					loaded = append(loaded, Column{Name: has.Name, Nullable: true})
				}
			}
		}
	}
	var first *Disagreement
	for i := range loaded {
		c := &loaded[i]
		if c.RowNumber {
			continue
		}
		// where is the first file that has the column, and lacks the first
		// that does not.
		where, lacks := "", ""
		c.FileType = ""
		refused := false
		for _, footer := range footers {
			var found []FooterColumn
			for _, has := range footer.Columns {
				if strings.EqualFold(has.Name, c.Name) {
					found = append(found, has)
				}
			}
			switch {
			case len(found) > 1:
				return nil, nil, twice(footer.File, c.Name, found)
			case len(found) == 0:
				if lacks == "" {
					lacks = footer.File
				}
				continue
			}
			stated := found[0].Type
			_, writable := definition.ParquetStaged(stated)
			switch {
			case where == "":
				where, c.FileType, refused = footer.File, stated, !writable
			case c.Type != "":
				if !writable && !refused {
					c.FileType, refused = stated, true
				}
			case stated != c.FileType && first == nil:
				first = &Disagreement{Column: c.Name, One: where, OneType: c.FileType, Other: footer.File, OtherType: stated}
			}
		}
		if c.Type == "" && !c.Optional && where != "" && lacks != "" && first == nil {
			first = &Disagreement{Column: c.Name, One: where, OneType: c.FileType, Other: lacks}
		}
	}
	return loaded, first, nil
}

// twice is the failure of a file that has two columns of one name.
func twice(file, name string, found []FooterColumn) error {
	return fmt.Errorf("the data file %s has two columns named %s, %s and %s: a column is found by its name, whatever its case, so neither can be loaded",
		file, name, found[0].Name, found[1].Name)
}
