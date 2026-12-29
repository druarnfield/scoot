package cli_test

// The log line of a workbook that was read (file sources spec #394, sections
// 10 and 20; issue #414): the rows its rules dropped, in all and by rule.

import (
	"reflect"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
)

func TestAFileFinishedLogLineHasTheRowsDroppedInAllAndByEachRule(t *testing.T) {
	const message = "file branch-sales-11.xlsx finished: 3 rows, 2,104 bytes in 0.0 s; 2 rows dropped (1 by blank, 1 by drop_rows: Total *)"
	eng := succeededRun()
	eng.events = append(eng.events[:2:2], append([]engine.Event{{
		Event: engine.EventFileFinished, Level: engine.LevelInfo, RunID: ptr(runID), Pipeline: ptr("orders"),
		File: ptr("branch-sales-11.xlsx"), Rows: ptr(int64(3)), Bytes: ptr(int64(2104)), DurationMS: ptr(int64(0)),
		RowsDropped: ptr(int64(2)), Dropped: map[string]int64{"blank": 1, "repeated_header": 0, "drop_rows: Total *": 1},
		Message: message,
	}}, eng.events[2:]...)...)
	r, _ := logRun(eng, nil, false, "run", "--log-format", "json")
	lines := jsonLines(t, r.stderr)
	if len(lines) != 6 {
		t.Fatalf("%d lines, want 6:\n%s", len(lines), r.stderr)
	}
	line := lines[2]
	if got, want := keys(line), []string{"bytes", "dropped", "duration_ms", "event", "file", "level", "msg", "pipeline", "rows", "rows_dropped", "run_id", "time"}; !reflect.DeepEqual(got, want) {
		t.Errorf("file_finished keys = %v, want %v", got, want)
	}
	wantDropped := map[string]any{"blank": 1.0, "repeated_header": 0.0, "drop_rows: Total *": 1.0}
	if line["rows_dropped"] != 2.0 || !reflect.DeepEqual(line["dropped"], wantDropped) {
		t.Errorf("file_finished has rows_dropped %v and dropped %v; want 2 and %v", line["rows_dropped"], line["dropped"], wantDropped)
	}
	// No other line gains the fields.
	for i, l := range lines {
		for _, key := range []string{"rows_dropped", "dropped"} {
			if _, has := l[key]; has && i != 2 {
				t.Errorf("line %d has %s: %v", i+1, key, l)
			}
		}
	}
	text, _ := logRun(eng, nil, false, "run")
	if !strings.Contains(text.stderr, message) {
		t.Errorf("the text log lacks the file's line:\n%s", text.stderr)
	}
}
