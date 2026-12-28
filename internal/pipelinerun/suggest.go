package pipelinerun

import (
	"context"
	"errors"

	"github.com/druarnfield/scoot/internal/extract"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/suggest"
)

// draftRows is how many rows of each sheet, of those that hold a cell, the
// guess of scoot suggest is made from. A sheet is laid out for a person, and
// its header and the kinds of its columns show in far fewer.
const draftRows = 1000

// Drafted is the draft of one sheet table's declaration, made from one
// workbook of a pipeline's file set.
type Drafted struct {
	// File is the workbook the draft was made from, as its source lists it.
	File  string
	Draft suggest.Draft
}

// Draft makes the one guess scoot makes (file sources spec #394, section
// 22): it reads the newest workbook that matches the pipeline's pattern and
// drafts the declaration of a sheet table of it. Only the pipeline's source,
// pattern and password are looked at. The error is a *PreviewRefused, or
// that of a workbook that could not be read.
func Draft(ctx context.Context, conn *extract.Connection, p *project.Pipeline, hints suggest.Hints) (Drafted, error) {
	query, picked, _, err := pickFile(ctx, conn, p, "", "draft from")
	if err != nil {
		return Drafted{}, err
	}
	defer query.Close()
	book, err := query.DraftBook(ctx, picked.File, draftRows)
	if err != nil {
		return Drafted{}, err
	}
	draft, err := suggest.Guess(book, hints)
	var none *suggest.NoDraft
	if errors.As(err, &none) {
		return Drafted{}, refused("the workbook %s: %s", picked.File, none.Why)
	}
	return Drafted{File: picked.File, Draft: draft}, err
}
