package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// The whole of a line under each response encoding, and of a line of the
// headroom under binary, with the real programs, the fake server standing
// for SSAS (#597): the release's build reads beside this build under text
// and under binary, all three land one digest, and the binary reply is
// recorded, played back and heard as the same bytes. Skipped without the
// builds, as TestALineOfTheHeadroomWithTheRealPrograms is.
func TestTheLinesUnderBinaryWithTheRealPrograms(t *testing.T) {
	programs := os.Getenv(builtPrograms)
	if programs == "" {
		t.Skipf("%s does not name a folder of the floor's builds", builtPrograms)
	}
	each, played := underEach, besideItsBinaryPlayback
	each.statement, played.statement = tabularDense, tabularDense
	each.rows, each.rounds, played.rows, played.rounds = 30000, 1, 30000, 1
	text, err := each.text()
	if err != nil {
		t.Fatal(err)
	}
	fields := []xmlatest.Field{{Name: "[Customer].[Name]", Type: "xsd:string"}, {Name: "[Measures].[Amount]", Type: "xsd:double"}}
	rows := make([]string, each.rows)
	for i := range rows {
		name, amount := xmlatest.ElementName(fields[0].Name), xmlatest.ElementName(fields[1].Name)
		rows[i] = fmt.Sprintf("<%s>customer %d</%s><%s>%d.5</%s>", name, i, name, amount, i, amount)
	}
	srv := xmlatest.Start(t, xmlatest.Options{FrameBytes: xmlatest.SSASFrameBytes})
	srv.Reply(text, xmlatest.Rowset(fields, rows...))
	for _, set := range senderAccount() {
		name, value, _ := strings.Cut(set, "=")
		t.Setenv(name, value)
	}

	var log strings.Builder
	summary, err := floor([]line{each, played}, process(t.Context(), programs, server{host: srv.Host(), port: strconv.Itoa(srv.Port())}), "A Processor 9000", &log)
	if err != nil {
		t.Fatalf("%v\n%s", err, log.String())
	}
	t.Log(summary)
	// Under each response encoding, binary reads twice; beside the binary
	// playback, the two arms that read the server read twice each.
	if got := srv.Stats().BinaryReplies; got != 6 {
		t.Errorf("the server sent %d replies as binary XML, want 6", got)
	}
	if got := srv.Stats().Statements; got != 10 {
		t.Errorf("the server was sent %d statements, want 10", got)
	}
	for _, want := range []string{
		"| dense | 30000 | 2 |",
		"| dense, binary | 30000 |", "| dense, binary | the server |", "| dense, binary | the playback |",
		"of the type application/sx+xpress",
		"| dense under each response encoding | 0.3.2 | this build, binary |",
	} {
		if !strings.Contains(summary, want) {
			t.Errorf("the summary does not contain %q", want)
		}
	}
}
