package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/druarnfield/scoot/internal/engine"
)

// SuggestRecords and SuggestLastRecords are how many of the first and of
// the last rows of data of each sheet the preview under a draft shows with
// their values unless --records or --all-records says: enough to check a
// guess by, with a summary row at the foot of a long table in sight. Every
// row is still said.
const (
	SuggestRecords     = 10
	SuggestLastRecords = 5
)

// The last row a sheet can have.
const lastSheetRow = 1 << 20

// suggestCommand is `scoot suggest PIPELINE|FILE`: the draft of a
// workbook's declaration, for a person to check, and then the preview of
// what the draft reads. It writes no file: the draft goes to stdout, as
// text or within one JSON document.
func (a App) suggestCommand(ctx context.Context, args []string) (int, error) {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return 0, usageError("suggest needs the name of a pipeline that reads workbooks, or the path of a workbook: scoot suggest PIPELINE|FILE")
	}
	req := engine.SuggestRequest{Of: args[0], ProjectDir: ".", MaxRecords: SuggestRecords, LastRecords: SuggestLastRecords}
	format, header, records := formatText, "", ""
	var table, allRecords bool
	var env envFile
	var log logOptions
	err := a.parse(log.add(env.add(flags{
		"--project-dir": &req.ProjectDir, "--sheet": &req.Sheet, "--range": &req.Range, "--header": &header, "--password-env": &req.PasswordEnv,
		"--records": &records, "--all-records": &allRecords, "--table": &table, "--format": &format,
	})), "suggest", args[1:])
	if err == nil {
		err = a.applyLog(log)
	}
	if err != nil {
		return 0, err
	}
	if format != formatText && format != formatJSON {
		return 0, usageError(fmt.Sprintf("--format is %s or %s, found %q", formatText, formatJSON, format))
	}
	if req.MaxRecords, err = shownRecords(records, allRecords, SuggestRecords); err != nil {
		return 0, err
	}
	if allRecords {
		req.LastRecords = 0
	}
	if header != "" {
		if req.HeaderFirst, req.HeaderLast, err = headerRows(header); err != nil {
			return 0, err
		}
	}
	if err := a.useEnvFile(env, req.ProjectDir, log); err != nil {
		return 0, err
	}
	result, err := a.Engine(a.engineOptions()).Suggest(ctx, req)
	if err != nil {
		return 0, err
	}
	out := bufio.NewWriter(a.Stdout)
	if format == formatJSON {
		var doc []byte
		if doc, err = engine.Document(result); err == nil {
			_, err = out.Write(append(doc, '\n'))
		}
	} else {
		writeSuggested(out, result, table)
	}
	if err := errors.Join(err, out.Flush()); err != nil {
		return 0, err
	}
	if result.Preview == nil || len(result.Preview.Problems) > 0 {
		return ExitProblem, nil
	}
	return ExitOK, nil
}

// headerRows reads --header: the header's row, or its first and last rows
// with a colon between. A header is at most ten rows, as header_rows is.
func headerRows(written string) (first, last int64, err error) {
	wrong := usageError(fmt.Sprintf("--header is the header's row, as 3, or its first and last rows, as 3:4, of at most 10 rows; found %q", written))
	one, other, two := strings.Cut(written, ":")
	if first, err = strconv.ParseInt(one, 10, 32); err != nil {
		return 0, 0, wrong
	}
	if last = first; two {
		if last, err = strconv.ParseInt(other, 10, 32); err != nil {
			return 0, 0, wrong
		}
	}
	if first < 1 || last < first || last-first >= 10 || last > lastSheetRow {
		return 0, 0, wrong
	}
	return first, last, nil
}

// writeSuggested writes a draft and then its preview, as a person reads
// them. The draft is a pipeline file as it stands, comments and all.
func writeSuggested(b *bufio.Writer, r engine.SuggestResult, table bool) {
	fmt.Fprint(b, r.Draft)
	if r.Preview == nil {
		fmt.Fprint(b, "\nThe draft cannot be read back as a pipeline file, so it has no preview. With its source, target and strategy filled in, validate would still say:\n")
		for _, problem := range r.Unread {
			fmt.Fprintf(b, "  %s\n", problem)
		}
		return
	}
	fmt.Fprint(b, "\nWhat a pipeline run would read through this draft, once its source, target and strategy are filled in:\n\n")
	writePreview(b, *r.Preview, table)
}
