package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/numtext"
)

// previewCommand is `scoot preview PIPELINE`: what the pipeline would read
// from one of its data files, against what it declares. It reads no
// environment. Its result goes to stdout, as text or as one JSON document.
func (a App) previewCommand(ctx context.Context, args []string) (int, error) {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return 0, usageError("preview needs the name of one pipeline that reads data files: scoot preview PIPELINE")
	}
	pipeline, args := args[0], args[1:]
	projectDir, file, format := ".", "", formatText
	var allFiles bool
	var log logOptions
	err := log.add(flags{"--project-dir": &projectDir, "--file": &file, "--all-files": &allFiles, "--format": &format}).parse("preview", args)
	if err == nil {
		err = a.applyLog(log)
	}
	if err != nil {
		return 0, err
	}
	if format != formatText && format != formatJSON {
		return 0, usageError(fmt.Sprintf("--format is %s or %s, found %q", formatText, formatJSON, format))
	}
	result, err := a.Engine(a.engineOptions()).Preview(ctx, engine.PreviewRequest{ProjectDir: projectDir, Pipeline: pipeline, File: file, AllFiles: allFiles})
	if err != nil {
		return 0, err
	}
	var out string
	if format == formatJSON {
		doc, err := json.Marshal(result)
		if err != nil {
			return 0, err
		}
		out = string(doc) + "\n"
	} else {
		out = previewText(result)
	}
	if _, err := io.WriteString(a.Stdout, out); err != nil {
		return 0, err
	}
	if len(result.Problems) > 0 || result.Compared != nil && result.Compared.Differ != nil {
		return ExitProblem, nil
	}
	return ExitOK, nil
}

// previewText is a preview as a person reads it. It is no contract.
func previewText(r engine.PreviewResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Preview of %s: the %s file %s on the source %s", r.Pipeline, r.Format, r.File, r.Source)
	switch {
	case r.File == "":
		b.Reset()
		fmt.Fprintf(&b, "Preview of %s: a %s file on the source %s", r.Pipeline, r.Format, r.Source)
	case r.Matched > 1:
		fmt.Fprintf(&b, ", one of %s that match", numtext.Count(r.Matched, "data file"))
	}
	b.WriteString(".\n")
	or := func(s *string, none string) string {
		if s == nil {
			return none
		}
		return *s
	}
	if len(r.Columns) > 0 {
		b.WriteString("\n")
		w := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
		fmt.Fprintln(w, "  COLUMN\tIN THE FILE\tFILE TYPE\tDECLARED\tLANDS AS\t")
		for _, c := range r.Columns {
			declared := or(c.Declared, "-")
			if c.Optional {
				declared = strings.TrimPrefix(declared+", optional", "-, ")
			}
			fmt.Fprintf(w, "  %s\t%s\t%s\t%s\t%s\t%s\n", c.Column, or(c.InFile, "-"), or(c.FileType, "-"), declared, or(c.LandsAs, "-"), c.Note)
		}
		w.Flush()
	}
	if len(r.NotLoaded) > 0 {
		names := make([]string, len(r.NotLoaded))
		for i, c := range r.NotLoaded {
			names[i] = c.Name + " (" + c.Type + ")"
		}
		fmt.Fprintf(&b, "\nNot loaded, as the pipeline's columns leave %s out: %s.\n", map[bool]string{true: "it", false: "them"}[len(names) == 1], strings.Join(names, ", "))
	}
	if c := r.Compared; c != nil {
		b.WriteString("\n")
		switch d := c.Differ; {
		case d == nil:
			fmt.Fprintf(&b, "The footers of %s (%s) were compared: they agree on every column the pipeline loads.\n", numtext.Count(c.Files, "matching file"), numtext.Count(c.Bytes, "byte"))
		case d.OtherType == nil:
			fmt.Fprintf(&b, "The footers of %s (%s) were compared, and they differ: %s has the column %s, as %s, and %s lacks it.\n",
				numtext.Count(c.Files, "matching file"), numtext.Count(c.Bytes, "byte"), d.One, d.Column, d.OneType, d.Other)
		default:
			fmt.Fprintf(&b, "The footers of %s (%s) were compared, and they differ: the column %s is %s in %s and %s in %s.\n",
				numtext.Count(c.Files, "matching file"), numtext.Count(c.Bytes, "byte"), d.Column, d.OneType, d.One, *d.OtherType, d.Other)
		}
	} else if r.Matched > 1 {
		b.WriteString("\nOnly this file was read. --all-files compares the columns of every matching file.\n")
	}
	for i, problem := range r.Problems {
		if i == 0 {
			b.WriteString("\nA run would fail:\n")
		}
		fmt.Fprintf(&b, "  %s\n", problem)
	}
	return b.String()
}
