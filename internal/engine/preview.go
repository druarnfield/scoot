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
	// Columns are the columns the pipeline loads, in the order it lists
	// them, each against the file's column of its name. A pipeline that
	// lists none loads every column of the file.
	Columns []PreviewColumn `json:"columns"`
	// NotLoaded are the file's columns the pipeline does not load.
	NotLoaded []PreviewFileColumn `json:"not_loaded"`
	// Compared is the whole file set compared; nil unless it was asked for.
	Compared *PreviewCompared `json:"compared"`
	// Problems are what a run would fail on, as far as the file shows it.
	Problems []string `json:"problems"`
}

// PreviewColumn is one column a pipeline loads, against its data file.
type PreviewColumn struct {
	Column string `json:"column"`
	// Declared is the type the pipeline declares for it; nil when it
	// declares none.
	Declared *string `json:"declared"`
	// Optional says the pipeline lets a file lack it.
	Optional bool `json:"optional"`
	// InFile is the column's name as the file writes it, and FileType the
	// type the file states; both nil when the file lacks the column.
	InFile   *string `json:"in_file"`
	FileType *string `json:"file_type"`
	// LandsAs is the SQL Server type the column lands as; nil when nothing
	// gives it one.
	LandsAs *string `json:"lands_as"`
	// Note says what a reader should know of the column; empty when there
	// is nothing to say.
	Note string `json:"note"`
}

// PreviewFileColumn is one column of a data file.
type PreviewFileColumn struct {
	Name string `json:"name"`
	// Type is the type the file states.
	Type string `json:"type"`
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
