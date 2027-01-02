package main

import (
	"embed"
	"path/filepath"
	"slices"
	"strings"
)

// What the job reports is declared here and nowhere else: a statement, an
// arm, and a line, which is a statement read by its arms.

// The server modes, as scripts/ssas-runner/setup.ps1 takes them. A job has
// one.
const (
	tabular          = "tabular"
	multidimensional = "multidimensional"
)

// statement is one statement, and the database it reads.
type statement struct {
	mode     string
	name     string
	database string // made by scripts/ssas-runner/floor-databases.ps1, but for awmd, which setup.ps1 restores
	file     string // under statements/, its ending the language
	rows     int64  // what it must give
}

//go:embed statements
var files embed.FS

// text is the statement itself.
func (s statement) text() (string, error) {
	b, err := files.ReadFile("statements/" + s.file)
	return string(b), err
}

// language is the statement's, as scoot takes it: mdx or dax.
func (s statement) language() string { return strings.TrimPrefix(filepath.Ext(s.file), ".") }

// The kinds of program an arm is: how process starts it.
type kind int

const (
	build  kind = iota // a build of read, by scripts/ssas-runner/floor-build.sh
	dotnet             // Microsoft's .NET driver, by scripts/ssas-runner/floor-driver.ps1
	wsl                // a Linux build of read, under WSL 2 on the same machine, set up by scripts/ssas-runner/wsl.ps1
)

// arm is one way a statement is read.
type arm struct {
	name    string
	kind    kind
	program string // a build's, in the folder of the builds
	drops   bool   // it lands nothing, so it has no digest to give
	splits  bool   // the build that measures: it says where its read's time went, and hears the reply below the seal
	played  bool   // it reads the line's recorded reply from a sender on this machine, and not the server
	// asks is the value of the key response_encoding its read is under,
	// binary or text. Empty, the key is not set: the build's default path,
	// which is all the release has.
	asks string
}

// The values of the key response_encoding that this build accepts, as
// internal/project has them.
const (
	asksBinary = "binary"
	asksText   = "text"
)

var (
	released  = arm{name: "0.3.2", program: "read-0.3.2"}
	thisBuild = arm{name: "this build", program: "read-this-build"}
	driver    = arm{name: "the .NET driver", kind: dotnet, drops: true}

	releasedLinux  = arm{name: "0.3.2 on Linux", kind: wsl, program: "read-0.3.2"}
	thisBuildLinux = arm{name: "this build on Linux", kind: wsl, program: "read-this-build"}

	// This build under each value of the key (#597). They are the build the
	// ratio is of.
	underText   = arm{name: "this build, text", program: "read-this-build", asks: asksText}
	underBinary = arm{name: "this build, binary", program: "read-this-build", asks: asksBinary}

	// The arms of a line of the headroom (headroom.go). The headroom is of
	// the build the ratio is of, from the server and from the playback. The
	// build that measures is this build too, made with the tag
	// scoot_readsplit, and no headroom and no ratio is of it.
	measured           = arm{name: "this build, measuring", program: "read-split", splits: true}
	playedBack         = arm{name: "this build from the playback", program: "read-this-build", played: true}
	playedBackMeasured = arm{name: "this build from the playback, measuring", program: "read-split", splits: true, played: true}
)

// line is a statement read by its arms, in so many counted rounds. Every
// other arm is held against the first, and the last is this build's.
type line struct {
	statement
	how      string // what tells it from another line of the statement
	arms     []arm
	rounds   int
	mbit     float64 // above 0, the arms read through a relay that holds them to this many Mbit/s
	reported bool    // held to nothing, now and later
	headroom bool    // one of the floor's statements beside its playback: held to nothing, in the job of the floor's statements
	// encodings: one of the floor's statements under each value of the key
	// response_encoding, against 0.3.2: held to nothing, in the job of the
	// floor's statements. Its arms are 0.3.2, text and binary, in that order.
	encodings bool
}

// title is the line's name in the job, and what STATEMENT= takes.
func (l line) title() string { return strings.TrimSpace(l.name + " " + l.how) }

// last is the line's arm that is this build's.
func (l line) last() arm { return l.arms[len(l.arms)-1] }

var (
	tabularDense = statement{tabular, "dense", "bench", "tabular-dense.mdx", 1_000_000}
	tabularEmpty = statement{tabular, "mostly empty", "bench", "tabular-mostly-empty.mdx", 1_000_000}
	tabularFact  = statement{tabular, "DAX fact table", "bench", "tabular-fact-table.dax", 5_000_000}
	cubeDense    = statement{multidimensional, "dense", "benchmd", "multidimensional-dense.mdx", 2_000_000}
	cubeEmpty    = statement{multidimensional, "mostly empty", "benchmd", "multidimensional-mostly-empty.mdx", 2_000_000}
	sampleSales  = statement{multidimensional, "sample cube sales", "awmd", "sample-sales.mdx", 60_391}
	sampleEmpty  = statement{multidimensional, "sample cube mostly empty", "awmd", "sample-mostly-empty.mdx", 683_908}
	sampleBuyers = statement{multidimensional, "DAX customers table", "awmd", "sample-customers.dax", 18_484}
	bothBuilds   = []arm{released, thisBuild}
	// Binary is beside the driver in the rounds the default path is, so that
	// the server's CPU under each is over the driver's in one line.
	besideADriver   = []arm{driver, thisBuild, underBinary}
	underEachValue  = []arm{released, underText, underBinary}
	bothLinuxBuilds = []arm{releasedLinux, thisBuildLinux}
	// The build that measures is first: its read that is not counted
	// records the reply that the two after this build's are sent.
	besidePlayback = []arm{measured, thisBuild, playedBack, playedBackMeasured}
	// The same four under binary: what they record, play back and split is
	// the binary reply.
	besideBinaryPlayback = under(asksBinary, besidePlayback)
)

// under are the arms with their reads asked for a value of the key.
func under(asks string, arms []arm) []arm {
	of := slices.Clone(arms)
	for i := range of {
		of[i].asks = asks
	}
	return of
}

const (
	throughRelay = "at 100 Mbit/s"
	withDriver   = "beside the .NET driver"
	fromWSL      = "from Linux"
	withPlayback = "beside its playback"

	underEachEncoding  = "under each response encoding"
	withBinaryPlayback = withPlayback + ", binary"
)

// lines are the four statements of the floor, each of them again under each
// value of the key response_encoding (#597) and beside its playback (#618),
// as text and then as binary, and then what is reported beside them and held to nothing
// (the SSAS reader spec, section 11). The lines beside a playback come after
// the four, so that no read of a ratio comes after one of them. The
// driver pays over a second a process for its start, so it is read on the
// four statements alone: each takes it more than 4 seconds. The line from
// Linux is the last of its mode, so that WSL's virtual machine runs beside no
// other line: floor.sh shuts it down before the first, and it starts again
// with this line's first read.
//
// No statement here may return a 4-byte real (xsd:float). Since 0.3.2 scoot
// lands one as the value its 4 bytes hold and not as the nine digits the server
// sends, by the owner's ruling (#587), so where nine digits do not name the
// value exactly the two builds' digests differ, and the line fails for it.
var lines = []line{
	{statement: tabularDense, arms: bothBuilds, rounds: 5},
	{statement: tabularEmpty, arms: bothBuilds, rounds: 5},
	{statement: cubeDense, arms: bothBuilds, rounds: 5},
	{statement: cubeEmpty, arms: bothBuilds, rounds: 5},

	{statement: tabularDense, how: underEachEncoding, arms: underEachValue, rounds: 3, encodings: true},
	{statement: tabularEmpty, how: underEachEncoding, arms: underEachValue, rounds: 3, encodings: true},
	{statement: cubeDense, how: underEachEncoding, arms: underEachValue, rounds: 3, encodings: true},
	{statement: cubeEmpty, how: underEachEncoding, arms: underEachValue, rounds: 3, encodings: true},

	{statement: tabularDense, how: withPlayback, arms: besidePlayback, rounds: 3, headroom: true},
	{statement: tabularEmpty, how: withPlayback, arms: besidePlayback, rounds: 3, headroom: true},
	{statement: tabularDense, how: withBinaryPlayback, arms: besideBinaryPlayback, rounds: 3, headroom: true},
	{statement: tabularEmpty, how: withBinaryPlayback, arms: besideBinaryPlayback, rounds: 3, headroom: true},
	{statement: cubeDense, how: withPlayback, arms: besidePlayback, rounds: 3, headroom: true},
	{statement: cubeEmpty, how: withPlayback, arms: besidePlayback, rounds: 3, headroom: true},
	{statement: cubeDense, how: withBinaryPlayback, arms: besideBinaryPlayback, rounds: 3, headroom: true},
	{statement: cubeEmpty, how: withBinaryPlayback, arms: besideBinaryPlayback, rounds: 3, headroom: true},

	{statement: tabularDense, how: throughRelay, arms: bothBuilds, rounds: 3, mbit: 100, reported: true},
	{statement: tabularDense, how: withDriver, arms: besideADriver, rounds: 3, reported: true},
	{statement: tabularEmpty, how: withDriver, arms: besideADriver, rounds: 3, reported: true},
	{statement: tabularFact, arms: bothBuilds, rounds: 3, reported: true},
	{statement: tabularDense, how: fromWSL, arms: bothLinuxBuilds, rounds: 3, reported: true},
	{statement: cubeDense, how: throughRelay, arms: bothBuilds, rounds: 3, mbit: 100, reported: true},
	{statement: cubeDense, how: withDriver, arms: besideADriver, rounds: 3, reported: true},
	{statement: cubeEmpty, how: withDriver, arms: besideADriver, rounds: 3, reported: true},
	{statement: sampleSales, arms: bothBuilds, rounds: 3, reported: true},
	{statement: sampleEmpty, arms: bothBuilds, rounds: 3, reported: true},
	{statement: sampleBuyers, arms: bothBuilds, rounds: 3, reported: true},
	{statement: cubeDense, how: fromWSL, arms: bothLinuxBuilds, rounds: 3, reported: true},
}

// The parts of a mode's lines, a job each: all of a mode's in one job take
// over 30 minutes.
const (
	partFloor    = "floor"    // the floor's statements, each under each response encoding, and each beside its playback
	partReported = "reported" // what is held to nothing
)

// chosen are a mode's lines: all of them, those of one part, or the one of
// that title.
func chosen(mode, part, only string) (of []line) {
	for _, l := range lines {
		inPart := part == "" || part == partFloor && !l.reported || part == partReported && l.reported
		if l.mode == mode && inPart && (only == "" || l.title() == only) {
			of = append(of, l)
		}
	}
	return of
}
