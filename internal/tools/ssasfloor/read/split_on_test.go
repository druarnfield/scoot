//go:build scoot_readsplit

package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

func manySold(n int) []string {
	rows := make([]string, n)
	for i := range rows {
		rows[i] = sold(fmt.Sprint(i), "xsd:double", fmt.Sprintf("%d.5", i))
	}
	return rows
}

func readFrom(t *testing.T, host string, port int, digest bool, record string) result {
	t.Helper()
	got, err := read(context.Background(), request{
		host: host, port: port, database: "bench",
		user: xmlatest.Domain + `\` + xmlatest.User, password: xmlatest.Password,
		statement: sales, language: "mdx", digest: digest, record: record,
	})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// The build that measures says, for every moment it looked, which part of
// the read was going: the parts are all the moments, and a server that is
// silent for most of the read is most of them.
func TestTheBuildThatMeasuresSaysWhereTheTimeWent(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{})
	srv.ReplyAfter(sales, xmlatest.Rowset([]xmlatest.Field{customer, amount}, manySold(20000)...), 600*time.Millisecond)
	got := readFrom(t, srv.Host(), srv.Port(), false, "")
	s := got.Split
	if s == nil || s.Samples < 50 {
		t.Fatalf("the split is %+v", s)
	}
	var parts, duck int64
	for _, name := range []string{"wire", "unseal", "decompress", "xml", "tokens", "values", "batch", "handing", "other"} {
		n, ok := s.Parts[name]
		if !ok {
			t.Errorf("no part %q", name)
		}
		parts += n
	}
	if parts != s.Samples || len(s.Parts) != 9 {
		t.Errorf("the parts are %v, which come to %d of %d samples", s.Parts, parts, s.Samples)
	}
	if wire := s.Parts["wire"]; wire*2 < s.Samples {
		t.Errorf("the server was silent for 600 ms, and the wire is %d of %d samples: %v", wire, s.Samples, s.Parts)
	}
	for _, name := range []string{"own", "waiting", "copying"} {
		duck += s.DuckDB[name]
	}
	if duck == 0 || duck > s.Samples || len(s.DuckDB) != 3 {
		t.Errorf("DuckDB's side is %v of %d samples", s.DuckDB, s.Samples)
	}
	if took := s.Spans["connect"] + s.Spans["open"] + s.Spans["extract"]; took <= 0 || took > got.Seconds+0.001 || s.Spans["open"] < 0.5 {
		t.Errorf("the spans are %v of %.3f s", s.Spans, got.Seconds)
	}
	if got.Below != nil {
		t.Errorf("a read that was asked for no digest heard its reply: %+v", got.Below)
	}
}

// The read that is not counted records its reply, and the recording played
// back by another server is heard as the same bytes and lands the same rows.
func TestTheBuildThatMeasuresRecordsAReplyThatPlaysBackTheSame(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{FrameBytes: 7268})
	srv.Reply(sales, xmlatest.Rowset([]xmlatest.Field{customer, amount}, manySold(20000)...))
	file := filepath.Join(t.TempDir(), "reply")
	was := readFrom(t, srv.Host(), srv.Port(), true, file)
	if was.Below == nil || was.Below.Frames < 3 || was.Below.Records < 1 || was.Below.Bytes < 1000 || len(was.Below.SHA256) != 64 || was.Below.Type != xmlatest.ContentTypeCompressed {
		t.Fatalf("what was heard below the seal is %+v", was.Below)
	}

	kept, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer kept.Close()
	recorded, err := xmlatest.ReadRecorded(kept)
	if err != nil {
		t.Fatal(err)
	}
	if len(recorded.Frames) != was.Below.Frames || len(recorded.Records) != was.Below.Records {
		t.Errorf("the file holds %d frames in %d records, and %d in %d were heard", len(recorded.Frames), len(recorded.Records), was.Below.Frames, was.Below.Records)
	}
	again, err := xmlatest.Serve(xmlatest.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(again.Close)
	if err := again.PlayBack(sales, recorded); err != nil {
		t.Fatal(err)
	}
	got := readFrom(t, again.Host(), again.Port(), true, "")
	if got.Below == nil || *got.Below != *was.Below {
		t.Errorf("played back, %+v was heard, and %+v was recorded", got.Below, was.Below)
	}
	if got.Digest != was.Digest || got.Rows != 20000 {
		t.Errorf("played back, %d rows landed with the digest %s, not %s", got.Rows, got.Digest, was.Digest)
	}
}
