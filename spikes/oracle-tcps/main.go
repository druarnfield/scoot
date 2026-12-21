// Command tcpsprobe is a throwaway probe for ticket 202 (map 152): does TCPS
// work through the go-ora copy, under each encryption setting ADR 0017
// offers, and what does each refusal say? It makes one connection with the
// options given as key=value arguments, says at which step a failure came
// and with what text and Go types, and on success says what the session is
// (tcp or tcps, the network banners), sets scoot's guards and reads one small
// table through the raw sink, printing a hash of every byte the server sent.
//
//	tcpsprobe -port 11532 SSL=true "SSL VERIFY=false"
//	tcpsprobe -port 11531 -setup      (creates the table, over plain TCP)
package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	go_ora "github.com/sijms/go-ora/v3"
)

type hashSink struct {
	h          [32]byte
	sum        interface{ Write([]byte) (int, error) }
	rows, vals int64
	last       [][]byte
}

func (k *hashSink) RawValue(col int, b []byte) error {
	for len(k.last) <= col {
		k.last = append(k.last, nil)
	}
	k.last[col] = append(k.last[col][:0], b...)
	return k.put(col, b)
}
func (k *hashSink) RawRepeat(col int) error { return k.put(col, k.last[col]) }
func (k *hashSink) put(col int, b []byte) error {
	k.sum.Write([]byte{byte(col), byte(len(b)), byte(len(b) >> 8)})
	k.sum.Write(b)
	k.vals++
	return nil
}
func (k *hashSink) RawRowEnd() error { k.rows++; return nil }

func chain(err error) string {
	var parts []string
	for e := err; e != nil; e = errors.Unwrap(e) {
		parts = append(parts, fmt.Sprintf("%T", e))
	}
	return strings.Join(parts, " -> ")
}

func fail(step string, start time.Time, err error) {
	fmt.Printf("RESULT: REFUSED at %s after %s\n", step, time.Since(start).Round(time.Millisecond))
	fmt.Printf("  error text: %s\n", err)
	fmt.Printf("  error types: %s\n", chain(err))
	os.Exit(1)
}

func main() {
	host := flag.String("host", "localhost", "host as written in the source")
	port := flag.Int("port", 11531, "port")
	service := flag.String("service", "XEPDB1", "service name")
	setup := flag.Bool("setup", false, "create the probe table and stop")
	flag.Parse()
	password := os.Getenv("SCOOT_TEST_DB_PASSWORD")
	if password == "" {
		password = "Scoot-test-0nly"
	}
	// The guards scoot sets on every Oracle connection (the hand-off and
	// go-ora fork tickets), then whatever this run adds.
	opts := map[string]string{"SERVER LOCATION": "UTC", "FAST LOGIN": "FALSE", "PREFETCH_ROWS": "1000"}
	var shown []string
	for _, a := range flag.Args() {
		k, v, _ := strings.Cut(a, "=")
		opts[k] = v
		shown = append(shown, a)
	}
	sort.Strings(shown)
	fmt.Printf("host %s port %d options %v SSL_CERT_FILE=%q\n", *host, *port, shown, os.Getenv("SSL_CERT_FILE"))

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	start := time.Now()
	db, err := sql.Open("oracle", go_ora.BuildUrl(*host, *port, *service, "system", password, opts))
	if err != nil {
		fail("open (options parsed)", start, err)
	}
	defer db.Close()
	conn, err := db.Conn(ctx)
	if err != nil {
		fail("connect", start, err)
	}
	defer conn.Close()
	connected := time.Since(start).Round(time.Millisecond)
	var one int
	if err := conn.QueryRowContext(ctx, "SELECT 1 FROM DUAL").Scan(&one); err != nil {
		fail("first statement", start, err)
	}
	fmt.Printf("RESULT: CONNECTED after %s\n", connected)

	if *setup {
		conn.ExecContext(ctx, "DROP TABLE TCPS_PROBE PURGE")
		for _, q := range []string{
			`CREATE TABLE TCPS_PROBE (ID NUMBER(10) NOT NULL, N NUMBER(18,4), S VARCHAR2(60), D DATE, T TIMESTAMP(6), Z TIMESTAMP(6) WITH TIME ZONE, R RAW(16))`,
			`INSERT INTO TCPS_PROBE SELECT LEVEL, LEVEL * 1.2345, CASE WHEN MOD(LEVEL, 7) = 0 THEN NULL ELSE RPAD('row ' || LEVEL || ' é€', 40, 'x') END,
			   DATE '1999-12-31' + LEVEL, TIMESTAMP '2024-02-29 23:59:59.123456' + NUMTODSINTERVAL(LEVEL, 'MINUTE'),
			   FROM_TZ(TIMESTAMP '2024-06-30 12:00:00.5', '+10:00') + NUMTODSINTERVAL(LEVEL, 'HOUR'), HEXTORAW(LPAD(TO_CHAR(LEVEL, 'FMXXXXXXXX'), 32, '0'))
			   FROM DUAL CONNECT BY LEVEL <= 5000`,
			`COMMIT`,
		} {
			if _, err := conn.ExecContext(ctx, q); err != nil {
				fail("setup", start, err)
			}
		}
		fmt.Println("  table TCPS_PROBE created, 5000 rows")
		return
	}

	var s string
	if err := conn.QueryRowContext(ctx, "SELECT SYS_CONTEXT('USERENV', 'NETWORK_PROTOCOL') FROM DUAL").Scan(&s); err != nil {
		fail("session protocol", start, err)
	}
	fmt.Printf("  session protocol: %s\n", s)
	rows, err := conn.QueryContext(ctx, "SELECT NETWORK_SERVICE_BANNER FROM V$SESSION_CONNECT_INFO WHERE SID = SYS_CONTEXT('USERENV', 'SID')")
	if err != nil {
		fail("banners", start, err)
	}
	native := []string{}
	for rows.Next() {
		var b sql.NullString
		rows.Scan(&b)
		// A banner naming an algorithm means the service is on for the session.
		if strings.Contains(b.String, "service adapter") {
			native = append(native, strings.SplitN(b.String, " for ", 2)[0])
		}
	}
	rows.Close()
	if len(native) == 0 {
		fmt.Println("  native encryption and integrity: off")
	} else {
		fmt.Printf("  native services on: %s\n", strings.Join(native, "; "))
	}

	// The guards: the session time zone, then a date and timestamps read by
	// the driver's own decoding and through the raw sink.
	if _, err := conn.ExecContext(ctx, "ALTER SESSION SET TIME_ZONE = '+00:00'"); err != nil {
		fail("guard: session time zone", start, err)
	}
	if err := conn.QueryRowContext(ctx, "SELECT SESSIONTIMEZONE FROM DUAL").Scan(&s); err != nil {
		fail("guard: read session time zone", start, err)
	}
	fmt.Printf("  session time zone after the guard: %s\n", s)
	var d, t, z time.Time
	if err := conn.QueryRowContext(ctx, "SELECT D, T, SYS_EXTRACT_UTC(Z) FROM TCPS_PROBE WHERE ID = 60").Scan(&d, &t, &z); err != nil {
		fail("guard: driver read of dates", start, err)
	}
	fmt.Printf("  driver's own read of row 60: D=%s T=%s Z(utc)=%s\n", d.Format(time.RFC3339Nano), t.Format(time.RFC3339Nano), z.Format(time.RFC3339Nano))

	sum := sha256.New()
	sink := &hashSink{sum: sum}
	err = conn.Raw(func(dc any) error {
		oc, ok := dc.(*go_ora.Connection)
		if !ok {
			return errors.New("not a go-ora connection")
		}
		oc.SetRawSink(sink)
		defer oc.SetRawSink(nil)
		r, err := oc.QueryContext(ctx, "SELECT ID, N, S, D, T, SYS_EXTRACT_UTC(Z), R FROM TCPS_PROBE ORDER BY ID", nil)
		if err != nil {
			return err
		}
		defer r.Close()
		return r.(*go_ora.DataSet).DrainRaw()
	})
	if err != nil {
		fail("raw sink read", start, err)
	}
	fmt.Printf("  raw sink read: %d rows, %d values, sha256 %x\n", sink.rows, sink.vals, sum.Sum(nil)[:8])
}
