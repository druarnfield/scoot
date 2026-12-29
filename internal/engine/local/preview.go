package local

import (
	"context"
	"errors"
	"strings"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/extract"
	"github.com/druarnfield/scoot/internal/pipelinerun"
	"github.com/druarnfield/scoot/internal/project"
)

// Preview shows what one pipeline would read from one of its data files,
// against what the pipeline declares (file sources spec #394, section 22).
// It needs the pipeline's source and nothing else: no environment is named,
// resolved or connected to, and only the source's variables must be set.
// Nothing is written, anywhere.
func (e *Engine) Preview(ctx context.Context, req engine.PreviewRequest) (result engine.PreviewResult, err error) {
	// Nothing leaves the engine with a password in it.
	c := e.newCall()
	defer func() {
		r := c.redactor()
		result, err = engine.Redact(r, result), r.Error(err)
	}()
	defer cancelled(ctx, &result, &err)
	defer c.recovered(&err)
	if err := ctx.Err(); err != nil {
		return engine.PreviewResult{}, err
	}
	loaded, err := project.Load(req.ProjectDir)
	if err != nil {
		return engine.PreviewResult{}, err
	}
	p := loaded.Project
	var named *project.Pipeline
	if p != nil {
		for _, one := range p.Pipelines {
			if one.Name == req.Pipeline {
				named = one
			}
		}
	}
	if problems := loaded.ProblemsOfAPreview(named); len(problems) > 0 {
		return engine.PreviewResult{}, invalidProject(problems)
	}
	lookup := e.lookup()
	c.setRedactor(p, lookup)
	if err := e.engineMatches(p); err != nil {
		return engine.PreviewResult{}, err
	}
	pipeline := named
	if pipeline == nil {
		return engine.PreviewResult{}, engine.Errorf(engine.CodeUnknownPipeline, "there is no pipeline %q: the project %s has no file for it", req.Pipeline, p.File.Name)
	}
	src := p.Source(pipeline.File.Source)
	if missing := project.MissingEnvVars(lookup, append(src.EnvVars(), pipeline.EnvVars()...)); len(missing) > 0 {
		noun := "the environment variable"
		if len(missing) > 1 {
			noun = "the environment variables"
		}
		return engine.PreviewResult{}, engine.Errorf(engine.CodeMissingEnvVar, "%s %s must be set and not empty", noun, strings.Join(missing, ", "))
	}
	if problems := src.ResolveProblems(lookup); len(problems) > 0 {
		return engine.PreviewResult{}, invalidProject(problems)
	}
	if !pipeline.ReadsFiles() {
		// Said before its source is tried: a database is not connected to
		// for a preview there is none of.
		return engine.PreviewResult{}, engine.Errorf(engine.CodePreviewRefused, "the pipeline %s reads no data file: preview shows what a pipeline would read from one", pipeline.Name)
	}

	db, err := startUp(ctx, e.opts)
	if err != nil {
		return engine.PreviewResult{}, err
	}
	defer db.Close()
	conn, err := extract.Connect(ctx, db, src, lookup, extract.ConnectOptions{})
	if err != nil {
		return engine.PreviewResult{}, engine.Errorf(engine.CodePreviewRefused, "the source %s could not be connected to: %v", src.Name, err)
	}
	defer conn.Close()
	return previewOf(ctx, conn, pipeline, src.Name, req)
}

// previewOf previews one data file of a pipeline over a connected source.
func previewOf(ctx context.Context, conn *extract.Connection, pipeline *project.Pipeline, source string, req engine.PreviewRequest) (engine.PreviewResult, error) {
	most := -1
	if req.MaxRecords > 0 {
		most = int(req.MaxRecords)
	}
	shown, err := pipelinerun.PreviewFile(ctx, conn, pipeline, req.File, req.AllFiles, most)
	var refused *pipelinerun.PreviewRefused
	switch {
	case ctx.Err() != nil:
		return engine.PreviewResult{}, ctx.Err()
	case errors.As(err, &refused):
		return engine.PreviewResult{}, engine.Errorf(engine.CodePreviewRefused, "%s", refused.Why)
	case err != nil:
		// A file that cannot be read is what a run would fail on, and a
		// preview that shows nothing else.
		return engine.PreviewResult{
			Pipeline: pipeline.Name, Source: source, Format: pipeline.File.Format, File: req.File,
			Columns: []engine.PreviewColumn{}, NotLoaded: []engine.PreviewFileColumn{}, Problems: []string{err.Error()},
		}, nil
	}
	return previewResult(pipeline, source, shown), nil
}

// previewResult is a file's preview as the engine gives it.
func previewResult(pipeline *project.Pipeline, source string, shown pipelinerun.FilePreview) engine.PreviewResult {
	result := engine.PreviewResult{
		Pipeline: pipeline.Name, Source: source, Format: pipeline.File.Format, Matched: int64(shown.Matched), File: shown.File,
		Columns: []engine.PreviewColumn{}, NotLoaded: []engine.PreviewFileColumn{}, Problems: append([]string{}, shown.Problems...),
	}
	text := func(s string) *string {
		if s == "" {
			return nil
		}
		return &s
	}
	position := func(place int) *int64 {
		if place == 0 {
			return nil
		}
		at := int64(place)
		return &at
	}
	for _, c := range shown.Columns {
		result.Columns = append(result.Columns, engine.PreviewColumn{
			Column: c.Name, From: text(c.From), Declared: text(c.Declared), Optional: c.Optional, InFile: text(c.InFile), Position: position(c.Position),
			FileType: text(c.FileType), LandsAs: text(c.LandsAs), Value: c.Value, Note: c.Note,
		})
	}
	for _, c := range shown.NotLoaded {
		result.NotLoaded = append(result.NotLoaded, engine.PreviewFileColumn{Name: c.Name, Position: int64(c.Position), Type: c.Type})
	}
	if records := shown.Records; records != nil {
		result.Records = &engine.PreviewRecords{Count: records.Records, Shown: make([]engine.PreviewRecord, len(records.First))}
		for i, record := range records.First {
			values := make([]engine.PreviewValue, len(record.Values))
			for j, v := range record.Values {
				values[j] = engine.PreviewValue{
					Column: shown.Columns[j].Name, InFile: v.InFile, Became: v.Became, Rounded: v.Rounded, TimeDropped: v.TimeDropped, Misfit: v.Misfit,
				}
			}
			result.Records.Shown[i] = engine.PreviewRecord{Number: record.Number, Values: values}
			records.First[i].Values = nil // a file may have many records
		}
	}
	if compared := shown.Compared; compared != nil {
		result.Compared = &engine.PreviewCompared{Files: int64(compared.Files), Bytes: compared.Bytes}
		if d := compared.Differ; d != nil {
			result.Compared.Differ = &engine.PreviewDifference{Column: d.Column, One: d.One, OneType: d.OneType, Other: d.Other, OtherType: text(d.OtherType)}
		}
	}
	return result
}
