package engine

import "fmt"

// Error is the engine error: the operation could not do its job (exit 2).
// Everything else an operation has to say is in its result.
type Error struct {
	Code    ErrorCode `json:"code"`
	Message string    `json:"message"`
	// Problems is filled only by invalid_project; otherwise it is empty.
	Problems []Problem `json:"problems"`
}

// Error is the code and the message, and then an invalid project's first
// problems, so that whoever prints the error alone sees what is wrong.
func (e *Error) Error() string {
	const most = 5
	out := e.Summary()
	for i, p := range e.Problems {
		if i == most {
			return out + fmt.Sprintf("; and %d more", len(e.Problems)-most)
		}
		sep := "; "
		if i == 0 {
			sep = ": "
		}
		out += fmt.Sprintf("%s%s:%d: %s", sep, p.Path, p.Line, p.Message)
	}
	return out
}

// Summary is the error's code and message, without its problems: for
// whoever says each problem on a line of its own.
func (e *Error) Summary() string { return string(e.Code) + ": " + e.Message }

// Errorf is an engine error of a code with a formatted message and no
// problems: the list is empty, never null.
func Errorf(code ErrorCode, format string, args ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...), Problems: []Problem{}}
}

// Problem is one fault in a project file.
type Problem struct {
	Path    string `json:"path"`
	Line    int    `json:"line"`
	Column  int    `json:"column"`
	Message string `json:"message"`
}

// ErrorCode is a code from the closed set of engine error codes. Values may be
// added; none is renamed.
type ErrorCode string

const (
	CodeInvalidProject         ErrorCode = "invalid_project"
	CodeNoProject              ErrorCode = "no_project"
	CodeUnknownEnvironment     ErrorCode = "unknown_environment"
	CodeSelectorMatchesNothing ErrorCode = "selector_matches_nothing"
	CodeEmptySelection         ErrorCode = "empty_selection"
	CodeEngineVersionMismatch  ErrorCode = "engine_version_mismatch"
	CodeMissingEnvVar          ErrorCode = "missing_env_var"
	CodeEnvironmentUnreachable ErrorCode = "environment_unreachable"
	CodeStateSchemaNewer       ErrorCode = "state_schema_newer"
	CodeStateSchemaOlder       ErrorCode = "state_schema_older"
	CodeStateUnwritable        ErrorCode = "state_unwritable"
	CodeUnknownRun             ErrorCode = "unknown_run"
	CodeUnknownPipeline        ErrorCode = "unknown_pipeline"
	// CodePreviewRefused is a preview that cannot be made: the pipeline
	// reads no data file, its format has no preview, no file matches,
	// or its source could not be listed.
	CodePreviewRefused ErrorCode = "preview_refused"
	// CodeSuggestRefused is a draft that cannot be made: what was named is
	// no workbook or no pipeline that reads workbooks, the workbook cannot
	// be read, or no table was found on it.
	CodeSuggestRefused ErrorCode = "suggest_refused"
	// CodeRereadRefused is a reread that is refused as a whole, before the run
	// starts: beside a full refresh, or with an append pipeline selected.
	CodeRereadRefused ErrorCode = "reread_refused"
	// CodeSweepRefused is a sweep that is refused as a whole, before the run
	// starts: beside a full refresh, a reread or a reread from a value.
	CodeSweepRefused ErrorCode = "sweep_refused"
	// CodeFilesRefused is a request about loaded files that is refused as a
	// whole, with nothing written: the pipeline reads no data files, no file
	// was named, a name or a pattern picks none, or a file cannot be read.
	CodeFilesRefused ErrorCode = "files_refused"
	// CodeProjectExists is scoot init in a directory that holds a project
	// file already: nothing was written.
	CodeProjectExists ErrorCode = "project_exists"
	// CodeTargetLockHeld and CodeSourceUnreachable are what stops a pipeline
	// run under the same names, where forgetting or accepting files meets it.
	CodeTargetLockHeld    ErrorCode = "target_lock_held"
	CodeSourceUnreachable ErrorCode = "source_unreachable"
	CodeInternal          ErrorCode = "internal"
)
