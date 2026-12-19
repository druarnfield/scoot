// PROTOTYPE, throwaway, for issue #113: the named-instance lookup on port 2382.
package main

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

var (
	mode       = flag.String("mode", "query", "query: login at -addr and run the statement; lookup: ask -addr for instances and stop; resolve: lookup at -addr, then login at the port it gave and run the statement; relay: listen on -listen, forward to -addr, print both directions")
	instance   = flag.String("instance", "", "instance name; in lookup mode an empty name sends no restriction")
	lookupAuth = flag.String("lookupauth", "none", "none: send Discover in the clear with no login; ntlm: login first, then send it sealed")
	listen     = flag.String("listen", "", "relay mode: address to listen on")
	relayFor   = flag.Duration("relayfor", 60*time.Second, "relay mode: exit after this long")
)

type instRow struct{ name, port, state, raw string }

var rowRe = regexp.MustCompile(`(?s)<row>(.*?)</row>`)

func field(row, name string) string {
	m := regexp.MustCompile(`<` + name + `>([^<]*)</` + name + `>`).FindStringSubmatch(row)
	if m == nil {
		return "(absent)"
	}
	return m[1]
}

func discoverEnvelope() string {
	restr := ""
	if *instance != "" {
		restr = `<INSTANCE_NAME>` + *instance + `</INSTANCE_NAME>`
	}
	return `<Envelope xmlns="http://schemas.xmlsoap.org/soap/envelope/"><Body><Discover xmlns="urn:schemas-microsoft-com:xml-analysis">` +
		`<RequestType>DISCOVER_INSTANCES</RequestType><Restrictions><RestrictionList>` + restr +
		`</RestrictionList></Restrictions><Properties><PropertyList/></Properties></Discover></Body></Envelope>`
}

// lookup returns the rows of DISCOVER_INSTANCES and a word for how it ended:
// "ok", "refused" (nothing listening), "closed" (no usable reply), "fault".
func lookup(address string) ([]instRow, string) {
	first = true
	logf("lookup: addr=%s instance=%q auth=%s bom=%v", address, *instance, *lookupAuth, *bom)
	conn, err := net.DialTimeout("tcp", address, 10*time.Second)
	if err != nil {
		logf("lookup: dial failed: %v", err)
		return nil, "refused"
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(20 * time.Second))
	var seen bytes.Buffer // every byte the server sent, in case it is not DIME
	r := bufio.NewReaderSize(io.TeeReader(conn, &seen), 1<<20)

	var body []byte
	if *lookupAuth == "ntlm" {
		send, recv := login(conn, r)
		exchange(conn, r, send, recv, discoverEnvelope(), "discover")
		body = lastHead
	} else {
		var payload []byte
		if *bom {
			payload = []byte{0xEF, 0xBB, 0xBF}
		}
		payload = append(payload, discoverEnvelope()...)
		o := options()
		logf("lookup: send Discover in the clear, no login, options=%x, %d bytes", o, len(payload))
		sent := time.Now()
		if _, err := conn.Write(encodeRecord(o, payload)); err != nil {
			logf("lookup: write: %v", err)
			return nil, "closed"
		}
		for {
			rec, err := readRecord(r)
			if err != nil {
				logf("lookup: %v after %v; the server sent %d bytes in all:\n%s", err, time.Since(sent).Round(time.Millisecond), seen.Len(), hex.Dump([]byte(clip(seen.Bytes(), 1024))))
				return nil, "closed"
			}
			logf("lookup: recv record %s", rec)
			body = append(body, rec.data...)
			if rec.me {
				break
			}
		}
		logf("lookup: reply complete after %v, %d bytes, BOM=%v, then the server %s", time.Since(sent).Round(time.Millisecond), len(body), bytes.HasPrefix(body, []byte{0xEF, 0xBB, 0xBF}), afterReply(conn, r))
		fmt.Printf("----- lookup reply -----\n%s\n-----\n", body)
	}
	if faultRe.Match(body) {
		return nil, "fault"
	}
	var rows []instRow
	for _, m := range rowRe.FindAllStringSubmatch(string(body), -1) {
		rows = append(rows, instRow{field(m[1], "INSTANCE_NAME"), field(m[1], "INSTANCE_PORT_NUMBER"), field(m[1], "INSTANCE_STATE"), m[1]})
	}
	for _, row := range rows {
		logf("lookup: row name=%q port=%s state=%s", row.name, row.port, row.state)
	}
	return rows, "ok"
}

// afterReply says whether the server hangs up once it has answered.
func afterReply(conn net.Conn, r *bufio.Reader) string {
	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, err := r.Peek(1)
	switch {
	case err == nil:
		return "sent more bytes"
	case os.IsTimeout(err):
		return "kept the connection open (2 s)"
	default:
		return "closed the connection (" + err.Error() + ")"
	}
}

func find(rows []instRow) *instRow {
	for i := range rows {
		if strings.EqualFold(rows[i].name, *instance) {
			return &rows[i]
		}
	}
	return nil
}

func lookupMode() {
	rows, how := lookup(*addr)
	if how != "ok" {
		logf("LOOKUP VERDICT: %s", how)
		os.Exit(2)
	}
	if *instance == "" {
		logf("LOOKUP VERDICT: ok, %d rows, no restriction sent", len(rows))
		return
	}
	if row := find(rows); row != nil {
		logf("LOOKUP VERDICT: found %q on port %s, state %s (%d rows came back)", row.name, row.port, row.state, len(rows))
		return
	}
	logf("LOOKUP VERDICT: no row for %q (%d rows came back)", *instance, len(rows))
	os.Exit(3)
}

// resolveMode turns host:2382 plus an instance name into host:port and lets main carry on.
func resolveMode() {
	host, _, err := net.SplitHostPort(*addr)
	if err != nil {
		die("bad -addr: %v", err)
	}
	rows, how := lookup(*addr)
	row := find(rows)
	if how != "ok" || row == nil {
		die("could not resolve %s\\%s: lookup ended %q with %d rows", host, *instance, how, len(rows))
	}
	*addr = net.JoinHostPort(host, row.port)
	first = true
	logf("RESOLVED %s\\%s to %s after %v", host, *instance, *addr, time.Since(start).Round(time.Millisecond))
}

// relay shows what a Windows client says to the Browser: it forwards -listen to -addr and prints both directions.
func relay() {
	ln, err := net.Listen("tcp", *listen)
	if err != nil {
		die("relay: listen %s: %v", *listen, err)
	}
	logf("relay: listening on %s, forwarding to %s for %v", *listen, *addr, *relayFor)
	go func() { time.Sleep(*relayFor); logf("relay: done"); os.Exit(0) }()
	var mu sync.Mutex
	for n := 0; ; n++ {
		c, err := ln.Accept()
		if err != nil {
			die("relay: accept: %v", err)
		}
		up, err := net.Dial("tcp", *addr)
		if err != nil {
			logf("relay: conn %d: upstream dial: %v", n, err)
			c.Close()
			continue
		}
		logf("relay: conn %d from %s", n, c.RemoteAddr())
		pipe := func(dst, src net.Conn, label string) {
			buf := make([]byte, 1<<16)
			shown := 0
			for {
				k, err := src.Read(buf)
				if k > 0 {
					mu.Lock()
					logf("relay: conn %d %s %d bytes", n, label, k)
					if shown < 16384 {
						fmt.Print(hex.Dump(buf[:min(k, 4096)]))
						shown += k
					}
					mu.Unlock()
					dst.Write(buf[:k])
				}
				if err != nil {
					logf("relay: conn %d %s ended: %v", n, label, err)
					dst.Close()
					return
				}
			}
		}
		go pipe(up, c, "client->browser")
		go pipe(c, up, "browser->client")
	}
}
