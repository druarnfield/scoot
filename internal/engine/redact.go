package engine

import (
	"errors"
	"reflect"
	"slices"
	"strings"
)

// MinRedactedLength is the length of the shortest secret that is redacted. A
// shorter one would turn ordinary words into *** (doctor warns about it).
const MinRedactedLength = 6

// Redacted is what a secret is replaced with.
const Redacted = "***"

// Redactor replaces the values of secrets with *** in everything that leaves
// the engine. The zero value redacts nothing.
type Redactor struct {
	// values are the strings to replace, longest first, so that a value
	// containing another is replaced whole.
	values []string
}

// NewRedactor redacts the given secrets. Values shorter than
// MinRedactedLength are kept as they are. A secret of many lines, as a
// private key is, is redacted as its whole text and as each of its lines,
// the space around a line left out. A value with a quote is also redacted in
// its quote-doubled form, as a SQL literal writes it.
func NewRedactor(secrets ...string) Redactor {
	var values []string
	add := func(v string) {
		if len(v) < MinRedactedLength {
			return
		}
		values = append(values, v)
		if doubled := strings.ReplaceAll(v, "'", "''"); doubled != v {
			values = append(values, doubled)
		}
	}
	for _, secret := range secrets {
		add(secret)
		if !strings.ContainsAny(secret, "\r\n") {
			continue
		}
		for _, line := range strings.FieldsFunc(secret, func(c rune) bool { return c == '\r' || c == '\n' }) {
			add(strings.TrimSpace(line))
		}
	}
	slices.SortFunc(values, func(a, b string) int { return len(b) - len(a) })
	return Redactor{values: slices.Compact(values)}
}

// String replaces every occurrence of each secret.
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

// Redact returns a copy of a value with every string in it redacted: every
// field, element and pointed-to value, however deep. The value itself is not
// changed. Use it for a result: what it does not reach (an unexported field,
// an interface, a map key) a result does not have.
func Redact[T any](r Redactor, v T) T {
	if len(r.values) == 0 {
		return v
	}
	in := reflect.ValueOf(&v).Elem()
	out := reflect.New(in.Type()).Elem()
	r.copy(out, in)
	return out.Interface().(T)
}

func (r Redactor) copy(dst, src reflect.Value) {
	switch src.Kind() {
	case reflect.String:
		dst.SetString(r.String(src.String()))
	case reflect.Pointer:
		if src.IsNil() {
			return
		}
		p := reflect.New(src.Type().Elem())
		r.copy(p.Elem(), src.Elem())
		dst.Set(p)
	case reflect.Slice:
		if src.IsNil() {
			return
		}
		s := reflect.MakeSlice(src.Type(), src.Len(), src.Len())
		for i := range src.Len() {
			r.copy(s.Index(i), src.Index(i))
		}
		dst.Set(s)
	case reflect.Array:
		for i := range src.Len() {
			r.copy(dst.Index(i), src.Index(i))
		}
	case reflect.Map:
		if src.IsNil() {
			return
		}
		m := reflect.MakeMapWithSize(src.Type(), src.Len())
		for it := src.MapRange(); it.Next(); {
			v := reflect.New(src.Type().Elem()).Elem()
			r.copy(v, it.Value())
			m.SetMapIndex(it.Key(), v)
		}
		dst.Set(m)
	case reflect.Struct:
		for i := range src.NumField() {
			if dst.Field(i).CanSet() {
				r.copy(dst.Field(i), src.Field(i))
			}
		}
	default:
		dst.Set(src)
	}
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
