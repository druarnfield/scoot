package state

// PROTOTYPE (#252): throwaway. Load state as #248 settled it: one record for
// each project, target and kind, read under the target's lock and replaced
// whole in the commit that changes the target. How a record stays readable
// across engine versions is #249's; here it is a format number and a JSON
// document, and an engine refuses a format it does not know.

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/druarnfield/scoot/internal/mssql"
)

// The kinds the prototypes have.
const (
	KindWatermark = "watermark"
	KindWindow    = "window" // PROTOTYPE (#259)
)

// Window is the document of a window: the newest period loaded, and what
// that is a period of. PROTOTYPE (#259).
type Window struct {
	Column string `json:"column"`
	Period string `json:"period"`
	// Written is how the column writes its periods (source.Written...).
	Written string `json:"written"`
	// Newest is the newest period loaded that had begun by the day of the
	// run; null when no run has loaded one.
	Newest *string `json:"newest"`
	Source string  `json:"source"`
	Reads  string  `json:"reads"`
}

const watermarkFormat = 1

// Watermark is the document of a watermark.
type Watermark struct {
	// Column and Family are the settings its meaning depends on: a run that
	// declares others stops.
	Column string `json:"column"`
	Family string `json:"family"`
	// Value is null when every run so far has extracted nothing: the target
	// holds no row, and the next extract is read whole.
	Value *string `json:"value"`
	// Source and Reads say what was read, Reads a table's name or a query's
	// hash. A change is worth a warning and stops nothing.
	Source string `json:"source"`
	Reads  string `json:"reads"`
}

var loadStateTable = []string{`CREATE TABLE _scoot.load_state (
	project nvarchar(128) NOT NULL,
	target nvarchar(400) NOT NULL,
	kind nvarchar(40) NOT NULL,
	format int NOT NULL,
	document nvarchar(max) NOT NULL,
	pipeline nvarchar(64) NOT NULL,
	run_id nchar(36) NOT NULL,
	written_at datetime2(3) NOT NULL,
	CONSTRAINT pk_scoot_load_state PRIMARY KEY NONCLUSTERED (project, target, kind)
)`}

// ReadWatermark reads the target's watermark: nil when there is none. The
// problem is why one that is there cannot be used.
func ReadWatermark(ctx context.Context, r mssql.Executor, project, targetKey string) (w *Watermark, problem string, err error) {
	return readLoadState[Watermark](ctx, r, project, targetKey, KindWatermark)
}

// ReadWindow is the same for a window. PROTOTYPE (#259).
func ReadWindow(ctx context.Context, r mssql.Executor, project, targetKey string) (w *Window, problem string, err error) {
	return readLoadState[Window](ctx, r, project, targetKey, KindWindow)
}

func readLoadState[T any](ctx context.Context, r mssql.Executor, project, targetKey, kind string) (w *T, problem string, err error) {
	rows, err := r.Query(ctx, fmt.Sprintf("SELECT format, document FROM _scoot.load_state WHERE project = %s AND target = %s AND kind = %s",
		lit(project), lit(strings.ToLower(targetKey)), lit(kind)))
	if err != nil || len(rows) == 0 {
		return nil, "", err
	}
	if format := mssql.Int(rows[0][0]); format != watermarkFormat {
		return nil, fmt.Sprintf("it is written in format %d and this engine reads format %d", format, watermarkFormat), nil
	}
	w = new(T)
	if err := json.Unmarshal([]byte(mssql.String(rows[0][1])), w); err != nil {
		return nil, "it cannot be read: " + err.Error(), nil
	}
	return w, "", nil
}

// ReplaceLoadState leaves the target with exactly the load state this run
// vouches for: nothing, or the one document of its kind. It is written in the control
// transaction, whatever the strategy.
func ReplaceLoadState(ctx context.Context, r mssql.Executor, project, targetKey, pipeline, runID, kind string, w any) error {
	target := lit(strings.ToLower(targetKey))
	if _, err := r.Exec(ctx, fmt.Sprintf("DELETE FROM _scoot.load_state WHERE project = %s AND target = %s", lit(project), target)); err != nil || kind == "" {
		return err
	}
	document, err := json.Marshal(w)
	if err != nil {
		return err
	}
	_, err = r.Exec(ctx, fmt.Sprintf(`INSERT INTO _scoot.load_state (project, target, kind, format, document, pipeline, run_id, written_at)
VALUES (%s, %s, %s, %d, %s, %s, %s, SYSUTCDATETIME())`,
		lit(project), target, lit(kind), watermarkFormat, lit(string(document)), lit(pipeline), lit(runID)))
	return err
}
