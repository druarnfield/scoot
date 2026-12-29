package engine

// PreviewRequest is what Preview takes.
type PreviewRequest struct {
	ProjectDir string `json:"project_dir"`
	// Pipeline is the name of the one pipeline to preview, which reads data
	// files.
	Pipeline string `json:"pipeline"`
	// File names the data file to show, as its source lists it under the
	// root; empty for the newest matching file.
	File string `json:"file"`
	// AllFiles has the whole file set compared, where the format states its
	// columns: the footers of every matching Parquet file.
	AllFiles bool `json:"all_files"`
	// MaxRecords is how many records to show of a format read as records, 0
	// for every one: of a workbook, how many rows of data are shown with
	// their values. The whole file is read whatever is shown.
	MaxRecords int64 `json:"max_records"`
	// LastRecords is how many of the last rows of data of each sheet of a
	// workbook are shown with their values too, beside the first MaxRecords;
	// 0 for none. It says nothing of any other format.
	LastRecords int64 `json:"last_records"`
}

// PreviewResult is what a pipeline would read from one of its data files,
// set against what the pipeline declares. Its text is no contract.
type PreviewResult struct {
	Pipeline string `json:"pipeline"`
	Source   string `json:"source"`
	Format   string `json:"format"`
	// Matched is how many files match the file pattern, and File the one
	// shown: the newest of them, or the one asked for.
	Matched int64  `json:"matched"`
	File    string `json:"file"`
	// Columns are the columns the pipeline loads, in the target's order:
	// those of the data as it lists them, each against the file's column it
	// was found at, and then the file columns. A pipeline that lists none
	// loads every column of the file.
	Columns []PreviewColumn `json:"columns"`
	// NotLoaded are the file's columns the pipeline does not load.
	NotLoaded []PreviewFileColumn `json:"not_loaded"`
	// Records are the file's records beside what each became; nil for a
	// format whose preview is of its columns, and for a file that could not
	// be read to its end.
	Records *PreviewRecords `json:"records"`
	// Sheets are the sheets of a workbook the pipeline reads, each row by
	// row, as far as the read got; empty for any other format. Undeclared says
	// the pipeline declares no columns yet: its sheets' rows are then shown
	// as the workbook stores them, and Columns is empty.
	Sheets     []PreviewSheet `json:"sheets"`
	Undeclared bool           `json:"undeclared"`
	// Compared is the whole file set compared; nil unless it was asked for.
	Compared *PreviewCompared `json:"compared"`
	// Problems are what a run would fail on, as far as the file and the
	// names of the matching files show it, in the words of a run.
	Problems []string `json:"problems"`
}

// Where a file column's value comes from: PreviewColumn.From.
const (
	PreviewFromNamePart  = "name_part"
	PreviewFromFileName  = "file_name"
	PreviewFromRowNumber = "row_number"
	PreviewFromSheetName = "sheet_name"
	// PreviewFromSheetNamePart is a name part of a workbook's sheet pattern.
	PreviewFromSheetNamePart = "sheet_name_part"
)

// PreviewColumn is one column a pipeline loads, against its data file.
type PreviewColumn struct {
	Column string `json:"column"`
	// From says that the column is a file column, and what of the data file
	// it holds; nil for a column of the data.
	From *string `json:"from"`
	// Declared is the type the pipeline declares for it; nil when it
	// declares none.
	Declared *string `json:"declared"`
	// Optional says the pipeline lets a file lack it.
	Optional bool `json:"optional"`
	// InFile is the column's name as the file writes it, Position its place
	// in the file, from 1, and FileType the type the file states. Each is
	// nil when the file lacks the column. InFile is nil too in a file with no
	// header, and FileType in a format that states no types.
	InFile   *string `json:"in_file"`
	Position *int64  `json:"position"`
	FileType *string `json:"file_type"`
	// LandsAs is the SQL Server type the column lands as; nil when nothing
	// gives it one.
	LandsAs *string `json:"lands_as"`
	// Value is what the file's name gives a file column, the same for every
	// row; nil for any other column, and for a text that does not fit.
	Value *string `json:"value"`
	// Note says what a reader should know of the column; empty when there
	// is nothing to say.
	Note string `json:"note"`
}

// PreviewFileColumn is one column of a data file.
type PreviewFileColumn struct {
	// Name is as the file writes it, empty for a column with no name.
	Name string `json:"name"`
	// Position is its place in the file, from 1.
	Position int64 `json:"position"`
	// Type is the type the file states; empty in a format that states none.
	Type string `json:"type"`
}

// PreviewRecords are the records of one data file.
type PreviewRecords struct {
	// Count is how many the file holds, and Shown the first of them, every
	// one unless fewer were asked for.
	Count int64           `json:"count"`
	Shown []PreviewRecord `json:"shown"`
}

// PreviewRecord is one record of a data file.
type PreviewRecord struct {
	// Number is its position in the file, from 1, the header not counted.
	Number int64 `json:"number"`
	// Values are a value for each column of the data the pipeline loads, in
	// its order.
	Values []PreviewValue `json:"values"`
}

// PreviewValue is one value of a record beside what it became.
type PreviewValue struct {
	Column string `json:"column"`
	// InFile is the value as the file writes it; nil where there is none.
	InFile *string `json:"in_file"`
	// Became is the value as its type holds it; nil for NULL, and for a value
	// that does not fit.
	Became *string `json:"became"`
	// Rounded says the type holds fewer digits than the file writes, and
	// TimeDropped that a date's time, other than midnight, was dropped.
	Rounded     bool `json:"rounded"`
	TimeDropped bool `json:"time_dropped"`
	// Misfit says why the value does not fit its type, in the words of a run's
	// report; empty when it fits.
	Misfit string `json:"misfit"`
}

// PreviewSheetValue is one value of a row of data of a sheet beside what it
// became.
type PreviewSheetValue struct {
	Column string `json:"column"`
	// Cell is the cell the value came from, which stands on a row above for
	// a value filled down, a heading and the cell beside a label; nil where
	// there is no cell.
	Cell *PreviewCell `json:"cell"`
	// Became is the value as its type holds it; nil for NULL, and for a value
	// that does not fit.
	Became *string `json:"became"`
	// Rounded says the type holds fewer digits than the cell, and
	// TimeDropped that a date's time, other than midnight, was dropped.
	Rounded     bool `json:"rounded"`
	TimeDropped bool `json:"time_dropped"`
	// DateAsNumber says a cell formatted as a date or a time landed as its
	// stored number in a number column. ViewerFormat says the cell's number
	// format shows by the settings of whoever opens the workbook.
	DateAsNumber bool `json:"date_as_number"`
	ViewerFormat bool `json:"viewer_format"`
	// Misfit says why the value does not fit its type, in the words of a run's
	// report; empty when it fits.
	Misfit string `json:"misfit"`
}

// What became of a row of a sheet: PreviewRow.What.
const (
	// PreviewRowAbove is a row above the header, or one of a sheet whose
	// header was not found.
	PreviewRowAbove  = "above"
	PreviewRowHeader = "header"
	// PreviewRowRead is a row of data.
	PreviewRowRead = "read"
	// PreviewRowDropped is a row a rule dropped: Rule names it as the run's
	// log does (repeated_header, or drop_rows: and its text).
	PreviewRowDropped = "dropped"
	// PreviewRowHeading is a section heading: Rule names the columns that
	// take it and Text is its text.
	PreviewRowHeading = "heading"
	PreviewRowBlank   = "blank"
	// PreviewRowLacks is a row without a column of every_row_has, which
	// fails a run: Rule names the column.
	PreviewRowLacks = "lacks"
	// PreviewRowEnd is the row the table ends at: Rule is ends_at or
	// ends_at_blank_row.
	PreviewRowEnd = "end"
	// PreviewRowBelow is a row below the end.
	PreviewRowBelow = "below"
	// PreviewRowAsStored is a row of a sheet nothing is declared of.
	PreviewRowAsStored = "as_stored"
)

// Why a sheet table ended: PreviewSheet.Ended.
const (
	PreviewEndsAt         = "ends_at"
	PreviewEndsAtBlankRow = "ends_at_blank_row"
	// PreviewEndsWithCells is the end of the cells looked in, and
	// PreviewEndsWithSheet the end of the sheet.
	PreviewEndsWithCells = "cells"
	PreviewEndsWithSheet = "sheet"
)

// PreviewSheet is one sheet of a workbook, row by row.
type PreviewSheet struct {
	Sheet string `json:"sheet"`
	// Hidden says the sheet is hidden. Note says why a sheet nothing is
	// declared of shows no row; empty otherwise.
	Hidden bool   `json:"hidden"`
	Note   string `json:"note"`
	// Cells are the cells looked in, as a range is written; nil for the
	// whole sheet.
	Cells *string `json:"cells"`
	// HeaderFirst and HeaderLast are the header's rows; nil where it was
	// not found, and in a sheet table with none.
	HeaderFirst *int64 `json:"header_first"`
	HeaderLast  *int64 `json:"header_last"`
	// Columns are where each column of the data was found, in the
	// pipeline's order, and NameParts what the sheet's name gives each name
	// part of the sheet pattern.
	Columns   []PreviewSheetColumn `json:"columns"`
	NameParts []PreviewNamePart    `json:"name_parts"`
	// NotLoaded are the headed columns the pipeline does not load, each with
	// its column's number from 1.
	NotLoaded []PreviewFileColumn `json:"not_loaded"`
	// HiddenRows are the hidden rows that were read as data, and
	// HiddenColumns the hidden columns a loaded column is in, by letter;
	// for a sheet nothing is declared of, every hidden column. Hidden rows
	// and columns are loaded as any other.
	HiddenRows    []PreviewRowSpan `json:"hidden_rows"`
	HiddenColumns []string         `json:"hidden_columns"`
	// RowsRead is how many rows of data the sheet gave: for a sheet nothing
	// is declared of, how many of its rows hold a cell. Dropped is how many
	// rows each rule dropped, as a run's log counts them.
	RowsRead int64            `json:"rows_read"`
	Dropped  []PreviewDropped `json:"dropped"`
	// Ended says why the table ended and EndedAfter is the last row before
	// its end; nil for a sheet that was not read to its table's end.
	Ended      *string `json:"ended"`
	EndedAfter *int64  `json:"ended_after"`
	// Rows are what became of each row, in the sheet's order. Rows next to
	// each other that became the same are one entry, but for the rows of
	// data that are shown with their values.
	Rows []PreviewRow `json:"rows"`
}

// PreviewRowSpan is a run of rows, ends included.
type PreviewRowSpan struct {
	First int64 `json:"first"`
	Last  int64 `json:"last"`
}

// PreviewDropped is how many rows of a sheet one rule dropped.
type PreviewDropped struct {
	Rule string `json:"rule"`
	Rows int64  `json:"rows"`
}

// PreviewNamePart is what a sheet's name gives one name part of the sheet
// pattern.
type PreviewNamePart struct {
	Column string `json:"column"`
	Value  string `json:"value"`
}

// PreviewSheetColumn is where one column of the data was found on a sheet.
type PreviewSheetColumn struct {
	Column string `json:"column"`
	// Header is what the header says of it, joined over the header's rows,
	// and Letter its column on the sheet. Each is nil for a column that is
	// no cell of the row, and for one the sheet lacks.
	Header *string `json:"header"`
	Letter *string `json:"letter"`
	// Note says what else there is to know of it; empty when nothing.
	Note string `json:"note"`
}

// PreviewRow is what became of one row of a sheet, or of a run of rows.
type PreviewRow struct {
	// Row is the row's number, and Last that of the last row of the run:
	// the same for one row.
	Row  int64 `json:"row"`
	Last int64 `json:"last"`
	// What is one of the PreviewRow constants, which say what Rule and Text
	// hold.
	What string `json:"what"`
	Rule string `json:"rule"`
	Text string `json:"text"`
	// Hidden says the row is hidden in the workbook.
	Hidden bool `json:"hidden"`
	// ValuesShown says the row is a row of data shown with its values.
	// Values are then its values, one for each column of the data the
	// pipeline loads; empty for a row of data that is not among those
	// shown, and for any other row.
	ValuesShown bool                `json:"values_shown"`
	Values      []PreviewSheetValue `json:"values"`
	// Cells are the cells of a row that is neither data nor blank, as the
	// workbook stores them: of the first row of a run. Empty for any other
	// row.
	Cells []PreviewCell `json:"cells"`
}

// PreviewCell is one cell as a workbook stores it.
type PreviewCell struct {
	// At is the cell's address, such as B7.
	At string `json:"at"`
	// Kind is what it holds (number, text, boolean, error, ISO date, formula
	// with no saved value) and Stored its stored value.
	Kind   string `json:"kind"`
	Stored string `json:"stored"`
	// Format is the code of a number's number format; nil for General and
	// for a cell that holds no number.
	Format *string `json:"format"`
	// Shown is the number as shown: what a text column loads from the cell
	// under that format. Nil for a cell with no format, and for one scoot
	// does not show, which fails in a text column.
	Shown *string `json:"shown"`
}

// PreviewCompared is a whole file set compared by its footers.
type PreviewCompared struct {
	// Files is how many files were compared, and Bytes their size.
	Files int64 `json:"files"`
	Bytes int64 `json:"bytes"`
	// Differ is the first column the files do not agree on; nil when they
	// agree on every column the pipeline loads.
	Differ *PreviewDifference `json:"differ"`
}

// PreviewDifference is a column two files of one file set disagree on. One
// has it as OneType; Other has it as OtherType, or lacks it when that is
// nil.
type PreviewDifference struct {
	Column    string  `json:"column"`
	One       string  `json:"one"`
	OneType   string  `json:"one_type"`
	Other     string  `json:"other"`
	OtherType *string `json:"other_type"`
}
