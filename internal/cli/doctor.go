package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/numtext"
)

// doctorCommand is `scoot doctor`: whether this machine or container can
// reach what the project needs. Its result goes to stdout, as text or as one JSON
// document; when the engine could not examine anything, stdout stays empty.
func (a App) doctorCommand(ctx context.Context, args []string) (int, error) {
	projectDir, environment, format := "", "", formatText
	var env envFile
	var log logOptions
	err := a.parse(log.add(env.add(flags{
		"--project-dir": &projectDir, "--environment": &environment, "-e": &environment, "--format": &format,
	})), "doctor", args)
	if err == nil {
		err = a.applyLog(log)
	}
	if err != nil {
		return 0, err
	}
	if format != formatText && format != formatJSON {
		return 0, usageError(fmt.Sprintf("--format is %s or %s, found %q", formatText, formatJSON, format))
	}
	// With no --project-dir, the working directory is the project when it
	// holds a project file. Otherwise doctor runs outside a project, which
	// an empty project directory tells the engine.
	if projectDir == "" {
		if _, err := os.Stat(filepath.Join(".", engine.ProjectFileName)); err == nil {
			projectDir = "."
		}
	}
	if err := a.useEnvFile(env, projectDir, log); err != nil {
		return 0, err
	}
	a.warnOfXMLATrace()
	opts := a.engineOptions()
	if environment == "" {
		environment, _ = opts.LookupEnv(EnvEnvironment)
	}

	result, err := a.Engine(opts).Doctor(ctx, engine.DoctorRequest{ProjectDir: projectDir, Environment: environment})
	if err != nil {
		return 0, err
	}

	var out string
	if format == formatJSON {
		doc, err := engine.Document(result)
		if err != nil {
			return 0, err
		}
		out = string(doc) + "\n"
	} else {
		out = doctorText(result)
	}
	if _, err := io.WriteString(a.Stdout, out); err != nil {
		return 0, err
	}
	if result.Summary.Failed > 0 {
		return ExitProblem, nil
	}
	return ExitOK, nil
}

// doctorText is the text form of a Doctor result: one line per check with
// the status word first, one line per warning, and a closing count. It adds
// no fact to the result.
func doctorText(result engine.DoctorResult) string {
	var b strings.Builder
	for _, c := range result.Checks {
		word := "ok"
		if !c.OK {
			word = "FAILED"
		}
		fmt.Fprintf(&b, "%-8s %s %s: %s\n", word, c.Check, c.Subject, oneLine(c.Message))
	}
	for _, w := range result.Warnings {
		fmt.Fprintf(&b, "%-8s %s %s: %s", "warning", w.Code, w.Subject, oneLine(w.Message))
		if w.Statement != nil {
			fmt.Fprintf(&b, ": %s", oneLine(*w.Statement))
		}
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "%s, %d failed, %s.\n", numtext.Count(result.Summary.Checks, "check"), result.Summary.Failed,
		numtext.Count(result.Summary.Warnings, "warning"))
	return b.String()
}
