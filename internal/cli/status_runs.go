package cli

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/numtext"
)

// statusList is the flags of status that ask for a list instead of the
// pipelines, and how long it may be.
type statusList struct {
	runs bool
	// limit is --limit as typed; empty when it was not given, because the
	// flag refuses an empty value.
	limit string
}

// add adds the list's flags to a command's flags.
func (l *statusList) add(f flags) flags {
	f["--runs"] = &l.runs
	f["--limit"] = &l.limit
	return f
}

// check refuses the flags that do not go together, and returns the limit:
// zero when none was given, which leaves it to the engine.
func (l *statusList) check(runID string, selectors, excludes []string) (int, error) {
	if l.runs {
		for _, other := range []struct {
			flag  string
			given bool
		}{{"--run", runID != ""}, {"--select", len(selectors) > 0}, {"--exclude", len(excludes) > 0}} {
			if other.given {
				return 0, usageError(fmt.Sprintf("%s does not go with --runs, which lists the project's recent runs", other.flag))
			}
		}
	}
	if l.limit == "" {
		return 0, nil
	}
	if !l.runs {
		return 0, usageError("--limit goes only with --runs")
	}
	limit, err := strconv.Atoi(l.limit)
	if err != nil || limit < 1 {
		return 0, usageError(fmt.Sprintf("--limit takes a whole number from 1, found %q", l.limit))
	}
	return limit, nil
}

// statusRunsText is the text form of a Status result that lists the recent
// runs: the header, then one row per run, newest first. Times are UTC. A run
// key is quoted, so that one with spaces or line breaks stays one cell.
func statusRunsText(result engine.StatusResult) string {
	var b strings.Builder
	b.WriteString(statusHeader(result, numtext.Count(len(result.Runs), "run")))
	if len(result.Runs) == 0 {
		if result.StateSchemaExists {
			b.WriteString("No run of this project is recorded in this environment.\n")
		}
		return b.String()
	}
	b.WriteString("\n")
	rows := [][]string{{"RUN", "OUTCOME", "RUN KEY", "STARTED (UTC)", "DURATION"}}
	for _, run := range result.Runs {
		row := []string{run.RunID, string(run.Outcome), "-", clock(&run.StartedAt), "-"}
		if run.RunKey != nil {
			row[2] = strconv.Quote(*run.RunKey)
		}
		if run.DurationMS != nil {
			row[4] = elapsed(*run.DurationMS)
		}
		rows = append(rows, row)
	}
	for _, line := range columns(rows) {
		b.WriteString(line)
	}
	return b.String()
}
