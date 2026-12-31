package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/druarnfield/scoot/internal/engine"
)

// The variables a starter project's environment takes its login from.
const (
	envDevUser     = "SCOOT_DEV_USER"
	envDevPassword = "SCOOT_DEV_PASSWORD"
)

// gitignoreLines are the lines of a starter project's .gitignore: the env file
// scoot reads by itself, and the one the install guide has the reader make
// for the image.
var gitignoreLines = []string{EnvFileName, "dev.env"}

// initCommand is `scoot init [DIR]`: it writes a starter project, and refuses
// where there is a project already. It asks nothing, reads no variable of the
// project and no env file, and runs no engine.
func (a App) initCommand(_ context.Context, args []string) (int, error) {
	dir, name, format, windows := "", "", formatText, false
	var log logOptions
	err := a.parse(log.add(flags{argument: &dir, "--name": &name, "--windows-auth": &windows, "--format": &format}), "init", args)
	if err == nil {
		err = a.applyLog(log)
	}
	if err != nil {
		return 0, err
	}
	if format != formatText && format != formatJSON {
		return 0, usageError(fmt.Sprintf("--format is %s or %s, found %q", formatText, formatJSON, format))
	}
	if dir == "" {
		dir = "."
	}

	switch _, err := os.Lstat(filepath.Join(dir, engine.ProjectFileName)); {
	case err == nil:
		return 0, projectExists(dir)
	case !errors.Is(err, fs.ErrNotExist):
		return 0, notWritten(err)
	}
	if name, err = starterName(name, dir); err != nil {
		return 0, err
	}
	result, err := writeStarterProject(dir, name, windows)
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
		out = initText(result)
	}
	if _, err := io.WriteString(a.Stdout, out); err != nil {
		return 0, err
	}
	return ExitOK, nil
}

func projectExists(dir string) error {
	return engine.Errorf(engine.CodeProjectExists, "there is a %s in %s already, and nothing was written", engine.ProjectFileName, dir)
}

func notWritten(err error) error {
	return fmt.Errorf("the starter project could not be written: %w", err)
}

// starterName is the project's name: the one --name gives, as it is written,
// or the directory's name made into one.
func starterName(given, dir string) (string, error) {
	name, from := given, "--name"
	if given == "" {
		at, err := filepath.Abs(dir)
		if err != nil {
			return "", err
		}
		directory := filepath.Base(at)
		if name = projectNameOf(directory); strings.Trim(name, "_") == "" {
			return "", usageError(fmt.Sprintf("no project name can be made of the directory's name %q: give the project's name with --name", directory))
		}
		from = "the directory's name"
	}
	if n := len(utf16.Encode([]rune(name))); n > engine.MaxProjectName {
		return "", usageError(fmt.Sprintf("a project's name has at most %d characters, found %d in %s: give a shorter one with --name", engine.MaxProjectName, n, from))
	}
	return name, nil
}

// projectNameOf is a directory's name as a project's: in lower case, with an
// underscore for every character but the letters a to z, the digits and the
// underscore, which are the characters of a source's and a pipeline's name.
func projectNameOf(directory string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			return r
		}
		return '_'
	}, strings.ToLower(directory))
}

// writeStarterProject writes the starter project into dir, which it makes if
// it is missing. What is there already is left as it is, but for the lines a
// .gitignore lacks. The project file is last: an init that failed before it
// can be run again.
func writeStarterProject(dir, name string, windows bool) (engine.InitResult, error) {
	result := engine.InitResult{Project: name, ProjectDir: dir}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return result, notWritten(err)
	}
	for _, sub := range []string{"sources", "pipelines", "queries"} {
		path := filepath.Join(dir, sub)
		err := os.Mkdir(path, 0o755)
		if info, statErr := os.Stat(path); errors.Is(err, fs.ErrExist) && statErr == nil && info.IsDir() {
			result.Kept = append(result.Kept, sub+"/")
			continue
		}
		if err != nil {
			return result, notWritten(err)
		}
		result.Created = append(result.Created, sub+"/")
	}
	if err := ignoreEnvFiles(dir, &result); err != nil {
		return result, notWritten(err)
	}
	if !windows {
		result.EnvVars = []string{envDevUser, envDevPassword}
		switch err := writeNew(filepath.Join(dir, EnvFileName), strings.Join(result.EnvVars, "=\n")+"=\n"); {
		case errors.Is(err, fs.ErrExist):
			result.Kept = append(result.Kept, EnvFileName)
		case err != nil:
			return result, notWritten(err)
		default:
			result.Created = append(result.Created, EnvFileName)
		}
	}
	switch err := writeNew(filepath.Join(dir, engine.ProjectFileName), starterProjectFile(name, windows)); {
	case errors.Is(err, fs.ErrExist):
		return result, projectExists(dir)
	case err != nil:
		return result, notWritten(err)
	}
	result.Created = append(result.Created, engine.ProjectFileName)

	in := ""
	if dir != "." {
		in = " --project-dir " + shellWord(dir)
	}
	result.NextCommands = []string{"scoot validate" + in, "scoot doctor" + in}
	return result, nil
}

// writeNew writes a file that is not there yet; fs.ErrExist where it is. Its
// permissions are ordinary, scoot.env's too: the image runs as a user of its
// own, and an env file it cannot read stops it.
func writeNew(path, text string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = f.WriteString(text)
	return errors.Join(err, f.Close())
}

// ignoredByName reports whether a .gitignore's lines hold a file's name with
// no line after it that takes the file back in: of the lines that match a
// file, git heeds the last.
func ignoredByName(lines []string, name string) bool {
	held := false
	for _, line := range lines {
		if line == name {
			held = true
		} else if pattern, negated := strings.CutPrefix(line, "!"); negated && mayMatch(pattern, name) {
			held = false
		}
	}
	return held
}

// mayMatch reports whether a pattern of a .gitignore matches a file beside
// it. Where it cannot tell it says yes, which costs a line written twice,
// where a wrong no costs a password in a repository: so letter case, which
// git heeds or not by its settings, counts for nothing.
func mayMatch(pattern, name string) bool {
	pattern = strings.TrimPrefix(pattern, "/")
	for strings.HasPrefix(pattern, "**/") {
		pattern = strings.TrimPrefix(pattern, "**/")
	}
	if strings.Contains(pattern, "[[:") {
		return true // a class, such as [[:alpha:]], which path.Match does not read
	}
	pattern = strings.ReplaceAll(pattern, "[!", "[^")
	matched, err := path.Match(strings.ToLower(pattern), strings.ToLower(name))
	return matched || err != nil
}

// ignoreEnvFiles writes the .gitignore, or adds to the one that is there the
// lines it lacks, with the newline it uses. It runs no git.
func ignoreEnvFiles(dir string, result *engine.InitResult) error {
	const file = ".gitignore"
	path := filepath.Join(dir, file)
	held, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		result.Created = append(result.Created, file)
		return writeNew(path, strings.Join(gitignoreLines, "\n")+"\n")
	}
	if err != nil {
		return err
	}
	text, newline := strings.TrimPrefix(string(held), "\ufeff"), "\n"
	if strings.Contains(text, "\r\n") {
		newline = "\r\n"
	}
	lines := strings.Split(text, "\n")
	for i := range lines {
		// What git drops at a line's end. A tab it keeps, as part of the name.
		lines[i] = strings.TrimRight(lines[i], " \r")
	}
	added := ""
	for _, name := range gitignoreLines {
		if !ignoredByName(lines, name) {
			added += name + newline
		}
	}
	if added == "" {
		result.Kept = append(result.Kept, file)
		return nil
	}
	if text != "" && !strings.HasSuffix(text, "\n") {
		added = newline + added
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		return err
	}
	result.Changed = append(result.Changed, file)
	_, err = f.WriteString(added)
	return errors.Join(err, f.Close())
}

// starterProjectFile is the text of a starter project's project file. Its
// first line names the reference page as it is in this engine's release.
func starterProjectFile(name string, windows bool) string {
	at := "v" + engine.Version()
	if engine.DevBuild() {
		at = "main"
	}
	login := fmt.Sprintf("    user: {env: %s}\n    password: {env: %s}\n", envDevUser, envDevPassword)
	if windows {
		login = "    authentication: windows\n"
	}
	return fmt.Sprintf(`# Every key of this file: https://github.com/druarnfield/scoot/blob/%s/docs/reference/project-file.md
name: %s
engine: %s
default_environment: dev
# To add an environment, write its name and its keys beside dev, and choose it with --environment.
environments:
  dev:
    host: localhost
    database: %s
%s`, at, yamlString(name), engine.Version(), yamlString(name), login)
}

var plainName = regexp.MustCompile(`^[a-z_][a-z0-9_]*$`)

// yamlString is a name as a YAML string: bare where nothing reads it as
// anything else, and in double quotes otherwise. Go's escapes are YAML's.
func yamlString(name string) string {
	if plainName.MatchString(name) && !slices.Contains([]string{"null", "true", "false", "yes", "no", "on", "off", "y", "n"}, name) {
		return name
	}
	return strconv.Quote(name)
}

var bareWord = regexp.MustCompile(`^[\pL\pN_./\\:~+-]+$`)

// shellWord is a path as it is typed in a command: in double quotes where a
// shell would split it.
func shellWord(path string) string {
	if bareWord.MatchString(path) {
		return path
	}
	return `"` + path + `"`
}

// initText is the text form of an Init result: a line for each file and
// directory with what became of it, then what to do next.
func initText(r engine.InitResult) string {
	in := "this directory"
	if r.ProjectDir != "." {
		in = r.ProjectDir
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Started the project %s in %s:\n", oneLine(r.Project), in)
	for _, of := range []struct {
		word  string
		files []string
	}{{"created", r.Created}, {"changed", r.Changed}, {"kept", r.Kept}} {
		for _, file := range of.files {
			fmt.Fprintf(&b, "  %-8s %s\n", of.word, file)
		}
	}
	b.WriteString("Next:\n")
	for i, command := range r.NextCommands {
		fmt.Fprintf(&b, "  %s\n", command)
		if i == 0 && len(r.EnvVars) > 0 {
			fmt.Fprintf(&b, "  fill in %s in %s\n", strings.Join(r.EnvVars, ", "), filepath.Join(r.ProjectDir, EnvFileName))
		}
	}
	return b.String()
}
