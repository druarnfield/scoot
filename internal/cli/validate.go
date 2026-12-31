package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/numtext"
)

// The values of --format.
const (
	formatText = "text"
	formatJSON = "json"
)

// flags are the flags a command takes, by name, each with where its value
// goes: a *string for a flag that takes one value, a *[]string for one that
// takes one or more (--select a b, --select a --select b and --select=a all
// work), a *bool for one that takes none. Under argument is the *string of
// the one argument of a command that takes it anywhere on its line.
type flags map[string]any

const argument = ""

func (f flags) parse(command string, args []string) error {
	for i := 0; i < len(args); i++ {
		name, value, hasValue := strings.Cut(args[i], "=")
		target, known := f[name]
		switch {
		case !strings.HasPrefix(name, "-"):
			given, takes := f[argument].(*string)
			switch {
			case !takes:
				return usageError(fmt.Sprintf("%s takes no argument, found %q", command, args[i]))
			case args[i] == "":
				return usageError(fmt.Sprintf("the argument of %s must not be empty", command))
			case *given != "":
				return usageError(fmt.Sprintf("%s takes one argument, found %q as well", command, args[i]))
			}
			*given = args[i]
			continue
		case !known:
			return usageError(fmt.Sprintf("%s has no flag %q", command, name))
		}
		if given, isSwitch := target.(*bool); isSwitch {
			if hasValue {
				return usageError(fmt.Sprintf("%s takes no value", name))
			}
			*given = true
			continue
		}
		if list, isList := target.(*[]string); isList {
			values := []string{value}
			if !hasValue {
				// Every argument up to the next flag is a value.
				values = nil
				for i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
					i++
					values = append(values, args[i])
				}
			}
			if len(values) == 0 || slices.Contains(values, "") {
				return usageError(fmt.Sprintf("%s needs at least one value", name))
			}
			*list = append(*list, values...)
			continue
		}
		switch {
		case !hasValue && i+1 == len(args):
			return usageError(fmt.Sprintf("%s needs a value", name))
		case !hasValue:
			i++
			value = args[i]
		}
		if value == "" {
			return usageError(fmt.Sprintf("%s needs a value", name))
		}
		*target.(*string) = value
	}
	return nil
}

// errFlagsAsked ends a command that was run only to learn its flags.
var errFlagsAsked = errors.New("the command was asked for its flags only")

// parse reads a command's arguments into the flags it takes. Where the
// command line was asked for its flags only (Flags), it notes them and
// reads nothing.
func (a App) parse(f flags, command string, args []string) error {
	if a.flagsAsked != nil {
		*a.flagsAsked = slices.DeleteFunc(slices.Sorted(maps.Keys(f)), func(name string) bool { return name == argument })
		return errFlagsAsked
	}
	return f.parse(command, args)
}

// Flags are the flags the command takes that the words name, sorted, each
// as it is typed and a short form beside its long one: Flags("plan"), or
// Flags("files", "list", "a_pipeline") for a command whose subcommand and
// argument stand before its flags. The command is not run: it goes as far
// as its flags and no further. Words that name no command, or do not reach
// a command's flags, are an error. The docs test holds each command's page
// to this list.
func Flags(words ...string) ([]string, error) {
	var asked []string
	a := App{
		Stdout: io.Discard, Stderr: io.Discard, flagsAsked: &asked,
		Versions: func(context.Context, engine.Options) (engine.Versions, error) { return engine.Versions{}, nil },
	}
	a.log = a.newLogger()
	_, err := a.run(context.Background(), words)
	switch {
	case errors.Is(err, errFlagsAsked):
		return asked, nil
	case err != nil:
		return nil, err
	}
	return nil, fmt.Errorf("scoot %s takes no flags of a command", strings.Join(words, " "))
}

// validate is `scoot validate`: the project's files checked without
// connecting to anything.
func (a App) validate(ctx context.Context, args []string) (int, error) {
	projectDir, format := ".", formatText
	var log logOptions
	err := a.parse(log.add(flags{"--project-dir": &projectDir, "--format": &format}), "validate", args)
	if err == nil {
		err = a.applyLog(log)
	}
	if err != nil {
		return 0, err
	}
	if format != formatText && format != formatJSON {
		return 0, usageError(fmt.Sprintf("--format is %s or %s, found %q", formatText, formatJSON, format))
	}

	result, err := a.Engine(a.engineOptions()).Validate(ctx, engine.ValidateRequest{ProjectDir: projectDir})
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
		out = validateText(result)
	}
	if _, err := io.WriteString(a.Stdout, out); err != nil {
		return 0, err
	}
	if !result.Valid {
		return ExitProblem, nil
	}
	return ExitOK, nil
}

// validateText is the text form of a Validate result: one `path:line:
// message` line per problem and a closing count, or a line saying the
// project is valid; then the names of the variables the project refers to.
func validateText(result engine.ValidateResult) string {
	files := numtext.Count(len(result.Files), "file")
	var b strings.Builder
	if result.Valid {
		fmt.Fprintf(&b, "The project is valid: %s checked.\n", files)
	} else {
		for _, p := range result.Problems {
			fmt.Fprintf(&b, "%s:%d: %s\n", p.Path, p.Line, oneLine(p.Message))
		}
		fmt.Fprintf(&b, "%s in %s checked.\n", numtext.Count(len(result.Problems), "problem"), files)
	}
	// The names only: validate never reads a variable.
	referenced := "none"
	if len(result.EnvVars) > 0 {
		referenced = strings.Join(result.EnvVars, ", ")
	}
	fmt.Fprintf(&b, "Environment variables referenced: %s\n", referenced)
	return b.String()
}

// oneLine puts a message on one line.
func oneLine(msg string) string {
	return strings.Join(strings.Fields(msg), " ")
}
