package engine

import (
	"os"
	"path/filepath"
	"runtime"
)

// DoctorRequest is what Doctor takes. An empty ProjectDir means outside a
// project: only the checks that need none run. An empty Environment means
// the project's default.
type DoctorRequest struct {
	ProjectDir  string `json:"project_dir"`
	Environment string `json:"environment"`
}

// DoctorResult is what Doctor found. It is the `doctor --format json`
// document.
type DoctorResult struct {
	// Checks are the checks that could be evaluated, in the order they were
	// made. A check that depends on one that failed is left out.
	Checks []Check `json:"checks"`
	// Warnings stop nothing and never change the exit code.
	Warnings []DoctorWarning `json:"warnings"`
	Summary  DoctorSummary   `json:"summary"`
}

// Check is one thing this machine or container needs in order to run, tested now.
type Check struct {
	Check CheckCode `json:"check"`
	// Subject is what was checked: the engine, a path, a variable's
	// name, the environment, a database, a source.
	Subject string `json:"subject"`
	OK      bool   `json:"ok"`
	Message string `json:"message"`
}

// CheckCode names a check, from a closed set.
type CheckCode string

const (
	CheckEngineVersion       CheckCode = "engine_version"
	CheckCABundle            CheckCode = "ca_bundle"
	CheckTempDir             CheckCode = "temp_dir"
	CheckMemoryLimit         CheckCode = "memory_limit"
	CheckEnvVarSet           CheckCode = "env_var_set"
	CheckEnvironmentConnects CheckCode = "environment_connects"
	CheckStateSchema         CheckCode = "state_schema"
	CheckDatabaseExists      CheckCode = "database_exists"
	CheckCreateSchemaRight   CheckCode = "create_schema_right"
	CheckSourceConnects      CheckCode = "source_connects"
)

// DoctorWarning is something found that an operator may want to act on.
type DoctorWarning struct {
	Code    DoctorWarningCode `json:"code"`
	Subject string            `json:"subject"`
	Message string            `json:"message"`
	// Statement is the statement that would remove an orphan load table,
	// for the operator to run; nil for every other warning.
	Statement *string `json:"statement"`
}

// DoctorWarningCode is a code from the closed set of doctor's warnings.
type DoctorWarningCode string

const (
	DoctorOrphanLoadTable       DoctorWarningCode = "orphan_load_table"
	DoctorLoadTablesUnread      DoctorWarningCode = "load_tables_unread"
	DoctorTargetWithoutPipeline DoctorWarningCode = "target_without_pipeline"
	DoctorTargetsUnread         DoctorWarningCode = "targets_unread"
	DoctorShortPassword         DoctorWarningCode = "short_password"
	DoctorDevBuild              DoctorWarningCode = "dev_build"
	// DoctorSettledForWithoutMLSD is an FTP source whose server lists no time
	// a file's age can be told from, with pipelines that declare settled_for
	// on it: each of their runs is blocked.
	DoctorSettledForWithoutMLSD DoctorWarningCode = "settled_for_without_mlsd"
)

// DoctorSummary counts what the result reports.
type DoctorSummary struct {
	// Checks counts the checks reported, not the ones left out.
	Checks   int `json:"checks"`
	Failed   int `json:"failed"`
	Warnings int `json:"warnings"`
}

// ProjectFileName is the file that makes a directory a project.
const ProjectFileName = "scoot_project.yaml"

// SubjectEngine is the subject of a check or a warning about the engine
// itself.
const SubjectEngine = "engine"

// The variables that say where the working data goes and how much memory
// DuckDB may use (step 1 spec, section 16, "Working data").
const (
	EnvTempDir     = "SCOOT_TEMP_DIR"
	EnvMemoryLimit = "SCOOT_MEMORY_LIMIT"
)

// DefaultTempDir is where DuckDB spills when EnvTempDir is unset: /tmp/scoot,
// or on Windows `scoot` under the user's temp directory.
func DefaultTempDir() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(os.TempDir(), "scoot")
	}
	return "/tmp/scoot"
}

// EnvXMLATrace names the variable that switches the XMLA trace on: the path
// of a file the plaintext of the wire of every SSAS connection is appended
// to (SSAS spec #123, section 13). It is the only way to switch it on; no
// project file has a key for it.
const EnvXMLATrace = "SCOOT_XMLA_TRACE"

// The variables Go's TLS reads for the CA bundle a server's certificate is
// checked against.
const (
	EnvCAFile = "SSL_CERT_FILE"
	EnvCADir  = "SSL_CERT_DIR"
)
