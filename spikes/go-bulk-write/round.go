// Prototype for issue #185: what a time finer than the column holds lands as.
// Many timestamps and times around every rounding tie, loaded by the encoder
// and by the extension into each date and time type, and the cells that
// differ counted and shown.
package main

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

func roundProbe(ctx context.Context, duck, ms *sql.DB, host, port, user, password, database string) {
	_, err := duck.Exec("SET TimeZone = 'UTC'")
	check(err)
	// Microseconds of a second: every tie and its neighbours at each scale,
	// thirds (datetime's three-hundredths), and some scattered ones.
	fracs := []int{0, 1, 4, 5, 6, 14, 15, 16, 49, 50, 51, 149, 150, 151, 499, 500, 501, 1499, 1500, 1501, 1666, 1667, 2499, 2500, 3333, 3334, 4999, 5000, 5001, 8333, 8334,
		14999, 15000, 15001, 49999, 50000, 50001, 149999, 150000, 150001, 249999, 250000, 499499, 499500, 499999, 500000, 500001, 949999, 950000, 994999, 995000,
		998333, 998334, 998499, 998500, 999499, 999500, 999949, 999950, 999994, 999995, 999999, 123456, 654321, 271828, 314159, 707106, 577215}
	fr := make([]string, len(fracs))
	for i, f := range fracs {
		fr[i] = fmt.Sprint(f)
	}
	frac := "(SELECT unnest([" + strings.Join(fr, ", ") + "]) AS f)"
	// Seconds chosen so the second of the minute takes 0, 29, 30 and 59 and others.
	stamps := func(from string, step, n int) string {
		return fmt.Sprintf(`SELECT CAST(row_number() OVER (ORDER BY k, s, f) AS INTEGER) AS id, TIMESTAMP '%s' + to_seconds(k * %d + s) + to_microseconds(f) AS v
FROM range(%d) t(k), (SELECT unnest([0, 29, 30, 59, 86399]) AS s), %s`, from, step, n, frac)
	}
	type probe struct{ col, stage string }
	var probes []probe
	for n := 0; n <= 6; n++ {
		// 0001 to 9998: 180 days of 20,261 days and a bit.
		probes = append(probes, probe{fmt.Sprintf("datetime2(%d)", n), stamps("0001-01-01 00:00:00", 20261*86400+3661, 180)})
	}
	probes = append(probes,
		probe{"datetime", stamps("1753-01-01 00:00:00", 16700*86400+3661, 180)},
		probe{"smalldatetime", stamps("1900-01-01 00:00:00", 363*86400+3661, 180)},
		probe{"datetimeoffset(6)", "SELECT id, CAST(v AS TIMESTAMPTZ) AS v FROM (" + stamps("0001-01-01 00:00:00", 20261*86400+3661, 180) + ")"})
	for n := 0; n <= 7; n++ {
		probes = append(probes, probe{fmt.Sprintf("time(%d)", n), fmt.Sprintf(`SELECT CAST(row_number() OVER (ORDER BY k, f) AS INTEGER) AS id, TIME '00:00:00' + to_seconds(k) + to_microseconds(f) AS v
FROM (SELECT unnest([0, 1, 29, 30, 59, 3599, 3600, 43199, 43200, 45296, 86340, 86369, 86370, 86398, 86399]) AS k), %s`, frac)})
	}
	exec(ms, "IF SCHEMA_ID('scoot_spike') IS NULL EXEC('CREATE SCHEMA scoot_spike')")
	for i, p := range probes {
		for _, path := range []string{"enc", "ext"} {
			exec(ms, fmt.Sprintf("DROP TABLE IF EXISTS scoot_spike.r%d_%s", i, path))
			exec(ms, fmt.Sprintf("CREATE TABLE scoot_spike.r%d_%s (id int NOT NULL, v %s NULL)", i, path, p.col))
		}
		_, err := duck.Exec(fmt.Sprintf("CREATE TABLE rp%d AS %s", i, p.stage))
		check(err)
	}
	for _, s := range []string{
		"LOAD mssql", "SET GLOBAL mssql_insert_bcp_threshold = 1",
		fmt.Sprintf("CREATE OR REPLACE SECRET ms (TYPE mssql, host '%s', port %s, database '%s', user '%s', password '%s', trust_server_certificate true)", host, port, database, user, strings.ReplaceAll(password, "'", "''")),
		"ATTACH '' AS ms (TYPE mssql, SECRET ms)",
	} {
		_, err := duck.Exec(s)
		check(err)
	}
	fmt.Println("| target column | values | landed by the encoder | by the extension | cells that differ |")
	fmt.Println("|---|---|---|---|---|")
	var shown []string
	for i, p := range probes {
		var staged int
		check(duck.QueryRow(fmt.Sprintf("SELECT count(*) FROM rp%d", i)).Scan(&staged))
		table = fmt.Sprintf("scoot_spike.r%d_enc", i)
		encErr := loadEnc(ctx, duck, ms, []string{"id", "v"}, fmt.Sprintf("SELECT id, v FROM rp%d", i), true, true)
		_, extErr := duck.Exec(fmt.Sprintf("INSERT INTO ms.scoot_spike.r%d_ext (id, v) SELECT id, v FROM rp%d", i, i))
		var encN, extN, differ int
		check(ms.QueryRow(fmt.Sprintf("SELECT COUNT(*) FROM scoot_spike.r%d_enc", i)).Scan(&encN))
		check(ms.QueryRow(fmt.Sprintf("SELECT COUNT(*) FROM scoot_spike.r%d_ext", i)).Scan(&extN))
		check(ms.QueryRow(fmt.Sprintf("SELECT COUNT(*) FROM scoot_spike.r%d_enc e FULL JOIN scoot_spike.r%d_ext x ON x.id = e.id WHERE e.v <> x.v OR e.id IS NULL OR x.id IS NULL", i, i)).Scan(&differ))
		note := ""
		if encErr != nil {
			note += " encoder: " + errText(encErr)
		}
		if extErr != nil {
			note += " extension: " + errText(extErr)
		}
		fmt.Printf("| `%s` | %d | %d | %d | %d |%s\n", p.col, staged, encN, extN, differ, note)
		if differ > 0 && encN == extN {
			rows, err := ms.Query(fmt.Sprintf("SELECT TOP 80 e.id, CONVERT(varchar(40), e.v, 121), CONVERT(varchar(40), x.v, 121) FROM scoot_spike.r%d_enc e JOIN scoot_spike.r%d_ext x ON x.id = e.id WHERE e.v <> x.v AND (e.id <= 68 OR e.id BETWEEN 35*340+1 AND 35*340+68) ORDER BY e.id", i, i))
			check(err)
			for rows.Next() {
				var id int
				var e, x, sent string
				check(rows.Scan(&id, &e, &x))
				check(duck.QueryRow(fmt.Sprintf("SELECT CAST(v AS VARCHAR) FROM rp%d WHERE id = %d", i, id)).Scan(&sent))
				shown = append(shown, fmt.Sprintf("| `%s` | `%s` | `%s` | `%s` |", p.col, sent, e, x))
			}
			rows.Close()
		}
		exec(ms, fmt.Sprintf("DROP TABLE IF EXISTS scoot_spike.r%d_enc", i))
		exec(ms, fmt.Sprintf("DROP TABLE IF EXISTS scoot_spike.r%d_ext", i))
	}
	if len(shown) > 0 {
		fmt.Println("\n| target column | sent | encoder | extension |\n|---|---|---|---|")
		fmt.Println(strings.Join(shown, "\n"))
	}
}

// roundDump loads every microsecond of one second through the extension into
// datetime2(n) and prints where the landed value steps, when that is not at a
// plain half-up tie.
func roundDump(duck, ms *sql.DB, host, port, user, password, database string) {
	bases := []string{"0001-01-01 00:00:00", "1942-07-21 11:35:35", "1969-12-31 23:59:59", "1970-01-01 00:00:00", "1998-01-07 12:36:36"}
	exec(ms, "IF SCHEMA_ID('scoot_spike') IS NULL EXEC('CREATE SCHEMA scoot_spike')")
	for n := 0; n <= 5; n++ {
		exec(ms, fmt.Sprintf("DROP TABLE IF EXISTS scoot_spike.rd%d", n))
		exec(ms, fmt.Sprintf("CREATE TABLE scoot_spike.rd%d (b int NOT NULL, f int NOT NULL, v datetime2(%d) NULL)", n, n))
	}
	for _, s := range []string{
		"LOAD mssql", "SET GLOBAL mssql_insert_bcp_threshold = 1",
		fmt.Sprintf("CREATE OR REPLACE SECRET ms (TYPE mssql, host '%s', port %s, database '%s', user '%s', password '%s', trust_server_certificate true)", host, port, database, user, strings.ReplaceAll(password, "'", "''")),
		"ATTACH '' AS ms (TYPE mssql, SECRET ms)",
	} {
		_, err := duck.Exec(s)
		check(err)
	}
	for n := 0; n <= 5; n++ {
		div := 1
		for s := n; s < 6; s++ {
			div *= 10
		}
		for b, base := range bases {
			_, err := duck.Exec(fmt.Sprintf("INSERT INTO ms.scoot_spike.rd%d (b, f, v) SELECT %d, CAST(f AS INTEGER), TIMESTAMP '%s' + to_microseconds(f) FROM range(1000000) t(f)", n, b, base))
			check(err)
			rows, err := ms.Query(fmt.Sprintf(`SELECT f, u FROM (SELECT f, u, LAG(u) OVER (ORDER BY f) AS p FROM (
SELECT f, DATEDIFF_BIG(microsecond, CAST('%s' AS datetime2(6)), v) AS u FROM scoot_spike.rd%d WHERE b = %d) a) c WHERE p IS NULL OR p <> u ORDER BY f`, base, n, b))
			check(err)
			steps, odd := 0, []string{}
			for rows.Next() {
				var f, u int64
				check(rows.Scan(&f, &u))
				steps++
				// Half up: the value steps to u at f = u - div/2.
				if f != 0 && f != u-int64(div/2) || f == 0 && u != 0 {
					if len(odd) < 12 {
						odd = append(odd, fmt.Sprintf("f=%d lands %d", f, u))
					}
				}
			}
			check(rows.Err())
			rows.Close()
			fmt.Printf("datetime2(%d) from %s: %d steps; not at a half-up tie: %v\n", n, base, steps, odd)
		}
		exec(ms, fmt.Sprintf("DROP TABLE IF EXISTS scoot_spike.rd%d", n))
	}
}
