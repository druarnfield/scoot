package fileread

import (
	"github.com/druarnfield/scoot/internal/conversion"
	"github.com/druarnfield/scoot/internal/numshown"
	"github.com/druarnfield/scoot/internal/workbook"
)

// shownAs reads a workbook's number formats, each once, and shows a cell
// that holds a number as a pipeline run loads it into a text column: the
// number as shown (ADR 0029). A header cell that holds a number is read so,
// and a preview says so of a cell that is no value of a row of data.
type shownAs struct {
	formats map[*workbook.Format]*numshown.Format
	// column is a text column of no bound under the excel block's keys: the
	// one conversion shows the number, so a header and a preview cannot
	// read it by other rules than a run does.
	column *conversion.Column
}

func newShownAs(block Block) *shownAs {
	s := &shownAs{formats: map[*workbook.Format]*numshown.Format{}}
	spec := conversion.Spec{Type: "nvarchar(max)", Block: Block{ShortDate: block.ShortDate}}
	if s.column, _ = conversion.NewColumn(spec); s.column == nil {
		// A short date that is not one is the declaration's fault, which
		// the columns of the read say.
		spec.Block = Block{}
		s.column, _ = conversion.NewColumn(spec)
	}
	return s
}

// format is a cell's number format as the renderer reads it; nil for a
// cell that has none.
func (s *shownAs) format(f *workbook.Format) *numshown.Format {
	if f == nil {
		return nil
	}
	read, known := s.formats[f]
	if !known {
		read = numshown.Read(f.ID, f.Code)
		s.formats[f] = read
	}
	return read
}

// stored is a cell's stored value as the conversion takes one, but for
// whether its number is a duration.
func (s *shownAs) stored(cell *workbook.Cell) conversion.Stored {
	v := conversion.Stored{Raw: cell.Raw}
	switch cell.Kind {
	case workbook.Number:
		v.Kind, v.Format = conversion.Number, s.format(cell.Format)
	case workbook.Boolean:
		v.Kind = conversion.Boolean
	case workbook.ErrorValue:
		v.Kind = conversion.Error
	case workbook.ISODate:
		v.Kind, v.Format = conversion.ISODate, s.format(cell.Format)
	case workbook.FormulaNoValue:
		v.Kind = conversion.NoSavedValue
	default:
		v.Kind = conversion.Text
	}
	return v
}

// text is a cell that holds a number as it is shown, in a workbook of a
// date system. ok is false for a cell that holds no number, and for one
// scoot does not show.
func (s *shownAs) text(cell *workbook.Cell, date1904 bool) (text string, ok bool) {
	if cell.Kind != workbook.Number && cell.Kind != workbook.ISODate {
		return "", false
	}
	c := s.column
	c.NextBatch()
	c.Dates1904(date1904)
	c.Cell(s.stored(cell), conversion.Place{})
	if c.Failed() > 0 {
		c.TakeMisfits()
		return "", false
	}
	if c.IsNull(0) {
		return "", false
	}
	return string(c.Text(0)), true
}

// isDate says a cell's number format shows its number as a date or a time,
// and byViewer that it is the system's date and no more: built-in format 14
// or 22, or a tag of the system's long date or time.
func (s *shownAs) isDate(f *workbook.Format) bool {
	return f != nil && s.format(f).IsDate()
}

func (s *shownAs) byViewer(f *workbook.Format) bool {
	return f != nil && s.format(f).ByViewer()
}
