package encoder_test

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/druarnfield/scoot/internal/testdb"
)

// TO DELETE with the mssql extension (the SQL Server load cutover, #224):
// the rounding probe of the prototype for issue #185 (spikes/go-bulk-write/
// round.go on branch prototype/encoder-type-round-trip), for as long as
// there is an extension to ask. Timestamps and times around every rounding
// tie are loaded by the encoder and by the extension into each date and
// time type, and no cell may differ. The ties themselves stay held, by
// value, in TestATimeFinerThanItsColumnIsRoundedAsTheExtensionRoundsIt.
func TestTheEncoderRoundsEveryTieAsTheExtensionDoes(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	ctx := context.Background()
	db, srv := extensionServer(t)
	tg := target2019(f)

	// Microseconds of a second: every tie and its neighbours at each scale,
	// thirds (datetime's three-hundredths), and some scattered ones.
	fractions := []int{0, 1, 4, 5, 6, 14, 15, 16, 49, 50, 51, 149, 150, 151, 499, 500, 501, 1499, 1500, 1501, 1666, 1667, 2499, 2500, 3333, 3334, 4999, 5000, 5001, 8333, 8334,
		14999, 15000, 15001, 49999, 50000, 50001, 149999, 150000, 150001, 249999, 250000, 499499, 499500, 499999, 500000, 500001, 949999, 950000, 994999, 995000,
		998333, 998334, 998499, 998500, 999499, 999500, 999949, 999950, 999994, 999995, 999999, 123456, 654321, 271828, 314159, 707106, 577215}
	list := make([]string, len(fractions))
	for i, fraction := range fractions {
		list[i] = fmt.Sprint(fraction)
	}
	fraction := "(SELECT unnest([" + strings.Join(list, ", ") + "]) AS f)"
	// 180 days across the type's range, and in each the seconds 0, 29, 30
	// and 59 of a minute and the last of the day.
	stamps := func(from string, step int) string {
		return fmt.Sprintf(`SELECT CAST(row_number() OVER (ORDER BY k, s, f) AS INTEGER) AS id, TIMESTAMP '%s' + to_seconds(k * %d + s) + to_microseconds(f) AS v
FROM range(180) t(k), (SELECT unnest([0, 29, 30, 59, 86399]) AS s), %s`, from, step, fraction)
	}
	type probe struct{ column, values string }
	var probes []probe
	for n := 0; n <= 6; n++ {
		probes = append(probes, probe{fmt.Sprintf("datetime2(%d)", n), stamps("0001-01-01 00:00:00", 20261*86400+3661)})
	}
	probes = append(probes,
		probe{"datetime", stamps("1753-01-01 00:00:00", 16700*86400+3661)},
		probe{"smalldatetime", stamps("1900-01-01 00:00:00", 363*86400+3661)},
		probe{"datetimeoffset(6)", "SELECT id, CAST(v AS TIMESTAMPTZ) AS v FROM (" + stamps("0001-01-01 00:00:00", 20261*86400+3661) + ")"})
	for n := 0; n <= 7; n++ {
		probes = append(probes, probe{fmt.Sprintf("time(%d)", n), fmt.Sprintf(`SELECT CAST(row_number() OVER (ORDER BY k, f) AS INTEGER) AS id, TIME '00:00:00' + to_seconds(k) + to_microseconds(f) AS v
FROM (SELECT unnest([0, 1, 29, 30, 59, 3599, 3600, 43199, 43200, 45296, 86340, 86369, 86370, 86398, 86399]) AS k), %s`, fraction)})
	}
	for i, p := range probes {
		for _, path := range []string{"encoder", "extension"} {
			tg.exec(fmt.Sprintf("CREATE TABLE %s (id int NOT NULL, v %s NULL)", tg.table(fmt.Sprintf("probe_%d_%s", i, path)), p.column))
		}
		if _, err := db.ExecContext(ctx, fmt.Sprintf("CREATE TABLE probe_%d AS %s", i, p.values)); err != nil {
			t.Fatalf("%s: %v", p.column, err)
		}
	}
	if err := srv.InvalidateCache(ctx); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i, p := range probes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var staged int64
			if err := db.QueryRowContext(ctx, fmt.Sprintf("SELECT count(*) FROM probe_%d", i)).Scan(&staged); err != nil {
				t.Errorf("%s: %v", p.column, err)
				return
			}
			query := fmt.Sprintf("SELECT id, v FROM probe_%d", i)
			byEncoder, byExtension := fmt.Sprintf("probe_%d_encoder", i), fmt.Sprintf("probe_%d_extension", i)
			if err := tg.copyRows(db.DB, tg.table(byEncoder), []string{"id", "v"}, query); err != nil {
				t.Errorf("%s: the encoder: %v", p.column, err)
				return
			}
			if n, err := srv.BulkInsert(ctx, testdb.Database(), f.Schema, byExtension, []string{"id", "v"}, query, staged); err != nil || n != staged {
				t.Errorf("%s: the extension wrote %d of %d rows: %v", p.column, n, staged, err)
				return
			}
			rows := tg.query(fmt.Sprintf(`SELECT COUNT(*), COUNT(CASE WHEN e.v <> x.v OR e.id IS NULL OR x.id IS NULL THEN 1 END) FROM %s e FULL JOIN %s x ON x.id = e.id`,
				tg.table(byEncoder), tg.table(byExtension)))
			if cells, differ := rows[0][0].(int64), rows[0][1].(int64); cells != staged || differ != 0 {
				t.Errorf("%s: of %d values, %d cells were compared and %d differ", p.column, staged, cells, differ)
			}
		}()
	}
	wg.Wait()
}
