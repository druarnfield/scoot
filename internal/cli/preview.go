package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/numtext"
)

// formatParquet is the format of a data file that states its columns' types.
const formatParquet = "parquet"

// PreviewRecords is how many rows of data scoot preview shows with their
// values unless --records or --all-records says: the records of a CSV file,
// the rows of data of a workbook, and of a workbook nothing is declared of
// the rows that hold a cell. Every other row of a sheet is still said.
const PreviewRecords = 20

// shownRecords reads --records and --all-records: how many rows of data to
// show, 0 for every one. usual is how many without either.
func shownRecords(records string, all bool, usual int64) (int64, error) {
	switch {
	case records != "" && all:
		return 0, usageError("--records and --all-records are not given together: one says how many rows of data to show, and the other shows every one")
	case all:
		return 0, nil
	case records == "":
		return usual, nil
	}
	most, err := strconv.ParseInt(records, 10, 32)
	if err != nil || most < 1 {
		return 0, usageError(fmt.Sprintf("--records is a number of records or of rows of data, 1 or more, found %q", records))
	}
	return most, nil
}

// previewCommand is `scoot preview PIPELINE`: what the pipeline would read
// from one of its data files, against what it declares. It reads no
// environment. Its result goes to stdout, as text or as one JSON document.
func (a App) previewCommand(ctx context.Context, args []string) (int, error) {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return 0, usageError("preview needs the name of one pipeline that reads data files: scoot preview PIPELINE")
	}
	pipeline, args := args[0], args[1:]
	projectDir, file, format, records := ".", "", formatText, ""
	var allFiles, allRecords, table bool
	var env envFile
	var log logOptions
	err := a.parse(log.add(env.add(flags{"--project-dir": &projectDir, "--file": &file, "--all-files": &allFiles, "--table": &table, "--format": &format, "--records": &records, "--all-records": &allRecords})), "preview", args)
	if err == nil {
		err = a.applyLog(log)
	}
	if err != nil {
		return 0, err
	}
	if format != formatText && format != formatJSON {
		return 0, usageError(fmt.Sprintf("--format is %s or %s, found %q", formatText, formatJSON, format))
	}
	most, err := shownRecords(records, allRecords, PreviewRecords)
	if err != nil {
		return 0, err
	}
	if err := a.useEnvFile(env, projectDir, log); err != nil {
		return 0, err
	}
	result, err := a.Engine(a.engineOptions()).Preview(ctx, engine.PreviewRequest{ProjectDir: projectDir, Pipeline: pipeline, File: file, AllFiles: allFiles, MaxRecords: most})
	if err != nil {
		return 0, err
	}
	if table && result.Format != formatExcel {
		return 0, usageError(fmt.Sprintf("--table shows the table a workbook's sheet gives, and the pipeline %s reads %s files", pipeline, result.Format))
	}
	// Written as it is made: a file may have many records.
	out := bufio.NewWriter(a.Stdout)
	if format == formatJSON {
		var doc []byte
		if doc, err = engine.Document(result); err == nil {
			_, err = out.Write(append(doc, '\n'))
		}
	} else {
		writePreview(out, result, table)
	}
	if err := errors.Join(err, out.Flush()); err != nil {
		return 0, err
	}
	if len(result.Problems) > 0 || result.Compared != nil && result.Compared.Differ != nil {
		return ExitProblem, nil
	}
	return ExitOK, nil
}

// writePreview writes a preview as a person reads it. It is no contract.
func writePreview(b *bufio.Writer, r engine.PreviewResult, table bool) {
	// Whether the file states its columns' types, and so is previewed by its
	// columns alone.
	typed := r.Format == formatParquet
	if r.File == "" {
		fmt.Fprintf(b, "Preview of %s: a %s file on the source %s", r.Pipeline, r.Format, r.Source)
	} else {
		fmt.Fprintf(b, "Preview of %s: the %s file %s on the source %s", r.Pipeline, r.Format, r.File, r.Source)
		if r.Matched > 1 {
			fmt.Fprintf(b, ", one of %s that match", numtext.Count(r.Matched, "data file"))
		}
	}
	fmt.Fprint(b, ".\n")
	if r.Format == formatExcel {
		previewWorkbook(b, r, table)
	} else if len(r.Columns) > 0 {
		fmt.Fprint(b, "\n")
		previewColumns(b, r.Columns, typed)
	}
	if len(r.NotLoaded) > 0 {
		names := make([]string, len(r.NotLoaded))
		for i, c := range r.NotLoaded {
			names[i] = "a column with no name"
			if c.Name != "" {
				names[i] = shownText(c.Name)
			}
			if c.Type != "" {
				names[i] += " (" + c.Type + ")"
			} else {
				names[i] += " (the " + ordinal(c.Position) + ")"
			}
		}
		fmt.Fprintf(b, "\nNot loaded, as the pipeline's columns leave %s out: %s.\n", map[bool]string{true: "it", false: "them"}[len(names) == 1], strings.Join(names, ", "))
	}
	if r.Records != nil {
		previewRecords(b, *r.Records)
	}
	if c := r.Compared; c != nil {
		fmt.Fprint(b, "\n")
		switch d := c.Differ; {
		case d == nil:
			fmt.Fprintf(b, "The footers of %s (%s) were compared: they agree on every column the pipeline loads.\n", numtext.Count(c.Files, "matching file"), numtext.Count(c.Bytes, "byte"))
		case d.OtherType == nil:
			fmt.Fprintf(b, "The footers of %s (%s) were compared, and they differ: %s has the column %s, as %s, and %s lacks it.\n",
				numtext.Count(c.Files, "matching file"), numtext.Count(c.Bytes, "byte"), d.One, d.Column, d.OneType, d.Other)
		default:
			fmt.Fprintf(b, "The footers of %s (%s) were compared, and they differ: the column %s is %s in %s and %s in %s.\n",
				numtext.Count(c.Files, "matching file"), numtext.Count(c.Bytes, "byte"), d.Column, d.OneType, d.One, *d.OtherType, d.Other)
		}
	} else if r.Matched > 1 {
		if typed {
			fmt.Fprint(b, "\nOnly this file was read. --all-files compares the columns of every matching file.\n")
		} else {
			fmt.Fprint(b, "\nOnly this file was read. --file names another.\n")
		}
	}
	for i, problem := range r.Problems {
		if i == 0 {
			fmt.Fprint(b, "\nA run would fail:\n")
		}
		fmt.Fprintf(b, "  %s\n", problem)
	}
}

// previewColumns is the table of the columns the pipeline loads. A file that
// states types has each column's, and any other each column's position.
func previewColumns(b io.Writer, columns []engine.PreviewColumn, typed bool) {
	w := tabwriter.NewWriter(b, 0, 0, 2, ' ', 0)
	defer w.Flush()
	second := "POSITION"
	if typed {
		second = "FILE TYPE"
	}
	fmt.Fprintf(w, "  COLUMN\tIN THE FILE\t%s\tDECLARED\tLANDS AS\t\n", second)
	or := func(s *string) string {
		if s == nil {
			return "-"
		}
		return *s
	}
	for _, c := range columns {
		declared := or(c.Declared)
		if c.Optional {
			declared = strings.TrimPrefix(declared+", optional", "-, ")
		}
		inFile, at, note := "-", or(c.FileType), c.Note
		if c.InFile != nil {
			inFile = shownText(*c.InFile)
		}
		if !typed && c.Position != nil {
			at = strconv.FormatInt(*c.Position, 10)
		}
		if c.From != nil {
			inFile = "(from the file)"
			switch {
			case *c.From == engine.PreviewFromRowNumber:
				note = "the record's number"
			case c.Value == nil:
				note = "its name: " + note
			case *c.From == engine.PreviewFromNamePart:
				note = "its name gives " + shownText(*c.Value)
			default:
				note = "its name: " + shownText(*c.Value)
			}
		}
		fmt.Fprintf(w, "  %s\t%s\t%s\t%s\t%s\t%s\n", c.Column, inFile, at, declared, or(c.LandsAs), note)
	}
}

// previewRecords shows each record, a line for each value: as the file has
// it, always in quotes, and as it becomes.
func previewRecords(b *bufio.Writer, records engine.PreviewRecords) {
	switch shown := int64(len(records.Shown)); {
	case records.Count == 0:
		fmt.Fprint(b, "\nIt holds no record.\n")
		return
	case shown < records.Count:
		fmt.Fprintf(b, "\nThe first %s of its %s,", numtext.Grouped(shown), numtext.Count(records.Count, "record"))
	default:
		fmt.Fprintf(b, "\nIts %s,", numtext.Count(records.Count, "record"))
	}
	fmt.Fprint(b, " each value as the file has it and as it becomes:\n")
	defer func() {
		if int64(len(records.Shown)) < records.Count {
			fmt.Fprint(b, "\n--records N shows the first N records, and --all-records every one.\n")
		}
	}()
	for _, record := range records.Shown {
		fmt.Fprintf(b, "\n  record %d\n", record.Number)
		w := tabwriter.NewWriter(b, 0, 0, 2, ' ', 0)
		for _, v := range record.Values {
			inFile, became, note := "-", "NULL", v.Misfit
			if v.InFile != nil {
				inFile = strconv.Quote(cut(*v.InFile))
			}
			switch {
			case v.Misfit != "":
				became = "does not fit"
			case v.Became != nil:
				became = shownText(*v.Became)
			}
			switch {
			case v.Rounded:
				note = "rounded"
			case v.TimeDropped:
				note = "its time was dropped"
			}
			fmt.Fprintf(w, "    %s\t%s\t%s\t%s\n", v.Column, inFile, became, note)
		}
		w.Flush()
	}
}

// shownText is a text out of a data file on one line, cut where it is long:
// in quotes where it could be taken for something else, or holds what a
// terminal would act on.
func shownText(s string) string {
	s = cut(s)
	quoted := strconv.Quote(s)
	if s == "" || s == "-" || s == "NULL" || strings.TrimSpace(s) != s || quoted != `"`+s+`"` {
		return quoted
	}
	return s
}

// cut is a text of at most 60 characters, as the report of a value that does
// not fit cuts one.
func cut(s string) string {
	const most = 60
	n := 0
	for at := range s {
		if n == most {
			return s[:at] + "..."
		}
		n++
	}
	return s
}

// ordinal is a count as a place: 1st, 2nd, 3rd, 11th.
func ordinal(n int64) string {
	suffix := "th"
	if n%100 < 11 || n%100 > 13 {
		switch n % 10 {
		case 1:
			suffix = "st"
		case 2:
			suffix = "nd"
		case 3:
			suffix = "rd"
		}
	}
	return strconv.FormatInt(n, 10) + suffix
}
