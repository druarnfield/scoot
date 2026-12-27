package engine

// FilesListRequest is what ListFiles takes.
type FilesListRequest struct {
	ProjectDir string `json:"project_dir"`
	// Environment names the environment; empty means the project's default.
	Environment string `json:"environment"`
	// Pipeline is the exact name of one pipeline that reads data files.
	Pipeline string `json:"pipeline"`
	// Files are exact names of data files or file patterns; empty lists every
	// loaded file.
	Files []string `json:"files"`
}

// FilesChangeRequest is what ForgetFiles and AcceptFiles take.
type FilesChangeRequest struct {
	ProjectDir string `json:"project_dir"`
	// Environment names the environment; empty means the project's default.
	Environment string `json:"environment"`
	// Pipeline is the exact name of one pipeline that reads data files.
	Pipeline string `json:"pipeline"`
	// Files are exact names of data files or file patterns, at least one.
	Files []string `json:"files"`
	// DryRun has the result say what would change, and writes nothing.
	DryRun bool `json:"dry_run"`
}

// FilesListResult is a target's list of loaded files. It is the `files list
// --format json` document. Nothing was written to read it.
type FilesListResult struct {
	Project     string `json:"project"`
	Environment string `json:"environment"`
	Pipeline    string `json:"pipeline"`
	// Target is the target as one three-part name.
	Target string `json:"target"`
	// StateSchemaExists is false when the environment has no state schema
	// yet: there is then no list.
	StateSchemaExists bool `json:"state_schema_exists"`
	// ListExists is false when the target has no list of loaded files, which
	// is not a list with no file in it.
	ListExists bool `json:"list_exists"`
	// Damaged is why the record beside the list cannot be read; nil when it
	// can, and when there is none.
	Damaged *string `json:"damaged"`
	// Files are the loaded files asked for, in the order of their names.
	Files []LoadedFile `json:"files"`
}

// LoadedFile is one loaded file. Its fields are the columns of
// _scoot.loaded_files. Times are UTC, RFC 3339.
type LoadedFile struct {
	Project string `json:"project"`
	// Target is the target's three-part name in lower case, as the list
	// holds it.
	Target string `json:"target"`
	// FileName is the file's name under its source's root.
	FileName string `json:"file_name"`
	// SizeBytes, ModifiedAt and ETag are the listing its bytes were read
	// under. ModifiedAt has seven decimals. ETag is an S3 object's; nil for a
	// file of any other source.
	SizeBytes  int64   `json:"size_bytes"`
	ModifiedAt string  `json:"modified_at"`
	ETag       *string `json:"etag"`
	// SHA256 is that of its bytes, as 64 hexadecimal characters in lower case.
	SHA256 string `json:"sha256"`
	// RowsLoaded are the rows a file of this name gave the extract when scoot
	// last loaded it; zero for an accepted file scoot never loaded.
	RowsLoaded int64 `json:"rows_loaded"`
	// LoadedAt is when it was loaded, or accepted.
	LoadedAt string `json:"loaded_at"`
	// RunID is the run that loaded it, which may no longer be in the run
	// record; nil for an accepted file, which no run loaded.
	RunID    *string `json:"run_id"`
	Pipeline string  `json:"pipeline"`
	// Accepted says an operator recorded it without scoot loading it, and
	// AcceptedBy who: the SQL Server login and the client host name.
	Accepted   bool    `json:"accepted"`
	AcceptedBy *string `json:"accepted_by"`
}

// FilesForgetResult is what ForgetFiles took out of a target's list of loaded
// files, or under a dry run would take.
type FilesForgetResult struct {
	Project     string `json:"project"`
	Environment string `json:"environment"`
	Pipeline    string `json:"pipeline"`
	Target      string `json:"target"`
	// Strategy is as the pipeline declares it.
	Strategy string `json:"strategy"`
	DryRun   bool   `json:"dry_run"`
	// Files are as the list held them, in the order of their names.
	Files []LoadedFile `json:"files"`
}

// FilesAcceptResult is what AcceptFiles recorded in a target's list of loaded
// files, or under a dry run would record.
type FilesAcceptResult struct {
	Project     string `json:"project"`
	Environment string `json:"environment"`
	Pipeline    string `json:"pipeline"`
	Target      string `json:"target"`
	// Strategy is as the pipeline declares it.
	Strategy string `json:"strategy"`
	DryRun   bool   `json:"dry_run"`
	// Files are the files accepted, in the order of their names.
	Files []AcceptedFile `json:"files"`
	// AlreadyLoaded are the names of those asked for that the list holds with
	// the bytes they have now. Nothing is recorded of them.
	AlreadyLoaded []string `json:"already_loaded"`
}

// AcceptedFile is one data file recorded as loaded without loading it.
type AcceptedFile struct {
	FileName string `json:"file_name"`
	// SizeBytes and SHA256 are of the bytes it had when it was accepted.
	SizeBytes int64  `json:"size_bytes"`
	SHA256    string `json:"sha256"`
	// Changed says it was a changed file: the list held its name with other
	// bytes, whose place it takes.
	Changed bool `json:"changed"`
}
