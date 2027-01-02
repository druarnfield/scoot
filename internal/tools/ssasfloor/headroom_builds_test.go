package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// The whole of a line of the headroom with the real programs, the fake
// server standing for SSAS: the reply is recorded, played back, heard as the
// same bytes and landed as the same rows. It needs the builds that
// scripts/ssas-runner/floor-build.sh makes, in the folder this names, and is
// skipped without: building them takes minutes.
const builtPrograms = "SSASFLOOR_TEST_BUILDS"

func TestALineOfTheHeadroomWithTheRealPrograms(t *testing.T) {
	programs := os.Getenv(builtPrograms)
	if programs == "" {
		t.Skipf("%s does not name a folder of the floor's builds", builtPrograms)
	}
	l := besideItsPlayback
	l.statement = tabularDense
	l.rows, l.rounds = 30000, 1
	text, err := l.text()
	if err != nil {
		t.Fatal(err)
	}
	fields := []xmlatest.Field{{Name: "[Customer].[Name]", Type: "xsd:string"}, {Name: "[Measures].[Amount]", Type: "xsd:double"}}
	rows := make([]string, l.rows)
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
	summary, err := floor([]line{l}, process(t.Context(), programs, server{host: srv.Host(), port: strconv.Itoa(srv.Port())}), "A Processor 9000", &log)
	if err != nil {
		t.Fatalf("%v\n%s", err, log.String())
	}
	t.Log(summary)
	// One statement reached the server for each of the two arms that read
	// it, twice each: the other two were answered by the playback.
	if got := srv.Stats().Statements; got != 4 {
		t.Errorf("the server was sent %d statements, want 4", got)
	}
	for _, want := range []string{"| dense | 30000 |", "| dense | the server |", "| dense | the playback |", "frames and"} {
		if !strings.Contains(summary, want) {
			t.Errorf("the summary does not contain %q", want)
		}
	}
}
