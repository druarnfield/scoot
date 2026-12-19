// PROTOTYPE, throwaway. What does SSAS send when something fails: a stale session, an unknown
// database, a refused statement, a cancel from outside, a refused login, an unknown instance?
// Each -case logs in over the TCP binding, provokes one failure, prints the whole unsealed
// reply, says whether the socket stayed open and whether a following statement works.
// Everything printed goes through scrub(), which blanks the host, account and password.
package main

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Azure/go-ntlmssp"
)

var (
	addr    = flag.String("addr", "", "host:port")
	user    = flag.String("user", os.Getenv("SSAS_USER"), `DOMAIN\user`)
	pass    = flag.String("pass", os.Getenv("SSAS_PASSWORD"), "password")
	catalog = flag.String("catalog", "awtab", "database")
	mode    = flag.String("mode", "tabular", "tabular or md: picks the cheap and long queries")
	which   = flag.String("case", "", "session, catalog, statement, cancel, cancelstream, refresh, login, lookup")
	instArg = flag.String("instance", "NOSUCHINSTANCE", "lookup: instance name")
	showN   = flag.Int("show", 4000, "bytes of head and of tail to print")
)

var start = time.Now()
var outMu sync.Mutex
var secrets []string

func scrub(s string) string {
	for _, v := range secrets {
		s = strings.ReplaceAll(s, v, "<scrubbed>")
	}
	return s
}

func logf(format string, a ...any) {
	outMu.Lock()
	defer outMu.Unlock()
	fmt.Print(scrub(fmt.Sprintf("[%7.3fs] "+format+"\n", append([]any{time.Since(start).Seconds()}, a...)...)))
}

func die(format string, a ...any) { logf("FATAL: "+format, a...); os.Exit(1) }

// ---- a connection ----

type Conn struct {
	name       string
	c          net.Conn
	r          *bufio.Reader
	send, recv *dir
	first      bool
	// onBytes, if set, is called once after the response has passed this many plaintext bytes.
	onBytesAt int
	onBytes   func()
}

func dial(name, address string) *Conn {
	c, err := net.DialTimeout("tcp", address, 10*time.Second)
	if err != nil {
		die("%s: dial: %v", name, err)
	}
	if h, _, err := net.SplitHostPort(c.LocalAddr().String()); err == nil {
		secrets = append(secrets, h)
	}
	return &Conn{name: name, c: c, r: bufio.NewReaderSize(c, 1<<20), first: true}
}

func (c *Conn) opts() []byte {
	o := []byte{0, 0, 0, 0}
	if !c.first {
		o[0] |= 1
	}
	c.first = false
	return o
}

func (c *Conn) readMessage() ([]byte, int, error) {
	var body []byte
	n := 0
	for {
		rec, err := readRecord(c.r)
		if err != nil {
			return body, n, err
		}
		n++
		body = append(body, rec.data...)
		if rec.me {
			return body, n, nil
		}
	}
}

// describeErr says exactly what kind of read error came back.
func describeErr(err error) string {
	var op *net.OpError
	return fmt.Sprintf("%v | errors.Is(io.EOF)=%v errors.Is(io.ErrUnexpectedEOF)=%v errors.Is(ECONNRESET)=%v errors.As(*net.OpError)=%v deadline=%v",
		err, errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, syscall.ECONNRESET), errors.As(err, &op), errors.Is(err, os.ErrDeadlineExceeded))
}

var tokenRe = regexp.MustCompile(`<(?:\w+:)?SspiHandshake\b[^>]*>([^<]*)<`)
var faultRe = regexp.MustCompile(`(?i)<(?:\w+:)?(Fault|Error|Exception|Warning)\b`)
var sessionRe = regexp.MustCompile(`SessionId="([^"]+)"`)

func (c *Conn) authMsg(token []byte, step string) (string, error) {
	env := `<Envelope xmlns="http://schemas.xmlsoap.org/soap/envelope/"><Body><Authenticate xmlns="http://schemas.microsoft.com/analysisservices/2003/ext"><SspiHandshake>` +
		base64.StdEncoding.EncodeToString(token) + `</SspiHandshake></Authenticate></Body></Envelope>`
	payload := append([]byte{0xEF, 0xBB, 0xBF}, env...)
	if _, err := c.c.Write(encodeRecord(c.opts(), payload)); err != nil {
		return "", fmt.Errorf("%s: write: %w", step, err)
	}
	c.c.SetReadDeadline(time.Now().Add(30 * time.Second))
	body, n, err := c.readMessage()
	c.c.SetReadDeadline(time.Time{})
	if err != nil {
		return string(body), fmt.Errorf("%s: read after %d records, %d bytes: %w", step, n, len(body), err)
	}
	return string(body), nil
}

func (c *Conn) login(u, p string) error {
	neg, err := ntlmssp.NewNegotiateMessageWithOptions(ntlmssp.NegotiateMessageOptions{RequestSealing: true})
	if err != nil {
		return err
	}
	resp, err := c.authMsg(neg, "NEGOTIATE->CHALLENGE")
	if err != nil {
		return err
	}
	m := tokenRe.FindStringSubmatch(resp)
	if m == nil {
		logf("%s: first reply has no token:\n%s", c.name, resp)
		return errors.New("no challenge")
	}
	chal, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(m[1]), ""))
	if err != nil {
		return err
	}
	var key []byte
	auth, err := ntlmssp.NewAuthenticateMessage(chal, u, p, &ntlmssp.AuthenticateMessageOptions{
		ExportedSessionKey: &key, RequireSealing: true, NegotiateMessage: neg})
	if err != nil {
		return err
	}
	resp, err = c.authMsg(auth, "AUTHENTICATE->reply")
	if err != nil {
		return err
	}
	if faultRe.MatchString(resp) {
		logf("%s: AUTHENTICATE reply is a fault:\n%s", c.name, resp)
		return errors.New("login fault")
	}
	c.send, c.recv = newDir(key, "client-to-server"), newDir(key, "server-to-client")
	logf("%s: login ok", c.name)
	return nil
}

func (c *Conn) sendSealed(env string) error {
	var msg []byte
	frame := func(p []byte) {
		ct, sig := c.send.seal(p)
		msg = binary.LittleEndian.AppendUint16(msg, uint16(len(ct)))
		msg = binary.LittleEndian.AppendUint16(msg, uint16(len(sig)))
		msg = append(append(msg, ct...), sig...)
	}
	frame([]byte{0xEF, 0xBB, 0xBF})
	for b := []byte(env); len(b) > 0; {
		n := min(len(b), 2888)
		frame(b[:n])
		b = b[n:]
	}
	_, err := c.c.Write(encodeRecord(c.opts(), msg))
	return err
}

type reply struct {
	total      int
	head, tail []byte
	rows       int
	err        error // a transport error: the reply did not complete
	took       time.Duration
}

func (r reply) text() string {
	if r.total <= len(r.head) {
		return string(r.head)
	}
	return string(r.head) + "\n..... (" + fmt.Sprint(r.total-len(r.head)-len(r.tail)) + " bytes elided) .....\n" + string(r.tail)
}

func (r reply) fault() bool { return faultRe.MatchString(r.text()) }

func (c *Conn) recvReply() reply {
	t0 := time.Now()
	var out reply
	var buf, carry []byte
	fired := false
	for {
		rec, err := readRecord(c.r)
		if err != nil {
			out.err = err
			break
		}
		buf = append(buf, rec.data...)
		for len(buf) >= 4 {
			ds, ts := int(binary.LittleEndian.Uint16(buf)), int(binary.LittleEndian.Uint16(buf[2:]))
			if len(buf) < 4+ds+ts {
				break
			}
			plain, err := c.recv.unseal(buf[4:4+ds], buf[4+ds:4+ds+ts])
			if err != nil {
				die("%s: unseal: %v", c.name, err)
			}
			buf = buf[4+ds+ts:]
			out.total += len(plain)
			if len(out.head) < *showN {
				out.head = append(out.head, plain[:min(len(plain), *showN-len(out.head))]...)
			}
			out.tail = append(out.tail, plain...)
			if len(out.tail) > *showN {
				out.tail = out.tail[len(out.tail)-*showN:]
			}
			b := append(carry, plain...)
			out.rows += bytes.Count(b, []byte("</row>"))
			carry = append([]byte(nil), b[max(0, len(b)-5):]...)
			if c.onBytes != nil && !fired && out.total >= c.onBytesAt {
				fired = true
				c.onBytes()
			}
		}
		if rec.me {
			break
		}
	}
	out.head = bytes.TrimPrefix(out.head, []byte{0xEF, 0xBB, 0xBF})
	out.took = time.Since(t0)
	return out
}

func (c *Conn) do(env string) reply {
	if err := c.sendSealed(env); err != nil {
		return reply{err: err}
	}
	return c.recvReply()
}

// alive peeks at the socket: open (nothing for 1.5 s), closed, or more bytes.
func (c *Conn) alive() string {
	c.c.SetReadDeadline(time.Now().Add(1500 * time.Millisecond))
	defer c.c.SetReadDeadline(time.Time{})
	_, err := c.r.Peek(1)
	switch {
	case err == nil:
		return "OPEN, but unexpected bytes are waiting"
	case errors.Is(err, os.ErrDeadlineExceeded):
		return "OPEN (no bytes, no close within 1.5 s)"
	default:
		return "CLOSED: " + describeErr(err)
	}
}

// ---- envelopes ----

func xmlEsc(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

// header: "" none; "begin"; "session:<id>"; "end:<id>".
func hdr(h string) string {
	switch {
	case h == "":
		return ""
	case h == "begin":
		return `<Header><BeginSession xmlns="urn:schemas-microsoft-com:xml-analysis" mustUnderstand="1"/></Header>`
	case strings.HasPrefix(h, "session:"):
		return `<Header><Session xmlns="urn:schemas-microsoft-com:xml-analysis" mustUnderstand="1" SessionId="` + h[8:] + `"/></Header>`
	case strings.HasPrefix(h, "end:"):
		return `<Header><EndSession xmlns="urn:schemas-microsoft-com:xml-analysis" mustUnderstand="1" SessionId="` + h[4:] + `"/></Header>`
	}
	panic(h)
}

func props(cat string) string {
	p := `<Format>Tabular</Format>`
	if cat != "" {
		p += `<Catalog>` + cat + `</Catalog>`
	}
	return `<Properties><PropertyList>` + p + `</PropertyList></Properties>`
}

func executeEnv(h, statement, cat string) string {
	return `<Envelope xmlns="http://schemas.xmlsoap.org/soap/envelope/">` + hdr(h) +
		`<Body><Execute xmlns="urn:schemas-microsoft-com:xml-analysis"><Command><Statement>` + xmlEsc(statement) +
		`</Statement></Command>` + props(cat) + `</Execute></Body></Envelope>`
}

func cancelEnv(h, sessionID string) string {
	return `<Envelope xmlns="http://schemas.xmlsoap.org/soap/envelope/">` + hdr(h) +
		`<Body><Execute xmlns="urn:schemas-microsoft-com:xml-analysis"><Command><Cancel xmlns="http://schemas.microsoft.com/analysisservices/2003/engine"><SessionID>` +
		sessionID + `</SessionID></Cancel></Command><Properties><PropertyList/></Properties></Execute></Body></Envelope>`
}

func newGUID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return fmt.Sprintf("%X-%X-%X-%X-%X", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// ---- queries per server mode ----

func cheap() string {
	if *mode == "md" {
		return `SELECT {[Measures].[Internet Order Quantity]} ON COLUMNS FROM [Adventure Works]`
	}
	return `EVALUATE ROW("ok", 1)`
}

// heavy computes for a long time before the first row.
func heavy() string {
	if *heavyQ != "" {
		return *heavyQ
	}
	if *mode == "md" {
		return `WITH MEMBER [Measures].[slow] AS COUNT(CROSSJOIN([Customer].[Customer].[Customer].MEMBERS, [Date].[Date].[Date].MEMBERS, [Product].[Product].[Product].MEMBERS))
SELECT {[Measures].[slow]} ON COLUMNS FROM [Adventure Works]`
	}
	return `EVALUATE ROW("slow", SUMX(CROSSJOIN(SELECTCOLUMNS(GENERATESERIES(1, 40000), "a", [Value]), SELECTCOLUMNS(GENERATESERIES(1, 40000), "b", [Value])), MOD([a] * [b], 7)))`
}

// big streams many rows.
func big() string {
	if *mode == "md" {
		return `SELECT {[Measures].[Internet Sales Amount], [Measures].[Internet Order Quantity]} ON COLUMNS,
  [Customer].[Customer].[Customer].MEMBERS * [Date].[Calendar Year].[Calendar Year].MEMBERS * [Product].[Category].[Category].MEMBERS ON ROWS
FROM [Adventure Works]`
	}
	return `EVALUATE ADDCOLUMNS(GENERATESERIES(1, 3000000), "s", "row " & [Value], "d", [Value] / 7)`
}

// ---- reporting ----

func show(c *Conn, label string, r reply) {
	status := fmt.Sprintf("complete, %d plaintext bytes, %d rows, fault-ish element=%v, after %v", r.total, r.rows, r.fault(), r.took.Round(time.Millisecond))
	if r.err != nil {
		status = fmt.Sprintf("TRANSPORT ERROR after %d plaintext bytes: %s", r.total, describeErr(r.err))
	}
	logf("%s: %s: %s\n----- %s: %s reply -----\n%s\n-----", c.name, label, status, c.name, label, r.text())
}

func after(c *Conn, label, h string) {
	logf("%s: after %s the socket is %s", c.name, label, c.alive())
	r := c.do(executeEnv(h, cheap(), *catalog))
	ok := r.err == nil && !r.fault() && r.total > 0
	logf("%s: after %s, next statement (header %q) works=%v", c.name, label, short(h), ok)
	if !ok {
		show(c, label+" / next statement", r)
	}
}

// afterCancel: is the session itself left cancelled? Retry in it, then begin a new one.
func afterCancel(c *Conn, label, sid string) {
	after(c, label, "session:"+sid)
	time.Sleep(2 * time.Second)
	after(c, label+" +2 s", "session:"+sid)
	after(c, label+" (new session)", "begin")
	after(c, label+" (no session header)", "")
}

func short(h string) string {
	if i := strings.IndexByte(h, ':'); i > 0 {
		return h[:i] + ":<id>"
	}
	return h
}

func open(name string) (*Conn, string) {
	c := dial(name, *addr)
	if err := c.login(*user, *pass); err != nil {
		die("%s: login: %s", name, describeErr(err))
	}
	r := c.do(executeEnv("begin", cheap(), *catalog))
	m := sessionRe.FindStringSubmatch(string(r.head))
	if r.err != nil || r.fault() || m == nil {
		show(c, "BeginSession", r)
		die("%s: no session", name)
	}
	logf("%s: BeginSession ok, session id %s", name, m[1])
	return c, m[1]
}

// ---- cases ----

func caseSession() {
	c, sid := open("A")
	fake := newGUID()
	logf("A: case 1a: Execute with a made-up SessionId %s", fake)
	show(c, "made-up session", c.do(executeEnv("session:"+fake, cheap(), *catalog)))
	after(c, "made-up session", "session:"+sid)

	logf("A: case 1b: EndSession on the real session, then reuse its id")
	show(c, "EndSession", c.do(executeEnv("end:"+sid, "", "")))
	logf("A: after EndSession the socket is %s", c.alive())
	show(c, "ended session reused", c.do(executeEnv("session:"+sid, cheap(), *catalog)))
	after(c, "ended session reused", "begin")

	logf("A: case 1c: a malformed SessionId (not a GUID)")
	show(c, "malformed session id", c.do(executeEnv("session:not-a-guid", cheap(), *catalog)))
	after(c, "malformed session id", "begin")
}

func caseCatalog() {
	c := dial("A", *addr)
	if err := c.login(*user, *pass); err != nil {
		die("A: login: %s", describeErr(err))
	}
	logf("A: case 2a: BeginSession together with an unknown Catalog")
	r := c.do(executeEnv("begin", cheap(), "nosuchdb"))
	show(c, "BeginSession + unknown catalog", r)
	after(c, "BeginSession + unknown catalog", "begin")
	if m := sessionRe.FindStringSubmatch(string(r.head)); m != nil {
		logf("A: the fault carried a Session header; is that session usable with a good Catalog?")
		after(c, "reusing the session the fault returned", "session:"+m[1])
	}

	c2, sid := open("B")
	logf("B: case 2b: an established session, then an unknown Catalog")
	show(c2, "session + unknown catalog", c2.do(executeEnv("session:"+sid, cheap(), "nosuchdb")))
	after(c2, "session + unknown catalog", "session:"+sid)

	logf("B: case 2c: no session header at all, unknown Catalog")
	show(c2, "no header + unknown catalog", c2.do(executeEnv("", cheap(), "nosuchdb")))
	after(c2, "no header + unknown catalog", "session:"+sid)
}

func caseStatement() {
	c, sid := open("A")
	var stmts [][2]string
	if *mode == "md" {
		stmts = [][2]string{
			{"unknown cube", `SELECT {[Measures].[No Such Measure]} ON COLUMNS FROM [No Such Cube]`},
			{"MDX syntax error", `SELECT {[Measures].[Internet Order Quantity] ON COLUMNS FROM [Adventure Works]`},
			{"unknown table (DAX on MD)", `EVALUATE NoSuchTable`},
		}
	} else {
		stmts = [][2]string{
			{"unknown table", `EVALUATE NoSuchTable`},
			{"DAX syntax error", `EVALUATE ROW("x", 1 +)`},
			{"error after rows", `EVALUATE ADDCOLUMNS(GENERATESERIES(1, 200000), "x", IF([Value] = 199999, ERROR("boom at the end"), 1))`},
		}
	}
	for _, s := range stmts {
		logf("A: case 3: %s", s[0])
		show(c, s[0], c.do(executeEnv("session:"+sid, s[1], *catalog)))
		after(c, s[0], "session:"+sid)
	}
}

func cancelFromB(b *Conn, bsid, target string) {
	logf("B: sending Cancel for A's session")
	show(b, "Cancel", b.do(cancelEnv("session:"+bsid, target)))
}

// caseCancel: A runs a query that computes for a long time; B cancels it 3 s in.
func caseCancel() {
	a, asid := open("A")
	b, bsid := open("B")
	logf("A: case 4a: long compute, cancelled from B after 3 s")
	if err := a.sendSealed(executeEnv("session:"+asid, heavy(), *catalog)); err != nil {
		die("A: send: %v", err)
	}
	go func() {
		time.Sleep(3 * time.Second)
		cancelFromB(b, bsid, asid)
		for i := 0; i < 3; i++ {
			time.Sleep(3 * time.Second)
			listCommands(b, bsid)
		}
	}()
	a.c.SetReadDeadline(time.Now().Add(*waitFor))
	show(a, "cancelled compute", a.recvReply())
	a.c.SetReadDeadline(time.Time{})
	afterCancel(a, "cancelled compute", asid)
}

// caseCancelStream: A streams a big rowset but stops reading after 64 KB; B cancels; A reads on.
func caseCancelStream() {
	a, asid := open("A")
	b, bsid := open("B")
	logf("A: case 4b: big rowset, A pauses reading at 64 KB, B cancels, A resumes")
	a.onBytesAt = 64 << 10
	a.onBytes = func() {
		logf("A: paused at 64 KB of plaintext")
		cancelFromB(b, bsid, asid)
		time.Sleep(3 * time.Second)
		logf("A: resuming")
	}
	show(a, "cancelled stream", a.do(executeEnv("session:"+asid, big(), *catalog)))
	a.onBytes = nil
	afterCancel(a, "cancelled stream", asid)
}

// caseRefresh: B refreshes the database while A is busy. -refreshvariant:
// paused: A stops reading at 64 KB (the server blocks on send) while B refreshes;
// reading: A reads at full speed while B refreshes in parallel;
// loop: A sends medium queries back to back while B refreshes.
func caseRefresh() {
	a, asid := open("A")
	b, bsid := open("B")
	kind := os.Getenv("REFRESH_TYPE")
	if kind == "" {
		kind = "full"
	}
	tmsl := `{"refresh":{"type":"` + kind + `","objects":[{"database":"` + *catalog + `"}]}}`
	refresh := func(label string) {
		show(b, label, b.do(executeEnv("session:"+bsid, tmsl, "")))
	}
	switch *refreshVariant {
	case "paused":
		logf("case 5a: A streams a big rowset and pauses at 64 KB; B runs a %s refresh meanwhile", kind)
		a.onBytesAt = 64 << 10
		a.onBytes = func() { logf("A: paused at 64 KB"); refresh("refresh while A is paused"); logf("A: resuming") }
		show(a, "stream during refresh", a.do(executeEnv("session:"+asid, big(), *catalog)))
		a.onBytes = nil
		after(a, "stream during refresh", "session:"+asid)
	case "reading":
		logf("case 5b: A streams a big rowset at full speed; at 64 KB B starts a %s refresh in parallel", kind)
		done := make(chan struct{})
		a.onBytesAt = 64 << 10
		a.onBytes = func() { go func() { refresh("refresh while A reads"); close(done) }() }
		show(a, "stream during refresh", a.do(executeEnv("session:"+asid, big(), *catalog)))
		a.onBytes = nil
		<-done
		after(a, "stream during refresh", "session:"+asid)
	case "loop":
		logf("case 5c: B runs a %s refresh; A sends medium queries back to back until it ends", kind)
		done := make(chan struct{})
		go func() { refresh("refresh during the loop"); close(done) }()
		medium := `EVALUATE TOPN(20000, CROSSJOIN(VALUES('Date'[Date]), VALUES('Product'[Product Name])))`
		for i := 0; ; i++ {
			select {
			case <-done:
				logf("A: refresh finished after %d queries", i)
				after(a, "the refresh loop", "session:"+asid)
				return
			default:
			}
			r := a.do(executeEnv("session:"+asid, medium, *catalog))
			if r.err != nil || r.fault() {
				show(a, fmt.Sprintf("query %d during refresh", i), r)
				if r.err != nil {
					logf("A: transport error; stopping the loop and waiting for the refresh")
					<-done
					return
				}
			} else {
				logf("A: query %d during refresh ok, %d rows, %v", i, r.rows, r.took.Round(time.Millisecond))
			}
		}
	}
}

var refreshVariant = flag.String("refreshvariant", "paused", "refresh: paused, reading or loop")

func caseLogin() {
	c := dial("A", *addr)
	logf("A: case 6: login with the given -user / -pass")
	err := c.login(*user, *pass)
	if err == nil {
		logf("A: login SUCCEEDED (unexpected for this case)")
		return
	}
	logf("A: login failed: %s", describeErr(err))
	logf("A: afterwards the socket is %s", c.alive())
}

func caseLookup() {
	c := dial("lookup", *addr)
	env := `<Envelope xmlns="http://schemas.xmlsoap.org/soap/envelope/"><Body><Discover xmlns="urn:schemas-microsoft-com:xml-analysis">` +
		`<RequestType>DISCOVER_INSTANCES</RequestType><Restrictions><RestrictionList><INSTANCE_NAME>` + *instArg +
		`</INSTANCE_NAME></RestrictionList></Restrictions><Properties><PropertyList/></Properties></Discover></Body></Envelope>`
	logf("lookup: Discover DISCOVER_INSTANCES for %q in the clear", *instArg)
	if _, err := c.c.Write(encodeRecord(c.opts(), append([]byte{0xEF, 0xBB, 0xBF}, env...))); err != nil {
		die("write: %v", err)
	}
	c.c.SetReadDeadline(time.Now().Add(20 * time.Second))
	body, n, err := c.readMessage()
	if err != nil {
		logf("lookup: read failed after %d records: %s", n, describeErr(err))
	}
	logf("lookup: %d records, %d bytes, fault-ish=%v\n----- lookup reply -----\n%s\n-----", n, len(body), faultRe.Match(body), body)
	logf("lookup: afterwards the socket is %s", c.alive())
}

// caseAdmin lists what the server is running and, with -cancelspid, cancels one SPID.
func caseAdmin() {
	c, sid := open("admin")
	for _, q := range []string{
		`SELECT SESSION_SPID, SESSION_ID, SESSION_STATUS, SESSION_CPU_TIME_MS, SESSION_LAST_COMMAND FROM $SYSTEM.DISCOVER_SESSIONS`,
		`SELECT SESSION_SPID, COMMAND_ELAPSED_TIME_MS, COMMAND_CPU_TIME_MS, COMMAND_TEXT FROM $SYSTEM.DISCOVER_COMMANDS`,
	} {
		r := c.do(executeEnv("session:"+sid, q, ""))
		logf("admin: %s", regexp.MustCompile(`<xsd:schema.*</xsd:schema>`).ReplaceAllString(r.text(), ""))
	}
	if *cancelSPID != "" {
		env := strings.Replace(cancelEnv("session:"+sid, ""), `<SessionID></SessionID>`, `<SPID>`+*cancelSPID+`</SPID>`, 1)
		show(c, "Cancel SPID "+*cancelSPID, c.do(env))
	}
}

var waitFor = flag.Duration("wait", 60*time.Second, "cancel: how long A waits for its reply")

func listCommands(c *Conn, sid string) {
	r := c.do(executeEnv("session:"+sid, `SELECT SESSION_SPID, SESSION_ID, SESSION_STATUS, SESSION_CPU_TIME_MS FROM $SYSTEM.DISCOVER_SESSIONS`, ""))
	logf("%s: sessions now: %s", c.name, regexp.MustCompile(`(?s)^.*</xsd:schema>`).ReplaceAllString(r.text(), ""))
}

var heavyQ = flag.String("heavy", "", "cancel: override the long-computing statement")

var cancelSPID = flag.String("cancelspid", "", "admin: SPID to cancel")

func main() {
	flag.Parse()
	for _, v := range []string{os.Getenv("SSAS_HOST"), os.Getenv("SSAS_PASSWORD"), os.Getenv("SSAS_USER"), *user, *pass} {
		if len(v) >= 4 {
			secrets = append(secrets, v)
		}
	}
	for _, v := range strings.Split(os.Getenv("SSAS_USER"), `\`) {
		if len(v) >= 4 {
			secrets = append(secrets, v)
		}
	}
	logf("case=%s mode=%s catalog=%s", *which, *mode, *catalog)
	switch *which {
	case "session":
		caseSession()
	case "catalog":
		caseCatalog()
	case "statement":
		caseStatement()
	case "cancel":
		caseCancel()
	case "cancelstream":
		caseCancelStream()
	case "refresh":
		caseRefresh()
	case "login":
		caseLogin()
	case "lookup":
		caseLookup()
	case "admin":
		caseAdmin()
	default:
		die("unknown -case %q", *which)
	}
}
