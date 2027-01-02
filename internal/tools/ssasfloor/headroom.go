package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// The headroom of the read path, and where a read's time goes (#618;
// docs/maintainers/benchmarks.md). A line of it reads one of the floor's
// statements four ways: by the build that measures, by this build, and by
// both again from a sender on this machine that plays the server's own
// reply back. The headroom is this build's time from the server over its
// time from the playback. Where the time goes is the measuring build's count
// of the parts of its read. Both are reported and held to nothing.
//
// A line's four arms are in that order, whatever they are asked for: a line
// under binary (#597) has the same four with their reads asked for binary,
// so what it records, plays back and splits is the binary reply.

// The places of a headroom line's arms.
const (
	armMeasured       = iota // the build that measures, from the server: it records
	armBuild                 // the build the ratio is of, from the server
	armPlayed                // the build the ratio is of, from the playback
	armPlayedMeasured        // the build that measures, from the playback
)

// statementUnder is a headroom line's name in the summary: its statement,
// and the response encoding its arms ask for, when they ask for one.
func (o outcome) statementUnder() string { return titleUnder(o.name, o.arms[armMeasured]) }

// split is where a read's time went, as the build that measures counts it
// (read/main.go).
type split struct {
	Samples int64              `json:"samples"`
	Parts   map[string]int64   `json:"parts"`
	DuckDB  map[string]int64   `json:"duckdb"`
	Spans   map[string]float64 `json:"spans"`
}

// below is the statement's reply as the build that measures heard it below
// the seal, on a read that is not counted (read/main.go).
type below struct {
	SHA256  string `json:"sha256"`
	Type    string `json:"type"`
	Bytes   int64  `json:"bytes"`
	Frames  int    `json:"frames"`
	Records int    `json:"records"`
}

// The parts of a read, in the order of the summary's columns, and the parts
// of DuckDB's side of the hand-off.
var (
	parts     = []string{"wire", "unseal", "decompress", "xml", "tokens", "values", "batch", "handing", "other"}
	duckParts = []string{"waiting", "copying", "own"}
)

// measuredWell says what is wrong with a read of the build that measures:
// no split, parts that are not all of its samples, or, on a read that is not
// counted, no reply heard.
func (r reading) measuredWell(digest bool) error {
	if r.Split == nil || r.Split.Samples == 0 {
		return fmt.Errorf("gave no split of its time")
	}
	var named int64
	for _, part := range parts {
		named += r.Split.Parts[part]
	}
	if named != r.Split.Samples {
		return fmt.Errorf("gave parts that are %d of its %d samples", named, r.Split.Samples)
	}
	if digest && (r.Below == nil || r.Below.Frames == 0) {
		return fmt.Errorf("heard no reply below the seal")
	}
	return nil
}

// over are an arm's times over another's, round by round, from the least
// to the most.
func (o outcome) over(a, base arm) []float64 {
	var of []float64
	for round, r := range o.counted[a.name] {
		of = append(of, r.Seconds/o.counted[base.name][round].Seconds)
	}
	slices.Sort(of)
	return of
}

// took is the middle of an arm's times.
func (o outcome) took(a arm) float64 {
	return middle(o.figures(a.name, func(r reading) float64 { return r.Seconds }))
}

// shares are the shares of an arm's samples that each of the named parts
// has, its counted rounds together, in percent, and the samples.
func (o outcome) shares(a arm, names []string, of func(*split) map[string]int64) (percent []float64, samples int64) {
	counts := make([]int64, len(names))
	for _, r := range o.counted[a.name] {
		for i, name := range names {
			counts[i] += of(r.Split)[name]
			samples += of(r.Split)[name]
		}
	}
	for _, n := range counts {
		percent = append(percent, 100*float64(n)/float64(max(samples, 1)))
	}
	return percent, samples
}

func spread(sorted []float64) string {
	return fmt.Sprintf("%.2f (%.2f to %.2f)", middle(sorted), sorted[0], sorted[len(sorted)-1])
}

// headrooms is the summary's section of the lines beside a playback.
func headrooms(done []outcome) string {
	if len(done) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "### The headroom of the read path, and where a read's time goes\n\n"+
		"Each statement is read by this build from the server, and from a sender on this machine that plays the server's own reply back: "+
		"the bytes that one read heard below the seal, in the same sealed frames and DIME records, sealed anew for each login, with nothing computed but the seal, and sent as fast as the reader takes them. "+
		"The headroom is the time from the server over the time from the playback, round by round: at 1 scoot is the limit, at 3 the server and the wire are. "+
		"In %d counted rounds, the arms in turns, and held to nothing. "+
		"A statement named with a response encoding is read with the key `response_encoding` set to it, and its playback is of that reply; one named with none is read on this build's default path.\n\n", done[0].rounds)
	b.WriteString("| statement | rows | from the server, middle | rows a second | from the playback, middle | rows a second | headroom, middle (least to most) |\n|---|---|---|---|---|---|---|\n")
	for _, o := range done {
		if o.err != nil {
			fmt.Fprintf(&b, "| %s | | | | | | **failed**: %v |\n", o.statementUnder(), o.err)
			continue
		}
		server, playback := o.took(o.arms[armBuild]), o.took(o.arms[armPlayed])
		fmt.Fprintf(&b, "| %s | %d | %.2f s | %.0f | %.2f s | %.0f | %s |\n", o.statementUnder(), o.rows, server, float64(o.rows)/server, playback, float64(o.rows)/playback, spread(o.over(o.arms[armBuild], o.arms[armPlayed])))
	}

	b.WriteString("\nWhere the time goes, by a build of this commit that marks which part of the read its reading goroutine is in, while another goroutine looks about every millisecond and counts what it finds. " +
		"Each part is its share of the samples from opening the connection to the last row landed, the counted rounds together, so the parts are the whole: " +
		"**waiting for bytes** is the read of the socket, the server's silence before its first byte included; **unsealing** a sealed frame; **decompression** of a block; " +
		"**XML** is finding a row's tags and its cells' text in a text reply; **binary tokens** is the same of a binary XML reply, where it is decoding the tokens and finding a row's cells among them; " +
		"**values** is reading a cell's text, or its stored bytes, into its value; **batches** is setting the values into a batch's columns; " +
		"**waiting for DuckDB** is handing a batch over, which waits while the queue between the reader and DuckDB is full, and after the last row until the extract table is written; " +
		"**the rest** is what no part names: the login's own work, the head of the reply, the statement sent.\n\n")
	b.WriteString("| statement | read from | whole, middle | waiting for bytes | unsealing | decompression | XML | binary tokens | values | batches | waiting for DuckDB | the rest | samples |\n|---|---|---|---|---|---|---|---|---|---|---|---|---|\n")
	from := []struct {
		name string
		arm  int
	}{{"the server", armMeasured}, {"the playback", armPlayedMeasured}}
	cells := func(percent []float64) string {
		var c strings.Builder
		for _, p := range percent {
			fmt.Fprintf(&c, " %.1f%% |", p)
		}
		return c.String()
	}
	for _, o := range done {
		if o.err != nil {
			continue
		}
		for _, f := range from {
			percent, samples := o.shares(o.arms[f.arm], parts, func(s *split) map[string]int64 { return s.Parts })
			fmt.Fprintf(&b, "| %s | %s | %.2f s |%s %d |\n", o.statementUnder(), f.name, o.took(o.arms[f.arm]), cells(percent), samples)
		}
	}

	b.WriteString("\nDuckDB's side of the hand-off, over the samples of the extract alone. It runs beside the reader, so these are no parts of the table above: " +
		"the table function **waiting for rows** from the reader, **copying** a batch into DuckDB's chunk, and **DuckDB's own work**, which is writing the extract table.\n\n")
	b.WriteString("| statement | read from | waiting for rows | copying | DuckDB's own work |\n|---|---|---|---|---|\n")
	for _, o := range done {
		if o.err != nil {
			continue
		}
		for _, f := range from {
			percent, _ := o.shares(o.arms[f.arm], duckParts, func(s *split) map[string]int64 { return s.DuckDB })
			fmt.Fprintf(&b, "| %s | %s |%s\n", o.statementUnder(), f.name, cells(percent))
		}
	}
	b.WriteString("\n")
	for _, o := range done {
		if o.err != nil {
			continue
		}
		fmt.Fprintf(&b, "- %s: the reply is %d bytes below the seal, in %d frames and %d DIME records, of the type %s, and its SHA-256 with those sizes is `%s`. "+
			"The playback was heard as the same, and all four arms landed the same digest. "+
			"The build that measures took %s of this build's time from the server, and %s from the playback.\n",
			o.statementUnder(), o.recorded.Bytes, o.recorded.Frames, o.recorded.Records, o.recorded.Type, o.recorded.SHA256,
			spread(o.over(o.arms[armMeasured], o.arms[armBuild])), spread(o.over(o.arms[armPlayedMeasured], o.arms[armPlayed])))
	}
	b.WriteString("\n")
	return b.String()
}

// recordings keeps the recorded reply of each line of the headroom, and the
// sender that plays one back: the test suite's fake server, which logs a
// reader in as SSAS does and seals what it sends.
type recordings struct {
	folder string
	title  string // the line the sender plays
	sender *xmlatest.Server
}

// file is where a line's reply is recorded: a file for each statement and
// each response encoding its arms ask for.
func (p *recordings) file(l line) string {
	name := "reply-" + l.mode + "-" + strings.ReplaceAll(l.name, " ", "-")
	if asks := l.arms[0].asks; asks != "" {
		name += "-" + asks
	}
	return filepath.Join(p.folder, name)
}

// play is where the line's recorded reply is played back to whoever sends
// the statement. One recording is held at a time.
func (p *recordings) play(l line, statement string) (server, error) {
	if p.sender == nil || p.title != l.mode+l.title() {
		if p.sender != nil {
			p.sender.Close()
			p.sender = nil
		}
		file, err := os.Open(p.file(l))
		if err != nil {
			return server{}, fmt.Errorf("the reply was not recorded: %w", err)
		}
		recorded, err := xmlatest.ReadRecorded(file)
		_ = file.Close()
		if err != nil {
			return server{}, err
		}
		sender, err := xmlatest.Serve(xmlatest.Options{})
		if err != nil {
			return server{}, err
		}
		// As the sender reads it out of the request: XML has one line end.
		if err := sender.PlayBack(strings.ReplaceAll(statement, "\r\n", "\n"), recorded); err != nil {
			sender.Close()
			return server{}, err
		}
		p.sender, p.title = sender, l.mode+l.title()
	}
	return server{host: p.sender.Host(), port: strconv.Itoa(p.sender.Port())}, nil
}

// senderAccount is the sender's one account, for the reader's environment.
// Its password is the fake server's test value and opens nothing.
func senderAccount() []string {
	return []string{"SCOOT_TEST_SSAS_USER=" + xmlatest.Domain + `\` + xmlatest.User, "SCOOT_TEST_SSAS_PASSWORD=" + xmlatest.Password}
}
