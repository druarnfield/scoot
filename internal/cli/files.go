package cli

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/numtext"
)

// The subcommands of `scoot files`.
const (
	filesList   = "list"
	filesForget = "forget"
	filesAccept = "accept"
)

// filesCommand is `scoot files`: a target's list of loaded files shown, or a
// file taken out of it or recorded in it by hand (file sources spec #394,
// section 21). The pipeline stands right after the subcommand, so that --file
// can take several values. The result goes to stdout; a request that is
// refused exits 2 with stdout empty and nothing changed. It never prompts.
func (a App) filesCommand(ctx context.Context, args []string) (int, error) {
	if len(args) == 0 {
		return 0, usageError("files needs list, forget or accept")
	}
	sub := args[0]
	if sub != filesList && sub != filesForget && sub != filesAccept {
		return 0, usageError(fmt.Sprintf("files takes list, forget or accept, found %q", sub))
	}
	command := "files " + sub
	if len(args) < 2 || args[1] == "" || strings.HasPrefix(args[1], "-") {
		return 0, usageError(fmt.Sprintf("%s needs a pipeline right after it: scoot %s PIPELINE", command, command))
	}
	pipeline := args[1]

	projectDir, environment, format := ".", "", formatText
	files := []string{}
	var dryRun bool
	takes := flags{"--project-dir": &projectDir, "--environment": &environment, "-e": &environment, "--file": &files}
	if sub == filesList {
		takes["--format"] = &format
	} else {
		takes["--dry-run"] = &dryRun
	}
	var env envFile
	var log logOptions
	err := a.parse(log.add(env.add(takes)), command, args[2:])
	if err == nil {
		err = a.applyLog(log)
	}
	if err != nil {
		return 0, err
	}
	if format != formatText && format != formatJSON {
		return 0, usageError(fmt.Sprintf("--format is %s or %s, found %q", formatText, formatJSON, format))
	}
	if sub != filesList && len(files) == 0 {
		return 0, usageError(command + " needs --file: exact names, or a file pattern in quotes")
	}
	if err := a.useEnvFile(env, projectDir, log); err != nil {
		return 0, err
	}
	opts := a.engineOptions()
	if environment == "" {
		environment, _ = opts.LookupEnv(EnvEnvironment)
	}

	eng := a.Engine(opts)
	change := engine.FilesChangeRequest{ProjectDir: projectDir, Environment: environment, Pipeline: pipeline, Files: files, DryRun: dryRun}
	var out string
	switch sub {
	case filesList:
		result, err := eng.ListFiles(ctx, engine.FilesListRequest{ProjectDir: projectDir, Environment: environment, Pipeline: pipeline, Files: files})
		if err != nil {
			return 0, err
		}
		if out = filesListText(result, len(files) > 0); format == formatJSON {
			doc, err := engine.Document(result)
			if err != nil {
				return 0, err
			}
			out = string(doc) + "\n"
		}
	case filesForget:
		result, err := eng.ForgetFiles(ctx, change)
		if err != nil {
			return 0, err
		}
		out = filesForgetText(result)
	case filesAccept:
		result, err := eng.AcceptFiles(ctx, change)
		if err != nil {
			return 0, err
		}
		out = filesAcceptText(result)
	}
	if _, err := io.WriteString(a.Stdout, out); err != nil {
		return 0, err
	}
	return ExitOK, nil
}

// filesListText is the text form of a ListFiles result: a header, then a row
// for each loaded file. narrowed says that --file was given. Times are UTC.
func filesListText(result engine.FilesListResult, narrowed bool) string {
	var b strings.Builder
	accepted := 0
	for _, f := range result.Files {
		if f.Accepted {
			accepted++
		}
	}
	count := numtext.Count(len(result.Files), "loaded file")
	if accepted > 0 {
		count += ", " + numtext.Grouped(accepted) + " accepted"
	}
	fmt.Fprintf(&b, "scoot files list   project %s   environment %s   pipeline %s\nTarget %s: %s\n", result.Project, result.Environment, result.Pipeline, result.Target, count)
	switch {
	case !result.StateSchemaExists:
		b.WriteString("The state schema _scoot does not exist: no pipeline has run in this environment, and the first run creates it.\n")
	case !result.ListExists:
		b.WriteString("The target has no list of loaded files.\n")
	case result.Damaged != nil:
		fmt.Fprintf(&b, "The load state cannot be read, and only a full refresh replaces it: %s\n", oneLine(*result.Damaged))
	}
	if len(result.Files) == 0 {
		if result.ListExists && narrowed {
			b.WriteString("No loaded file has that name or fits that pattern.\n")
		}
		return b.String()
	}
	b.WriteString("\n")
	rows := [][]string{{"FILE", "ROWS", "BYTES", "MODIFIED (UTC)", "LOADED (UTC)", "BY"}}
	for _, f := range result.Files {
		rows = append(rows, []string{
			oneLine(f.FileName), numtext.Grouped(f.RowsLoaded), numtext.Grouped(f.SizeBytes), clock(&f.ModifiedAt), clock(&f.LoadedAt), loadedBy(f),
		})
	}
	for _, line := range columns(rows) {
		b.WriteString(line)
	}
	return b.String()
}

// loadedBy says what put a file in the list: a run, or who accepted it.
func loadedBy(f engine.LoadedFile) string {
	switch {
	case f.Accepted && f.AcceptedBy != nil:
		return "accepted by " + oneLine(*f.AcceptedBy)
	case f.RunID != nil:
		return "run " + *f.RunID
	}
	return "-"
}

// filesForgetText is the text form of a ForgetFiles result: a line for each
// file, then what the next run makes of them.
func filesForgetText(result engine.FilesForgetResult) string {
	var b strings.Builder
	did, summary := "forgot", "forgotten"
	if result.DryRun {
		did, summary = "would forget", "would be forgotten"
	}
	var rows int64
	for _, f := range result.Files {
		rows += f.RowsLoaded
		fmt.Fprintf(&b, "%s %s (%s, %s)\n", did, oneLine(f.FileName), numtext.Count(f.RowsLoaded, "row"), loadedBy(f))
	}
	fmt.Fprintf(&b, "%s of %s %s: the next run takes what matches of them as new.\n", numtext.Count(len(result.Files), "loaded file"), result.Target, summary)
	if result.Strategy == strategyAppend && rows > 0 {
		fmt.Fprintf(&b, "The %s they gave stay in the target, and an append pipeline loads the files beside them.\n", numtext.Count(rows, "row"))
	}
	return b.String() + dryRunText(result.DryRun)
}

// strategyFull is the strategy whose every run reads every matching file.
const strategyFull = "full"

// filesAcceptText is the text form of an AcceptFiles result: a line for each
// file, those that are loaded already last.
func filesAcceptText(result engine.FilesAcceptResult) string {
	var b strings.Builder
	did := "accepted"
	if result.DryRun {
		did = "would accept"
	}
	for _, f := range result.Files {
		changed := ""
		if f.Changed {
			changed = ", in place of the bytes that were recorded"
		}
		fmt.Fprintf(&b, "%s %s (%s%s)\n", did, oneLine(f.FileName), numtext.Count(f.SizeBytes, "byte"), changed)
	}
	for _, name := range result.AlreadyLoaded {
		fmt.Fprintf(&b, "%s is loaded already, with the bytes it has now: nothing to record\n", oneLine(name))
	}
	if len(result.Files) > 0 {
		recorded := "recorded"
		if result.DryRun {
			recorded = "would be recorded"
		}
		fmt.Fprintf(&b, "%s %s as loaded into %s, and no row of any was loaded.\n", numtext.Count(len(result.Files), "file"), recorded, result.Target)
		if result.Strategy == strategyFull {
			b.WriteString("Every run of a full pipeline reads every matching file, so the next one reads these too.\n")
		}
	}
	return b.String() + dryRunText(result.DryRun)
}

func dryRunText(dryRun bool) string {
	if dryRun {
		return "A dry run: nothing was written.\n"
	}
	return ""
}
