package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
)

// EnvLogFormat names the variable that chooses the log format when
// --log-format is not given.
const EnvLogFormat = "SCOOT_LOG_FORMAT"

// EnvNoColor turns colour off when it is set, whatever it holds.
const EnvNoColor = "NO_COLOR"

// The values of --log-format. The format is never chosen by looking at
// whether stderr is a terminal.
const (
	logText = "text"
	logJSON = "json"
)

// levels are the values of --log-level, lowest first.
var levels = []engine.Level{engine.LevelDebug, engine.LevelInfo, engine.LevelWarn, engine.LevelError}

// logger writes log lines to stderr, one per event, in the text or the JSON
// form. It is safe to call from several goroutines.
type logger struct {
	mu     sync.Mutex
	w      io.Writer
	json   bool
	colour bool
	min    engine.Level
	now    func() time.Time
	// runID is the run the last event about a run named.
	runID *string
}

// lastRunID is the run the command is running, once an event has named it.
func (l *logger) lastRunID() *string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.runID
}

// logOptions are the log flags a command takes.
type logOptions struct {
	format, level string
}

// add adds the log flags to a command's flags.
func (o *logOptions) add(f flags) flags {
	f["--log-format"] = &o.format
	f["--log-level"] = &o.level
	return f
}

// newLogger is the logger before any flag is read: text, unless the
// variable asks for JSON, at info.
func (a App) newLogger() *logger {
	now := time.Now
	if a.Now != nil {
		now = a.Now
	}
	l := &logger{w: a.Stderr, min: engine.LevelInfo, now: now}
	if v, _ := a.lookupEnv(EnvLogFormat); v == logJSON {
		l.json = true
	}
	l.colour = a.coloured()
	return l
}

// coloured says the log lines are coloured, in the text form.
func (a App) coloured() bool {
	_, noColor := a.lookupEnv(EnvNoColor)
	return a.Terminal && !noColor
}

// applyLog sets the log format and level from a command's flags, falling
// back on the variable for the format.
func (a App) applyLog(o logOptions) error {
	format := o.format
	if format == "" {
		format, _ = a.lookupEnv(EnvLogFormat)
	}
	switch format {
	case "", logText:
		a.log.setJSON(false)
	case logJSON:
		a.log.setJSON(true)
	default:
		return usageError(fmt.Sprintf("--log-format (or %s) is %s or %s, found %q", EnvLogFormat, logText, logJSON, format))
	}
	if o.level == "" {
		return nil
	}
	for _, l := range levels {
		if string(l) == o.level {
			a.log.mu.Lock()
			a.log.min = l
			a.log.mu.Unlock()
			return nil
		}
	}
	return usageError(fmt.Sprintf("--log-level is debug, info, warn or error, found %q", o.level))
}

func (l *logger) setJSON(on bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.json = on
}

func (l *logger) setColour(on bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.colour = on
}

func (l *logger) minLevel() engine.Level {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.min
}

// Event writes one event as one line. The engine has already left out what
// is below the minimum level.
func (l *logger) Event(ev engine.Event) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if ev.RunID != nil {
		l.runID = ev.RunID
	}
	now := l.now().UTC()
	if l.json {
		line, err := json.Marshal(jsonLine{
			Time: now.Format("2006-01-02T15:04:05.000Z"), Level: ev.Level, Msg: ev.Message, RunID: ev.RunID, Event: ev.Event,
			Pipeline: ev.Pipeline, Stage: ev.Stage, Rows: ev.Rows, DurationMS: ev.DurationMS, File: ev.File, Bytes: ev.Bytes, Files: ev.Files,
			RowsDropped: ev.RowsDropped, Dropped: ev.Dropped,
			Outcome: ev.Outcome, Error: ev.Error, Counts: ev.Counts, Code: ev.Code,
		})
		if err != nil {
			line, _ = json.Marshal(jsonLine{Time: now.Format("2006-01-02T15:04:05.000Z"), Level: engine.LevelError,
				Msg: "internal error: a log line could not be written: " + err.Error(), Event: engine.EventLog})
		}
		// A log line that cannot be written has nowhere else to go.
		_, _ = l.w.Write(append(line, '\n'))
		return
	}
	pipeline := "-"
	if ev.Pipeline != nil {
		pipeline = *ev.Pipeline
	}
	level := strings.ToUpper(string(ev.Level))
	if l.colour {
		level = colours[ev.Level] + level + "\x1b[0m"
	}
	_, _ = fmt.Fprintf(l.w, "%s %s %s %s\n", now.Format("2006-01-02T15:04:05Z"), level, pipeline, oneLine(ev.Message))
}

// line writes a line of the CLI's own, about no run.
func (l *logger) line(level engine.Level, msg string) {
	l.Event(engine.Event{Event: engine.EventLog, Level: level, Message: msg})
}

// warnOfXMLATrace warns, in a command that is not a run, that the XMLA trace
// is on. A run's warning is the engine's, a log line of the run; plan and
// doctor have no log lines of the engine's, so the warning is the CLI's own
// and their results are as they are without the trace.
func (a App) warnOfXMLATrace() {
	path, _ := a.lookupEnv(engine.EnvXMLATrace)
	if path == "" || slices.Index(levels, a.log.minLevel()) > slices.Index(levels, engine.LevelWarn) {
		return
	}
	a.log.line(engine.LevelWarn, fmt.Sprintf("%s names %s: what is sent to and received from every SSAS source this command connects to is written there. "+
		"It will hold the real names and data of the cube, so treat it as you would the data, and never attach it to an issue", engine.EnvXMLATrace, path))
}

// problem writes a project problem as validate prints it: a bare `path:line:
// message` line in text, an error line in JSON.
func (l *logger) problem(msg string) {
	l.mu.Lock()
	text := !l.json
	l.mu.Unlock()
	if !text {
		l.line(engine.LevelError, msg)
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	_, _ = fmt.Fprintln(l.w, oneLine(msg))
}

var colours = map[engine.Level]string{
	engine.LevelDebug: "\x1b[2m",
	engine.LevelInfo:  "\x1b[32m",
	engine.LevelWarn:  "\x1b[33m",
	engine.LevelError: "\x1b[31m",
}

// jsonLine is a JSON log line: an event with the time added and the message
// as msg. Every line has time, level, msg, run_id and event; the others are
// left out where they do not apply. The field names and event values are a
// contract.
type jsonLine struct {
	Time       string           `json:"time"`
	Level      engine.Level     `json:"level"`
	Msg        string           `json:"msg"`
	RunID      *string          `json:"run_id"`
	Event      engine.EventKind `json:"event"`
	Pipeline   *string          `json:"pipeline,omitempty"`
	Stage      *engine.Stage    `json:"stage,omitempty"`
	Rows       *int64           `json:"rows,omitempty"`
	DurationMS *int64           `json:"duration_ms,omitempty"`
	File       *string          `json:"file,omitempty"`
	Bytes      *int64           `json:"bytes,omitempty"`
	Files      *int64           `json:"files,omitempty"`
	// RowsDropped and Dropped are a file_finished line's: the rows the
	// pipeline's rules dropped, in all and for each rule.
	RowsDropped *int64                `json:"rows_dropped,omitempty"`
	Dropped     map[string]int64      `json:"dropped,omitempty"`
	Outcome     *engine.Outcome       `json:"outcome,omitempty"`
	Error       *engine.PipelineError `json:"error,omitempty"`
	Counts      *engine.RunCounts     `json:"counts,omitempty"`
	Code        *engine.WarningCode   `json:"code,omitempty"`
}
