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
	// for every one. The whole file is read whatever is shown.
	MaxRecords int64 `json:"max_records"`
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
