package engine

// Options are what the engine's constructor takes. The zero value is usable:
// no variable is set, events are dropped, and the minimum level is info.
type Options struct {
	// LookupEnv looks up an environment variable, as os.LookupEnv does. The
	// engine reads every variable through it and never from the process.
	LookupEnv func(name string) (value string, ok bool)
	// EnvFile is the env file LookupEnv finds variables in beside the shell, for
	// the message about one that neither has; empty where none was read.
	EnvFile string
	// Sink receives the events of a run. Only Run emits events.
	Sink Sink
	// MinLevel is the lowest level of event the sink is sent.
	MinLevel Level
	// StagePoints is for the crash-safety tests only. It holds nothing
	// unless scoot is built with the tag scoot_stagepoints.
	StagePoints StagePoints
}

// Sink receives events. The engine calls it synchronously and in order, never
// from two goroutines at once for one run.
type Sink interface {
	Event(Event)
}

// Level is the level of an event or a log line.
type Level string

const (
	LevelDebug Level = "debug"
	LevelInfo  Level = "info"
	LevelWarn  Level = "warn"
	LevelError Level = "error"
)

// Event is one flat value. Fields that do not apply are nil.
type Event struct {
	Event    EventKind `json:"event"`
	Level    Level     `json:"level"`
	RunID    *string   `json:"run_id"`
	Pipeline *string   `json:"pipeline"`
	Stage    *Stage    `json:"stage"`
	// Rows is the rows a stage handled, or a data file gave the extract.
	Rows       *int64 `json:"rows"`
	DurationMS *int64 `json:"duration_ms"`
	// File is the data file a file_finished event is of, by its name under
	// its source's root, and Bytes its size. Of a files_fetched event Bytes
	// is the size of the files it fetched together.
	File  *string `json:"file"`
	Bytes *int64  `json:"bytes"`
	// RowsDropped is how many rows of the data file of a file_finished
	// event the pipeline's rules dropped, and Dropped the count for each
	// rule, by the rule's name. Both are nil for any other event.
	RowsDropped *int64           `json:"rows_dropped"`
	Dropped     map[string]int64 `json:"dropped"`
	// Files is how many data files a files_fetched event is of.
	Files *int64 `json:"files"`
	// Outcome is a pipeline run's or a run's outcome.
	Outcome *Outcome `json:"outcome"`
	// Error is why a pipeline run failed.
	Error *PipelineError `json:"error"`
	// Counts is filled by run_finished: the same counts as the result.
	Counts *RunCounts `json:"counts"`
	// Code is the warning code of a warning line that has one.
	Code *WarningCode `json:"code"`
	// Message is the event in words. Its wording is not a contract.
	Message string `json:"message"`
}

// EventKind is a value of an event's `event` field, from a closed set.
type EventKind string

const (
	EventRunStarted       EventKind = "run_started"
	EventPipelineStarted  EventKind = "pipeline_started"
	EventStageFinished    EventKind = "stage_finished"
	EventStageProgress    EventKind = "stage_progress"
	EventPipelineFinished EventKind = "pipeline_finished"
	EventRunFinished      EventKind = "run_finished"
	EventLog              EventKind = "log"
	// EventChunkFinished is one chunk of a chunked extract that finished:
	// its rows and duration, and its chunk value in the message.
	EventChunkFinished EventKind = "chunk_finished"
	// EventAttemptRetried is one failed attempt at a chunk of an SSAS
	// extract, at an extract that is not chunked, or at the listing of a
	// file source or the fetch of a data file whose connection was lost, that
	// is tried again: a warning, with the chunk value or the file's name, of a
	// chunk or a fetch, and the attempt's cause in the message.
	EventAttemptRetried EventKind = "attempt_retried"
	// EventFileFinished is one data file of a file set that was read to its
	// end: its name, its rows, its bytes and its duration.
	EventFileFinished EventKind = "file_finished"
	// EventFilesFetched is the fetch of a file set from a source whose data
	// files are not on scoot's machine, once it is whole: how many files,
	// their bytes and its duration, which is part of the extract stage's.
	EventFilesFetched EventKind = "files_fetched"
)

// Stage is one of the four stages of a pipeline run.
type Stage string

const (
	StageExtract Stage = "extract"
	StageCheck   Stage = "check"
	StageLoad    Stage = "load"
	StageApply   Stage = "apply"
)
