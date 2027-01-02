package main

import "embed"

// What the job reports is declared here and nowhere else: a statement, an
// arm, and a line, which is a statement read by its arms.

// The server modes, as scripts/ssas-runner/setup.ps1 takes them. A job has
// one.
const (
	tabular          = "tabular"
	multidimensional = "multidimensional"
)

// statement is one MDX statement, and the database it reads.
type statement struct {
	mode     string
	name     string
	database string // made by scripts/ssas-runner/floor-databases.ps1
	file     string // under statements/
	rows     int64  // what it must land
}

//go:embed statements
var files embed.FS

// text is the statement itself.
func (s statement) text() (string, error) {
	b, err := files.ReadFile("statements/" + s.file)
	return string(b), err
}

// arm is one way a statement is read. The program is one that
// scripts/ssas-runner/floor-build.sh builds.
type arm struct{ name, program string }

var (
	released  = arm{"0.3.2", "read-0.3.2"}
	thisBuild = arm{"this build", "read-this-build"}
)

// line is a statement read by its arms, in so many counted rounds. Every
// other arm is held against the first.
type line struct {
	statement
	arms   []arm
	rounds int
}

// lines are the four statements of the floor (the SSAS reader spec, section
// 11).
var lines = []line{
	{statement{tabular, "dense", "bench", "tabular-dense.mdx", 1_000_000}, []arm{released, thisBuild}, 5},
	{statement{tabular, "mostly empty", "bench", "tabular-mostly-empty.mdx", 1_000_000}, []arm{released, thisBuild}, 5},
	{statement{multidimensional, "dense", "benchmd", "multidimensional-dense.mdx", 2_000_000}, []arm{released, thisBuild}, 5},
	{statement{multidimensional, "mostly empty", "benchmd", "multidimensional-mostly-empty.mdx", 2_000_000}, []arm{released, thisBuild}, 5},
}

// chosen are a mode's lines: all of them, or those of one statement's name.
func chosen(mode, only string) (of []line) {
	for _, l := range lines {
		if l.mode == mode && (only == "" || l.name == only) {
			of = append(of, l)
		}
	}
	return of
}
