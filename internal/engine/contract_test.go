package engine_test

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
)

// The contract tests (step 1 spec, section 15 "Contracts"): every code set
// and every JSON field name below is stable. Values and fields may be
// added; none may be renamed or removed. These lists are written out by
// hand from the spec: when one fails, the change broke the contract, not
// the test.

// codeSets are the closed sets, by their Go type, as the spec spells them.
var codeSets = map[string][]string{
	"ErrorCode": {
		"invalid_project", "no_project", "unknown_environment", "selector_matches_nothing", "empty_selection",
		"engine_version_mismatch", "missing_env_var", "environment_unreachable",
		"state_schema_newer", "state_schema_older", "state_unwritable", "unknown_run", "unknown_pipeline", "preview_refused", "suggest_refused", "reread_refused", "sweep_refused",
		"files_refused", "target_lock_held", "source_unreachable", "internal", "project_exists",
	},
	"PipelineErrorCode": {
		// The block codes.
		"target_not_managed", "strategy_changed", "group_by_changed", "definition_change_needs_full_refresh",
		"source_unreachable", "source_metadata_failed", "refused_type", "code_page_string_in_query",
		"multi_byte_code_page_override", "override_column_missing", "invalid_column_names",
		"column_name_collision", "rename_column_missing", "invalid_chunk_values",
		"invalid_clustered_index", "invalid_group_by", "missing_database", "missing_schema",
		"invalid_key", "key_changed", "invalid_watermark", "load_state_damaged", "reread_refused",
		"collation_changed", "no_matching_file", "ambiguous_file_name", "invalid_name_part", "invalid_file_name", "changed_file", "loaded_files_missing", "loaded_file_renamed", "files_differ", "settling_time_unknown",
		// The codes of a failure while running.
		"target_lock_held", "extract_failed", "empty_extract", "check_failed", "load_failed",
		"lock_timeout", "apply_failed", "outcome_unknown", "state_schema_newer",
	},
	"SkipCode": {"protected", "run_key"},
	"Action":   {"truncate_and_switch", "replace_table", "create_table", "insert", "replace_groups", "discard_and_reload", "merge"},
	// running is what status shows of a run that has not finished.
	"Outcome":              {"succeeded", "failed", "skipped", "interrupted", "running"},
	"PlanOutcome":          {"would_run", "skipped", "blocked"},
	"WarningCode":          {"loaded_files_without_target", "file_pattern_backslash", "file_name_case", "held_while_settling", "unknown_string_length", "unconstrained_number", "undeclared_type", "reads_every_row", "source_changed", "same_content_loaded", "accepted_files_read", "changed_file_read_again", "loaded_files_gone", "loaded_files_empty", "loaded_files_missing", "loaded_files_lack_column", "root_moved", "reading_changed", "settled_for_no_effect"},
	"ReadReason":           {"record", "first_run", "full_refresh", "watermark_missing", "watermark_changed", "column_added", "no_value_recorded", "no_watermark", "new_files", "reread", "loaded_files_missing"},
	"DefinitionChangeCode": {"column_added", "column_removed", "type_changed", "nullability_changed", "clustered_index_changed", "source_type_changed"},
	"EventKind":            {"run_started", "pipeline_started", "stage_finished", "stage_progress", "pipeline_finished", "run_finished", "log", "chunk_finished", "attempt_retried", "file_finished", "files_fetched"},
	"Stage":                {"extract", "check", "load", "apply"},
	"FileReason":           {"new", "changed", "accepted", "group_read_again", "reread"},
	"Level":                {"debug", "info", "warn", "error"},
	"CheckCode": {
		"engine_version", "ca_bundle", "temp_dir", "memory_limit", "env_var_set",
		"environment_connects", "state_schema", "database_exists", "create_schema_right", "source_connects",
	},
	"DoctorWarningCode": {"orphan_load_table", "load_tables_unread", "target_without_pipeline", "targets_unread", "short_password", "dev_build", "settled_for_without_mlsd"},
}

// declared reads the package's source for the string constants of each
// named type.
func declared(t *testing.T) map[string][]string {
	t.Helper()
	paths, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]string{}
	fset := token.NewFileSet()
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.CONST {
				continue
			}
			for _, spec := range gen.Specs {
				vs := spec.(*ast.ValueSpec)
				typ, ok := vs.Type.(*ast.Ident)
				if !ok {
					continue
				}
				for _, v := range vs.Values {
					if lit, ok := v.(*ast.BasicLit); ok && lit.Kind == token.STRING {
						s, _ := strconv.Unquote(lit.Value)
						out[typ.Name] = append(out[typ.Name], s)
					}
				}
			}
		}
	}
	return out
}

func TestEveryCodeSetKeepsEveryValueAsSpelled(t *testing.T) {
	have := declared(t)
	for typ, want := range codeSets {
		for _, v := range want {
			if !slices.Contains(have[typ], v) {
				t.Errorf("%s has no value %q: a value of a code set was renamed or removed", typ, v)
			}
		}
	}
}

// jsonKeys are the top-level keys of a value marshalled.
func jsonKeys(t *testing.T, v any) []string {
	t.Helper()
	doc, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(doc, &m); err != nil {
		t.Fatal(err)
	}
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestEveryJSONDocumentKeepsEveryFieldName(t *testing.T) {
	documents := []struct {
		name   string
		value  any
		fields []string
	}{
		{"the validate result", engine.ValidateResult{}, []string{"valid", "files", "env_vars", "problems"}},
		{"the init result", engine.InitResult{}, []string{"project", "project_dir", "created", "changed", "kept", "env_vars", "next_commands"}},
		{"the plan result", engine.PlanResult{}, []string{
			"project", "environment", "full_refresh", "reread", "reread_from", "sweep", "run_key", "state_schema_exists", "summary", "pipelines",
		}},
		{"the plan summary", engine.PlanSummary{}, []string{"selected", "would_run", "blocked", "skipped", "warnings"}},
		{"a pipeline's part of a plan", engine.PipelinePlan{}, []string{
			"pipeline", "source", "source_type", "target", "strategy", "group_by", "key", "clustered_index", "outcome", "action",
			"first_run", "grants_lost", "creates_schema", "target_rows", "definition", "definition_changes",
			"warnings", "block", "skip", "watermark", "sweep", "files", "values_statement_ran",
		}},
		{"the files of a plan", engine.PlanFiles{}, []string{"listed", "matched", "hidden", "settling", "loaded", "fetched", "file_set"}},
		{"what a plan fetched", engine.PlanFetched{}, []string{"files", "bytes", "compared", "hashed"}},
		{"a data file of a plan's file set", engine.PlanFile{}, []string{"name", "reason", "name_parts"}},
		{"the sweep of a plan", engine.PlanSweep{}, []string{"compares", "no_effect"}},
		{"the watermark of a plan", engine.PlanWatermark{}, []string{"column", "recorded", "overlap", "reads_from", "reason"}},
		{"the watermark of a pipeline run", engine.RunWatermark{}, []string{
			"column", "recorded", "overlap", "reads_from", "reason", "value", "rows_without_value", "rows_ahead",
			"late_rows", "furthest_late",
		}},
		{"a definition column", engine.DefinitionColumn{}, []string{"column", "type", "nullable"}},
		{"a definition change", engine.DefinitionChange{}, []string{"change", "column", "from", "to"}},
		{"a side of a definition change", engine.DefinitionSide{}, []string{"type", "nullable", "clustered_index"}},
		{"a warning", engine.Warning{}, []string{"code", "column", "message"}},
		{"a block", engine.Block{}, []string{"code", "message"}},
		{"the status result", engine.StatusResult{}, []string{"project", "environment", "state_schema_exists", "run", "pipelines", "runs", "history"}},
		{"a run in the list of recent runs", engine.ListedRun{}, []string{"run_id", "outcome", "run_key", "started_at", "duration_ms"}},
		{"the history of a status", engine.PipelineHistory{}, []string{"pipeline", "target", "in_project", "failure", "definition_history", "load_state", "loaded_files", "pipeline_runs"}},
		{"the loaded files of a history", engine.LoadedFilesSummary{}, []string{"files", "accepted", "newest"}},
		{"the newest loaded file of a history", engine.NewestLoadedFile{}, []string{"file_name", "loaded_at", "run_id"}},
		{"the load state of a history", engine.LoadState{}, []string{"key", "watermark", "damaged", "being_written"}},
		{"a recorded watermark", engine.RecordedWatermark{}, []string{"column", "value", "run_id", "written_at"}},
		{"an entry of a definition history", engine.DefinitionEntry{}, []string{
			"entry", "run_id", "recorded_at", "unreadable", "columns", "clustered_index", "compared_with", "changes",
		}},
		{"a column of an entry", engine.DefinitionEntryColumn{}, []string{"column", "type", "nullable", "source_type"}},
		{"a change an entry shows", engine.DefinitionEntryChange{}, []string{"change", "column", "from", "to"}},
		{"a side of such a change", engine.DefinitionEntrySide{}, []string{"type", "nullable", "source_type", "clustered_index"}},
		{"the failure of a history", engine.FailingSince{}, []string{"last_success", "first_failure", "declaration_changed", "not_recorded"}},
		{"a pipeline run a history points to", engine.PipelineRunRef{}, []string{"run_id", "started_at"}},
		{"the run of a status", engine.StatusRun{}, []string{
			"run_id", "outcome", "run_key", "select", "exclude", "started_at", "finished_at",
			"engine_version", "full_refresh", "reread", "sweep", "invoked_by",
		}},
		{"a pipeline's part of a status", engine.PipelineStatus{}, []string{
			"pipeline", "target", "outcome", "run_id", "started_at", "duration_ms", "rows_extracted", "rows_inserted",
			"rows_deleted", "groups_replaced", "error", "last_success_at",
			"strategy", "group_by", "discarded", "extract_ms", "check_ms", "load_ms", "apply_ms",
			"skip_reason", "definition_change",
			"declaration_fingerprint", "source", "source_kind", "source_object", "total_rows",
			"read_from", "read_to", "read_reason", "late_rows", "furthest_late", "sweep", "not_recorded",
			"file_pattern", "files_listed", "files_matched", "files_read", "files_left_out", "rows_dropped", "files_changed", "files_group_read_again", "files_reread", "files_settling",
		}},
		{"the list of loaded files", engine.FilesListResult{}, []string{
			"project", "environment", "pipeline", "target", "state_schema_exists", "list_exists", "damaged", "files",
		}},
		// The columns of _scoot.loaded_files.
		{"a loaded file", engine.LoadedFile{}, []string{
			"project", "target", "file_name", "size_bytes", "modified_at", "etag", "sha256", "rows_loaded",
			"loaded_at", "run_id", "pipeline", "accepted", "accepted_by",
		}},
		{"the files forgotten", engine.FilesForgetResult{}, []string{"project", "environment", "pipeline", "target", "strategy", "dry_run", "files"}},
		{"the files accepted", engine.FilesAcceptResult{}, []string{"project", "environment", "pipeline", "target", "strategy", "dry_run", "files", "already_loaded"}},
		{"an accepted file", engine.AcceptedFile{}, []string{"file_name", "size_bytes", "sha256", "changed"}},
		{"a problem", engine.Problem{}, []string{"path", "line", "column", "message"}},
		{"the engine error", engine.Error{}, []string{"code", "message", "problems"}},
		{"the run result", engine.RunResult{}, []string{
			"run_id", "project", "environment", "run_key", "full_refresh", "reread", "reread_from", "sweep", "outcome",
			"started_at", "finished_at", "duration_ms", "counts", "pipelines",
		}},
		{"the run counts", engine.RunCounts{}, []string{"succeeded", "failed", "skipped", "interrupted", "not_started"}},
		{"a pipeline's part of a run", engine.PipelineResult{}, []string{
			"pipeline", "target", "strategy", "key", "outcome", "skip", "error", "rows_extracted", "rows_inserted",
			"rows_deleted", "groups_replaced", "extract_ms", "check_ms", "load_ms", "apply_ms", "watermark", "sweep",
		}},
		{"the sweep of a pipeline run", engine.RunSweep{}, []string{"compared", "missing", "different", "not_at_source", "ranges", "ms"}},
		{"a pipeline error", engine.PipelineError{}, []string{"code", "message", "sql_error_number"}},
		{"a skip", engine.Skip{}, []string{"code", "message"}},
		{"the doctor result", engine.DoctorResult{}, []string{"checks", "warnings", "summary"}},
		{"a doctor check", engine.Check{}, []string{"check", "subject", "ok", "message"}},
		{"a doctor warning", engine.DoctorWarning{}, []string{"code", "subject", "message", "statement"}},
		{"the doctor summary", engine.DoctorSummary{}, []string{"checks", "failed", "warnings"}},
		{"an event", engine.Event{}, []string{
			"event", "level", "run_id", "pipeline", "stage", "rows", "duration_ms", "file", "bytes", "files", "outcome", "counts", "error", "code", "message",
		}},
	}
	for _, d := range documents {
		have := jsonKeys(t, d.value)
		for _, f := range d.fields {
			if !slices.Contains(have, f) {
				t.Errorf("%s has no field %q: a field was renamed or removed", d.name, f)
			}
		}
	}
}

// An engine error made by Errorf has a list of problems that is empty, not
// null, as every list of the contract is.
func TestAnEngineErrorWithNoProblemsMarshalsAnEmptyList(t *testing.T) {
	doc, err := json.Marshal(engine.Errorf(engine.CodeUnknownRun, "there is no run %s", "r1"))
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"code":"unknown_run","message":"there is no run r1","problems":[]}`; string(doc) != want {
		t.Errorf("got %s, want %s", doc, want)
	}
}
