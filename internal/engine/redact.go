package engine

import (
	"errors"
	"slices"
	"strings"
)

// MinRedactedLength is the shortest password value that is redacted. A
// shorter one would turn ordinary words into *** (doctor warns about it).
const MinRedactedLength = 6

// Redacted is what a password value is replaced with.
const Redacted = "***"

// Redactor replaces password values with *** in everything that leaves the
// engine. The zero value redacts nothing.
type Redactor struct {
	// values are the strings to replace, longest first, so that a value
	// containing another is replaced whole.
	values []string
}

// NewRedactor redacts the given password values. Values shorter than
// MinRedactedLength are kept as they are. A value with a quote is also
// redacted in its quote-doubled form, as a SQL literal writes it.
func NewRedactor(passwords ...string) Redactor {
	var values []string
	for _, p := range passwords {
		if len(p) < MinRedactedLength {
			continue
		}
		values = append(values, p)
		if doubled := strings.ReplaceAll(p, "'", "''"); doubled != p {
			values = append(values, doubled)
		}
	}
	slices.SortFunc(values, func(a, b string) int { return len(b) - len(a) })
	return Redactor{values: slices.Compact(values)}
}

// String replaces every occurrence of each password value.
func (r Redactor) String(s string) string {
	for _, v := range r.values {
		s = strings.ReplaceAll(s, v, Redacted)
	}
	return s
}

// Event redacts an event's message and error.
func (r Redactor) Event(ev Event) Event {
	ev.Message = r.String(ev.Message)
	ev.Error = r.pipelineError(ev.Error)
	return ev
}

// Error redacts an error. An engine error keeps its code and its problems,
// redacted; any other error whose text would change is replaced by one with
// the redacted text that still wraps it.
func (r Redactor) Error(err error) error {
	if err == nil {
		return nil
	}
	var engErr *Error
	if errors.As(err, &engErr) {
		out := &Error{Code: engErr.Code, Message: r.String(engErr.Message), Problems: make([]Problem, len(engErr.Problems))}
		for i, p := range engErr.Problems {
			p.Message = r.String(p.Message)
			out.Problems[i] = p
		}
		return out
	}
	if text := r.String(err.Error()); text != err.Error() {
		return &redactedError{text: text, err: err}
	}
	return err
}

// RunResult redacts each pipeline's error and skip message.
func (r Redactor) RunResult(res RunResult) RunResult {
	if res.Pipelines == nil {
		return res
	}
	res.Pipelines = slices.Clone(res.Pipelines)
	for i := range res.Pipelines {
		res.Pipelines[i] = r.PipelineResult(res.Pipelines[i])
	}
	return res
}

// PipelineResult redacts a pipeline's error and skip message.
func (r Redactor) PipelineResult(p PipelineResult) PipelineResult {
	p.Error = r.pipelineError(p.Error)
	if p.Skip != nil {
		skip := *p.Skip
		skip.Message = r.String(skip.Message)
		p.Skip = &skip
	}
	return p
}

func (r Redactor) pipelineError(e *PipelineError) *PipelineError {
	if e == nil {
		return nil
	}
	out := *e
	out.Message = r.String(out.Message)
	return &out
}

type redactedError struct {
	text string
	err  error
}

func (e *redactedError) Error() string { return e.text }
func (e *redactedError) Unwrap() error { return e.err }
