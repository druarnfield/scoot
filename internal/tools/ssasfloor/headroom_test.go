package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// besideItsPlayback is a line of the headroom over the ten rows of grid.
var besideItsPlayback = line{statement: grid.statement, how: withPlayback, arms: besidePlayback, rounds: 3, headroom: true}

// playingBack answers a line of the headroom: 8 s from the server and 2 s from
// the playback, and a tenth more for the build that measures. It splits the
// time of that build 500 samples to the second.
type playingBack struct {
	heardFromPlayback below            // nil fields: as it was recorded
	noSplit           bool             // the build that measures gives no split
	parts             map[string]int64 // of each 100 samples from the server
	asked             []string
}

var recordedReply = below{SHA256: strings.Repeat("ab", 32), Type: "application/xml+xpress", Bytes: 52_000_000, Frames: 7200, Records: 7200}

func (f *playingBack) read(_ line, a arm, digest bool) (reading, error) {
	f.asked = append(f.asked, fmt.Sprintf("%s %v", a.name, digest))
	r := reading{Rows: 10, Columns: 5, Seconds: 8, PeakMemory: 100 << 20, Commit: "c0ffee", DuckDB: "v9"}
	if a.played {
		r.Seconds = 2
	}
	if digest {
		r.Digest = "same"
	}
	if !a.splits {
		return r, nil
	}
	r.Seconds *= 1.1
	if digest {
		heard := recordedReply
		if a.played && f.heardFromPlayback != (below{}) {
			heard = f.heardFromPlayback
		}
		r.Below = &heard
	}
	if f.noSplit {
		return r, nil
	}
	parts := map[string]int64{"wire": 50, "unseal": 5, "decompress": 10, "xml": 20, "values": 6, "batch": 4, "handing": 3, "other": 2}
	if f.parts != nil {
		parts = f.parts
	}
	if a.played {
		parts = map[string]int64{"wire": 4, "unseal": 10, "decompress": 20, "xml": 40, "values": 12, "batch": 8, "handing": 4, "other": 2}
	}
	r.Split = &split{Samples: 100, Parts: parts, DuckDB: map[string]int64{"waiting": 60, "copying": 25, "own": 10}}
	return r, nil
}

// The build that measures reads first, since its read that is not counted
// records the reply the playback sends.
func TestALineOfTheHeadroomRecordsBeforeItPlaysBack(t *testing.T) {
	f := &playingBack{}
	if o := measure(besideItsPlayback, f.read); o.err != nil {
		t.Fatal(o.err)
	}
	want := []string{"this build, measuring true", "this build true", "this build from the playback true", "this build from the playback, measuring true"}
	if !slices.Equal(f.asked[:4], want) || len(f.asked) != 16 {
		t.Errorf("the reads were %q", f.asked)
	}
}

func TestTheHeadroomIsTheServersTimeOverThePlaybacks(t *testing.T) {
	text, err := floor([]line{grid, besideItsPlayback}, func(l line, a arm, digest bool) (reading, error) {
		if l.headroom {
			return (&playingBack{}).read(l, a, digest)
		}
		return slow().read(l, a, digest)
	}, "A Processor 9000", &strings.Builder{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"### The headroom of the read path, and where a read's time goes",
		"at 1 scoot is the limit, at 3 the server and the wire are",
		// 10 rows in 8 s and in 2 s.
		"| dense | 10 | 8.00 s | 1 | 2.00 s | 5 | 4.00 (4.00 to 4.00) |",
		// Three rounds of 100 samples, and the whole is the measuring build's.
		"| dense | the server | 8.80 s | 50.0% | 5.0% | 10.0% | 20.0% | 0.0% | 6.0% | 4.0% | 3.0% | 2.0% | 300 |",
		"| dense | the playback | 2.20 s | 4.0% | 10.0% | 20.0% | 40.0% | 0.0% | 12.0% | 8.0% | 4.0% | 2.0% | 300 |",
		// DuckDB's side, of the 95 samples of each extract.
		"| dense | the server | 63.2% | 26.3% | 10.5% |",
		"52000000 bytes below the seal, in 7200 frames and 7200 DIME records",
		"`abababab",
		"1.10 (1.10 to 1.10) of this build's time from the server, and 1.10 (1.10 to 1.10) from the playback",
		"- this build, measuring is commit `c0ffee` with DuckDB v9.",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the summary does not contain %q:\n%s", want, text)
		}
	}
	// A line of the headroom is in no other table.
	if strings.Count(text, "from the playback") > 6 || strings.Contains(text, "| dense beside its playback | this build") {
		t.Errorf("the line is in another table:\n%s", text)
	}
}

// What cannot be trusted is not reported: a playback that was not the recorded
// bytes, a build that measured nothing, parts that are not all the samples.
func TestALineOfTheHeadroomFailsWhenItsFiguresCannotBeTrusted(t *testing.T) {
	other := recordedReply
	other.SHA256 = strings.Repeat("cd", 32)
	for what, c := range map[string]struct {
		f    *playingBack
		says string
	}{
		"other bytes":   {&playingBack{heardFromPlayback: other}, "was not heard as the bytes that were recorded"},
		"no split":      {&playingBack{noSplit: true}, "gave no split"},
		"parts missing": {&playingBack{parts: map[string]int64{"wire": 50}}, "50 of its 100 samples"},
	} {
		text, err := floor([]line{besideItsPlayback}, c.f.read, "A Processor 9000", &strings.Builder{})
		if err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: the job's error is %v, want it to say %q", what, err, c.says)
		}
		if !strings.Contains(text, "**failed**") {
			t.Errorf("%s: the summary does not say that the line failed:\n%s", what, text)
		}
	}
}

// Each of the floor's four statements has its line, in the job of the floor's
// own statements, after them.
func TestTheLinesOfTheHeadroom(t *testing.T) {
	var got []string
	for _, l := range lines {
		if !l.headroom {
			continue
		}
		arms := besidePlayback
		if l.how == withBinaryPlayback {
			arms = besideBinaryPlayback
		}
		if l.reported || l.rounds != 3 || !slices.Equal(l.arms, arms) {
			t.Errorf("%s, %s: %d rounds of %v", l.mode, l.title(), l.rounds, l.arms)
		}
		got = append(got, l.mode+", "+l.title()+": "+l.file)
	}
	want := []string{
		"tabular, dense beside its playback: tabular-dense.mdx",
		"tabular, mostly empty beside its playback: tabular-mostly-empty.mdx",
		"tabular, dense beside its playback, binary: tabular-dense.mdx",
		"tabular, mostly empty beside its playback, binary: tabular-mostly-empty.mdx",
		"multidimensional, dense beside its playback: multidimensional-dense.mdx",
		"multidimensional, mostly empty beside its playback: multidimensional-mostly-empty.mdx",
		"multidimensional, dense beside its playback, binary: multidimensional-dense.mdx",
		"multidimensional, mostly empty beside its playback, binary: multidimensional-mostly-empty.mdx",
	}
	if !slices.Equal(got, want) {
		t.Errorf("the lines of the headroom are %q, want %q", got, want)
	}
	for _, mode := range []string{tabular, multidimensional} {
		floors := chosen(mode, partFloor, "")
		// The four beside a playback are the last, after the lines under each
		// response encoding (#597).
		if len(floors) != 8 || floors[0].headroom || floors[1].headroom || !floors[4].headroom || !floors[5].headroom || !floors[6].headroom || !floors[7].headroom {
			t.Errorf("%s: the floor's job measures %v", mode, floors)
		}
		for _, l := range chosen(mode, partReported, "") {
			if l.headroom {
				t.Errorf("%s: %s is in the job of what is reported", mode, l.title())
			}
		}
	}
	if !measured.splits || measured.played || !playedBack.played || playedBack.splits || !playedBackMeasured.splits || !playedBackMeasured.played {
		t.Error("the arms are not what their names say")
	}
	if playedBack.program != thisBuild.program || measured.program == thisBuild.program {
		t.Error("the headroom is not of the build the ratio is of")
	}
}

// The server's CPU is the server's: a read from the playback has none, and
// does not stop the timing for it.
func TestAReadFromThePlaybackIsNotHeldToTheServersCPU(t *testing.T) {
	read := withCPU(func(line, arm, bool) (reading, error) { return reading{Seconds: 1}, nil },
		func() (float64, error) { return 7, nil })
	if r, err := read(besideItsPlayback, playedBack, false); err != nil || r.ServerCPU != 0 {
		t.Errorf("the read gave %+v, %v", r, err)
	}
	if _, err := read(besideItsPlayback, thisBuild, false); err == nil {
		t.Error("a read from the server whose CPU did not move passed")
	}
}
