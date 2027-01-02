package main

import (
	"fmt"
	"slices"
	"strings"
)

// The floor's four statements under each value of the key response_encoding
// that this build accepts (#597; the SSAS reader spec, section 11): binary
// and text, so that the binary reader's figures exist before it is the
// default. A line of it reads the statement by 0.3.2, by this build under
// text and by this build under binary. All three must land one digest of
// the extract table, as the two sides of a ratio must. It is reported and
// held to nothing.

// The TYPE of a statement's reply under each value of the key, from a
// server that compresses (the spec's section 3).
var typeUnder = map[string]string{asksText: "application/xml+xpress", asksBinary: "application/sx+xpress"}

// cameAs says what is wrong with the reply a build that measures heard
// below the seal on a read under a value of the key: it is not in the
// response encoding that was asked for. So a line under binary whose reads
// came as text fails, and is not reported as binary's.
func (a arm) cameAs(heard *below) error {
	if want := typeUnder[a.asks]; want != "" && heard != nil && heard.Type != want {
		return fmt.Errorf("asked for %s, and the reply came as %s, not %s", a.asks, heard.Type, want)
	}
	return nil
}

// cpuOver are the server's CPU over an arm's reads over the same over
// another's, round by round, from the least to the most.
func (o outcome) cpuOver(a, base arm) []float64 {
	var of []float64
	for round, r := range o.counted[a.name] {
		of = append(of, r.ServerCPU/o.counted[base.name][round].ServerCPU)
	}
	slices.Sort(of)
	return of
}

// encodings is the summary's section of the lines under each response
// encoding: the two values side by side for each statement.
func encodings(done []outcome) string {
	if len(done) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "### The floor's statements under each response encoding\n\n"+
		"Each statement is read by 0.3.2, and by this build with the key `response_encoding` of its source set to `text` and to `binary`, in %d counted rounds, the arms in turns. "+
		"All three land the same digest of the extract table, or the line fails. A ratio is round by round. Held to nothing.\n\n", done[0].rounds)
	b.WriteString("| statement | rows | columns | 0.3.2, middle | text, middle | binary, middle | text over 0.3.2, middle (least to most) | binary over 0.3.2, middle (least to most) | binary over text, middle (least to most) |\n|---|---|---|---|---|---|---|---|---|\n")
	for _, o := range done {
		if o.err != nil {
			fmt.Fprintf(&b, "| %s | | | | | | **failed**: %v |\n", o.name, o.err)
			continue
		}
		before, text, binary := o.arms[0], o.arms[1], o.arms[2]
		fmt.Fprintf(&b, "| %s | %d | %d | %.2f s | %.2f s | %.2f s | %s | %s | %s |\n", o.name, o.rows, o.columns,
			o.took(before), o.took(text), o.took(binary), spread(o.over(text, before)), spread(o.over(binary, before)), spread(o.over(binary, text)))
	}
	b.WriteString("\n")
	return b.String()
}

// serversCPU is the summary's section of the server's CPU as a ratio: for
// each line that has an arm under a value of the key, what the server used
// over each of this build's reads over what it used over the first arm's,
// which is 0.3.2 or the .NET driver.
func serversCPU(done []outcome) string {
	var b strings.Builder
	for _, o := range done {
		if o.err != nil || o.headroom || !slices.ContainsFunc(o.arms, func(a arm) bool { return a.asks != "" }) {
			continue
		}
		if b.Len() == 0 {
			b.WriteString("### The server's CPU under each response encoding, over the other arm's\n\n" +
				"What the server's process used over a read by this build, over what it used over the other arm's read of the same round. " +
				"This build with no response encoding named reads on its default path. " +
				"Beside each CPU is the part of it that the server's process used in the kernel, which is its sockets and the scheduler and not its work on the statement. Reported, and held to nothing.\n\n" +
				"| line | the other arm | read by | the other arm's CPU, middle | of it in the kernel | this read's CPU, middle | of it in the kernel | ratio, middle (least to most) |\n|---|---|---|---|---|---|---|---|\n")
		}
		cpu := func(a arm) float64 { return middle(o.figures(a.name, func(r reading) float64 { return r.ServerCPU })) }
		kernel := func(a arm) float64 {
			return middle(o.figures(a.name, func(r reading) float64 { return r.ServerKernel }))
		}
		for _, a := range o.arms[1:] {
			fmt.Fprintf(&b, "| %s | %s | %s | %.2f s | %.2f s | %.2f s | %.2f s | %s |\n", o.title(), o.arms[0].name, a.name,
				cpu(o.arms[0]), kernel(o.arms[0]), cpu(a), kernel(a), spread(o.cpuOver(a, o.arms[0])))
		}
	}
	if b.Len() > 0 {
		b.WriteString("\n")
	}
	return b.String()
}
