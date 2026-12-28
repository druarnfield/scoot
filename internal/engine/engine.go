package engine

import "context"

// Engine is the contract: one operation per command. Each takes a context
// and a request and returns a result and an error. An error means only "the
// operation could not do its job"; everything else is in the result.
//
// An engine is stateless between calls and safe to call concurrently.
type Engine interface {
	// Validate checks a project's files without connecting to anything.
	Validate(context.Context, ValidateRequest) (ValidateResult, error)
	// Plan says what a run would do to each selected pipeline's target,
	// from metadata only: it writes nothing and reads no source row,
	// except those of an SSAS pipeline's values statement, which is run to
	// its end because its rows are the chunk values. The pipeline's own
	// statement is then sent with the first chunk value, and only its
	// schema block is read. A blocked pipeline is in the result, not the
	// error.
	Plan(context.Context, PlanRequest) (PlanResult, error)
	// Run runs the selected pipelines against one environment. A pipeline
	// run that failed is in the result, not the error. Cancelling the
	// context is the only way to stop a run.
	Run(context.Context, RunRequest) (RunResult, error)
	// Doctor reports whether this machine or container can reach what
	// the project needs. It is read-only, and every check that can be evaluated runs
	// even after another fails. A failed check is in the result, not the
	// error.
	Doctor(context.Context, DoctorRequest) (DoctorResult, error)
	// Status reads each selected pipeline's latest outcome, error and last
	// success from the state schema, or one run's pipelines. It never
	// writes.
	Status(context.Context, StatusRequest) (StatusResult, error)
	// ListFiles reads the list of loaded files of one pipeline's target from
	// scoot's records. It connects to no source and never writes.
	ListFiles(context.Context, FilesListRequest) (FilesListResult, error)
	// ForgetFiles takes data files out of that list, under the target's lock,
	// so that the next run treats them as new. It connects to no source and
	// leaves the target as it is. A file that is not in the list refuses the
	// whole request.
	ForgetFiles(context.Context, FilesChangeRequest) (FilesForgetResult, error)
	// AcceptFiles records matching files of one pipeline as loaded without
	// loading them, under the target's lock. It connects to the source and
	// reads each file's bytes to hash them, so that a later change is
	// noticed. A name that matches no file now refuses the whole request.
	AcceptFiles(context.Context, FilesChangeRequest) (FilesAcceptResult, error)
	// Preview shows what one pipeline would read from one of its data
	// files, against what the pipeline declares. It needs only the
	// pipeline's source: it reads no environment and writes nothing. What a
	// run would fail on is in the result, not the error.
	Preview(context.Context, PreviewRequest) (PreviewResult, error)
	// Suggest drafts the declaration of a workbook's sheet table, for a
	// person to check, and previews what the draft reads. It is the one
	// place a guess is made. It needs the workbook, and of a pipeline its
	// source: it reads no environment and writes nothing, the draft
	// included.
	Suggest(context.Context, SuggestRequest) (SuggestResult, error)
}

// ValidateRequest is what Validate takes.
type ValidateRequest struct {
	ProjectDir string `json:"project_dir"`
}

// ValidateResult is what Validate found. It is the `validate --format json`
// document.
type ValidateResult struct {
	// Valid is true when there is no problem.
	Valid bool `json:"valid"`
	// Files are the project files read, relative to the project directory.
	Files []string `json:"files"`
	// EnvVars are the environment variables the project refers to: names
	// only, sorted.
	EnvVars []string `json:"env_vars"`
	// Problems are in file order, then by line.
	Problems []Problem `json:"problems"`
}
