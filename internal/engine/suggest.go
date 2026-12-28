package engine

// SuggestRequest is what Suggest takes.
type SuggestRequest struct {
	ProjectDir string `json:"project_dir"`
	// Of is what to draft a declaration of: the name of a pipeline that
	// reads workbooks, whose newest matching workbook is drafted from, or
	// the path of a workbook, which needs no project.
	Of string `json:"of"`
	// Sheet names the sheet the table is on, by its name or a pattern in
	// Excel's wildcards, and Range the cells of it to look in, as
	// excel.range is written. Empty to have them guessed.
	Sheet string `json:"sheet"`
	Range string `json:"range"`
	// HeaderFirst and HeaderLast are the first and the last row of the
	// header; 0 to have the header found.
	HeaderFirst int64 `json:"header_first"`
	HeaderLast  int64 `json:"header_last"`
	// PasswordEnv names the environment variable that holds the password of
	// an encrypted workbook given by its path; empty for a workbook that
	// needs none. A pipeline declares its own, as excel.password.
	PasswordEnv string `json:"password_env"`
	// MaxRecords is how many rows of data the preview shows with their
	// values, 0 for every one.
	MaxRecords int64 `json:"max_records"`
	// LastRecords is how many of the last rows of data of each sheet the
	// preview shows with their values too; 0 for none.
	LastRecords int64 `json:"last_records"`
}

// SuggestResult is a draft declaration of one sheet table and what it
// reads. Its text is no contract.
type SuggestResult struct {
	// Workbook is the workbook the draft was made from, and Sheet the sheet.
	Workbook string `json:"workbook"`
	Sheet    string `json:"sheet"`
	// Draft is the draft, as a pipeline file. Its source, target and
	// strategy are blank, so validate refuses it as it stands.
	Draft string `json:"draft"`
	// Preview is what a pipeline run would read through the draft, were its
	// blanks filled in: the run's own read of the workbook. Nil where the
	// draft could not be read back as a pipeline, which Unread says.
	Preview *PreviewResult `json:"preview"`
	// Unread are the problems of a draft that is no pipeline file even with
	// its blanks filled in; empty otherwise.
	Unread []string `json:"unread"`
}
