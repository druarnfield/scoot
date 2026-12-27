package local_test

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/sqltext"
)

// space is what a run took of the target's database, in bytes: how large the
// key table was, what filling it wrote to the log, and what the whole run did.
type space struct{ keyTable, fillLog, runLog int64 }

// sample is one look at the target's database during a run: when, as the
// server tells the time, how large the key table was, and all that was written
// to the log since the database came online.
type sample struct{ at, keyTable, log int64 }

// watch looks at the target's database a few times a second until the function
// returned is called, which gives what was seen. Nothing but scoot writes to
// it meanwhile. A look that would wait for a lock is left out.
func (b *bench) watch(req engine.RunRequest) (seen func() []sample) {
	b.t.Helper()
	files, err := filepath.Glob(filepath.Join(req.ProjectDir, "pipelines", "*.yaml"))
	if err != nil || len(files) != 1 {
		b.t.Fatalf("the project's pipelines are %v: %v", files, err)
	}
	name := strings.TrimSuffix(filepath.Base(files[0]), ".yaml")
	look := fmt.Sprintf(`SET LOCK_TIMEOUT 0; SELECT DATEDIFF_BIG(microsecond, '2026-01-01', SYSUTCDATETIME()),
	ISNULL((SELECT SUM(used_page_count) * 8192 FROM sys.dm_db_partition_stats WHERE object_id = OBJECT_ID(%s)), 0),
	(SELECT SUM(num_of_bytes_written) FROM sys.dm_io_virtual_file_stats(DB_ID(), NULL) AS s JOIN sys.database_files AS f ON f.file_id = s.file_id WHERE f.type_desc = N'LOG')`,
		sqltext.NString(definition.KeyTable(definition.Table{Database: b.dst.Database(), Schema: "dbo", Name: name}).Quoted()))
	var samples []sample
	once := func(ctx context.Context) {
		if rows, err := b.dst.Query(ctx, look); err == nil && len(rows) == 1 {
			samples = append(samples, sample{mssql.Int(rows[0][0]), mssql.Int(rows[0][1]), mssql.Int(rows[0][2])})
		}
	}
	once(context.Background())
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		for ctx.Err() == nil {
			once(ctx)
			select {
			case <-ctx.Done():
			case <-time.After(100 * time.Millisecond):
			}
		}
	}()
	return func() []sample {
		cancel()
		<-done
		once(context.Background())
		return samples
	}
}

// spaceOf is what the samples say of a run. Nothing is written to the log from
// the end of the key table's fill to the load, so the last look before the
// rows the source no longer has are counted has all that the fill wrote.
func spaceOf(samples []sample, of turn) space {
	if len(samples) == 0 {
		return space{}
	}
	s := space{runLog: samples[len(samples)-1].log - samples[0].log}
	filling, swept := of.began["key fill"]
	compared := of.began["rows not at source"]
	if !swept || compared == 0 {
		return s
	}
	before, after := samples[0].log, samples[0].log
	for _, one := range samples {
		s.keyTable = max(s.keyTable, one.keyTable)
		if one.at <= filling {
			before = one.log
		}
		if one.at <= compared {
			after = one.log
		}
	}
	s.fillLog = after - before
	return s
}

// spreadMB is the middle one of some sizes in MB, and the least and the most.
func spreadMB(sizes []int64) string {
	sizes = slices.Sorted(slices.Values(sizes))
	mb := func(n int64) string { return fmt.Sprintf("%.1f", float64(n)/(1<<20)) }
	return fmt.Sprintf("%s (%s to %s)", mb(sizes[len(sizes)/2]), mb(sizes[0]), mb(sizes[len(sizes)-1]))
}

// The log that a key table's fill wrote is told from what was written before
// it and after the comparison.
func TestTheSpaceOfARunIsReadFromLooksAtItsDatabase(t *testing.T) {
	t.Parallel()
	of := turn{began: map[string]int64{"key fill": 100, "rows not at source": 200}}
	looks := []sample{{at: 10, log: 5}, {at: 90, log: 7}, {at: 120, log: 30, keyTable: 40}, {at: 180, log: 57, keyTable: 80}, {at: 210, log: 57, keyTable: 80}, {at: 300, log: 90}}
	if got, want := spaceOf(looks, of), (space{keyTable: 80, fillLog: 50, runLog: 85}); got != want {
		t.Errorf("a sweep took %+v, want %+v", got, want)
	}
	if got, want := spaceOf(looks, turn{}), (space{runLog: 85}); got != want {
		t.Errorf("a run with no sweep took %+v, want %+v", got, want)
	}
}
