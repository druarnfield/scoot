package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/numtext"
)

// EnvFileName is the env file scoot reads from the project directory when
// --env-file names no other (ADR 0006, amendment of 30 December 2026).
const EnvFileName = "scoot.env"

// envFile is the value of --env-file: the path of the env file to read in
// place of the project's own. Empty when the flag was not given.
type envFile string

// add adds --env-file to a command's flags.
func (e *envFile) add(f flags) flags {
	f["--env-file"] = (*string)(e)
	return f
}

// path is the env file to read, empty where there is none: the one the flag
// names, which must be there, or the project's own. A directory with no
// project file is no project, and its scoot.env is not read.
func (e envFile) path(projectDir string) (string, error) {
	if e != "" {
		if _, err := os.Stat(string(e)); errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("--env-file names %s, which does not exist", string(e))
		}
		return string(e), nil
	}
	if _, err := os.Stat(filepath.Join(projectDir, engine.ProjectFileName)); err != nil {
		return "", nil
	}
	path := filepath.Join(projectDir, EnvFileName)
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	return path, nil
}

// useEnvFile reads the command's env file, where there is one, and has every
// lookup after it find what the file holds and the shell has not set. One
// INFO line says so. A command that reads variables calls it once its flags
// are found right and before it looks one up: the log's own variables may be
// in the file, so the log flags are applied again.
func (a *App) useEnvFile(e envFile, projectDir string, log logOptions) error {
	path, err := e.path(projectDir)
	if path == "" || err != nil {
		return err
	}
	held, err := readEnvFile(path)
	if err != nil {
		return err
	}
	// The shell's value wins, and an empty value counts as unset on both
	// sides.
	shell, taken := a.lookupEnv, map[string]string{}
	for name, value := range held {
		if set, _ := shell(name); set == "" && value != "" {
			taken[name] = value
			if a.Setenv == nil {
				continue
			}
			if err := a.Setenv(name, value); err != nil {
				return fmt.Errorf("the variable %s of the env file %s could not be set: %w", name, path, err)
			}
		}
	}
	a.LookupEnv = func(name string) (string, bool) {
		if value, ok := taken[name]; ok {
			return value, true
		}
		return shell(name)
	}
	a.envFileRead = path
	a.log.setColour(a.coloured())
	if err := a.applyLog(log); err != nil {
		return err
	}
	if slices.Index(levels, a.log.minLevel()) <= slices.Index(levels, engine.LevelInfo) {
		a.log.line(engine.LevelInfo, fmt.Sprintf("took %s from the env file %s", numtext.Count(len(taken), "variable"), path))
	}
	return nil
}

// readEnvFile reads an env file as Docker's --env-file reads one: a line is
// NAME=value, a comment that starts with #, or blank. A value is all that
// follows the first =, as it stands: quotes, ${...} and spaces are part of
// it. The last line of a name counts. A line that is none of these is an
// error with its number, which never shows what the line holds: it may be
// part of a secret.
func readEnvFile(path string) (map[string]string, error) {
	text, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("the env file could not be read: %w", err)
	}
	values := map[string]string{}
	for i, line := range strings.Split(strings.TrimPrefix(string(text), "\ufeff"), "\n") {
		line = strings.TrimLeftFunc(strings.TrimSuffix(line, "\r"), unicode.IsSpace)
		name, value, assigns := strings.Cut(line, "=")
		fault := ""
		switch {
		case !utf8.ValidString(line):
			fault = "it is not UTF-8"
		case strings.Contains(line, "\x00"):
			fault = "it holds a zero byte"
		case line == "" || strings.HasPrefix(line, "#"):
			continue
		case !assigns:
			fault = "it has no ="
		case name == "":
			fault = "it has no name before the ="
		case strings.ContainsFunc(name, unicode.IsSpace):
			fault = "there is a space in the name, before the ="
		}
		if fault != "" {
			return nil, fmt.Errorf("the env file cannot be read: %s:%d: %s; a line is NAME=value with no export before it, a # comment, or blank", path, i+1, fault)
		}
		values[name] = value
	}
	return values, nil
}
