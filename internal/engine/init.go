package engine

// MaxProjectName is the longest project name the records hold, in UTF-16
// code units, as SQL Server counts nvarchar.
const MaxProjectName = 128

// InitResult is what `scoot init` wrote: the `init --format json` document.
// No operation of the engine makes it: the command writes files alone, and
// neither reads a project nor connects to anything.
type InitResult struct {
	// Project is the project's name, and ProjectDir its directory as the
	// command was given it: "." for the working directory.
	Project    string `json:"project"`
	ProjectDir string `json:"project_dir"`
	// Created are the files and directories written, relative to the
	// project directory; a directory's ends in a slash. Changed are the
	// files that were there and gained lines, and Kept what was there and
	// was left as it is.
	Created []string `json:"created"`
	Changed []string `json:"changed"`
	Kept    []string `json:"kept"`
	// EnvVars are the variables to give a value in scoot.env, names only.
	// Empty under Windows authentication.
	EnvVars []string `json:"env_vars"`
	// NextCommands are the commands to run next, in order.
	NextCommands []string `json:"next_commands"`
}
