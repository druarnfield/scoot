package engine_test

import (
	"errors"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
)

func TestARedactorReplacesEveryOccurrenceOfEachPasswordOfSixCharactersOrMore(t *testing.T) {
	r := engine.NewRedactor("s3cret!", "abcde", "", "s3cret!-longer")
	cases := map[string]string{
		"login failed for s3cret! and s3cret!":    "login failed for *** and ***",
		"the longer one first: s3cret!-longer":    "the longer one first: ***",
		"five characters are not redacted: abcde": "five characters are not redacted: abcde",
		"as a T-SQL literal: password 's3cret!'":  "as a T-SQL literal: password '***'",
		"nothing to hide":                         "nothing to hide",
	}
	for in, want := range cases {
		if got := r.String(in); got != want {
			t.Errorf("String(%q) = %q, want %q", in, got, want)
		}
	}

	// A quote in a password is doubled inside a SQL literal: that form is
	// redacted too.
	q := engine.NewRedactor("it's-a-secret")
	if got := q.String("password 'it''s-a-secret' and it's-a-secret"); got != "password '***' and ***" {
		t.Errorf("quoted: %q", got)
	}
}

func TestTheZeroRedactorRedactsNothing(t *testing.T) {
	var r engine.Redactor
	if got := r.String("hunter2-password"); got != "hunter2-password" {
		t.Errorf("got %q", got)
	}
	if err := r.Error(nil); err != nil {
		t.Errorf("nil error became %v", err)
	}
}

func TestARedactorCleansAnEventAnErrorAndARunResult(t *testing.T) {
	r := engine.NewRedactor("pa55word")
	num := 18456

	ev := r.Event(engine.Event{
		Event: engine.EventPipelineFinished, Message: "failed: pa55word",
		Error: &engine.PipelineError{Code: engine.BlockSourceUnreachable, Message: "user pa55word", SQLErrorNumber: &num},
	})
	if ev.Message != "failed: ***" || ev.Error.Message != "user ***" || *ev.Error.SQLErrorNumber != num {
		t.Errorf("event: %+v %+v", ev, ev.Error)
	}

	err := r.Error(&engine.Error{
		Code: engine.CodeInvalidProject, Message: "not pa55word",
		Problems: []engine.Problem{{Path: "x.yaml", Line: 1, Message: "pa55word here"}},
	})
	var engErr *engine.Error
	if !errors.As(err, &engErr) || engErr.Code != engine.CodeInvalidProject || engErr.Message != "not ***" || engErr.Problems[0].Message != "*** here" {
		t.Errorf("engine error: %+v", err)
	}

	// Any other error keeps what it wraps but says nothing secret.
	cause := errors.New("connect with pa55word failed")
	if err := r.Error(cause); err.Error() != "connect with *** failed" || !errors.Is(err, cause) {
		t.Errorf("plain error: %v", err)
	}
	if err := r.Error(errors.New("harmless")); err.Error() != "harmless" {
		t.Errorf("harmless error: %v", err)
	}

	res := engine.Redact(r, engine.RunResult{Pipelines: []engine.PipelineResult{
		{Pipeline: "a", Error: &engine.PipelineError{Message: "pa55word"}, Skip: &engine.Skip{Message: "pa55word"}},
		{Pipeline: "b"},
	}})
	if res.Pipelines[0].Error.Message != "***" || res.Pipelines[0].Skip.Message != "***" || res.Pipelines[1].Error != nil {
		t.Errorf("run result: %+v", res.Pipelines)
	}
}

func TestRedactCopiesAnyResultWithEveryStringRedacted(t *testing.T) {
	r := engine.NewRedactor("pa55word")
	key := "run pa55word"
	in := engine.PlanResult{
		Project: "p", RunKey: &key,
		Pipelines: []engine.PipelinePlan{{
			Pipeline: "orders",
			Block:    &engine.Block{Code: engine.BlockSourceUnreachable, Message: "login pa55word failed"},
			Warnings: []engine.Warning{{Message: "pa55word"}},
		}},
	}
	out := engine.Redact(r, in)
	if out.Pipelines[0].Block.Message != "login *** failed" || out.Pipelines[0].Warnings[0].Message != "***" || *out.RunKey != "run ***" {
		t.Errorf("redacted: %+v", out.Pipelines[0])
	}
	// The original is untouched.
	if in.Pipelines[0].Block.Message != "login pa55word failed" || key != "run pa55word" || in.Pipelines[0].Warnings[0].Message != "pa55word" {
		t.Errorf("the original changed: %+v", in.Pipelines[0])
	}
	// Lists stay lists and nil stays nil.
	empty := engine.Redact(r, engine.PlanResult{Pipelines: []engine.PipelinePlan{}})
	if empty.Pipelines == nil || empty.RunKey != nil {
		t.Errorf("empty: %+v", empty)
	}
}
