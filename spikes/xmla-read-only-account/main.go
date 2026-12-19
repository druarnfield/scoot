// PROTOTYPE, throwaway. Answers issue #102 on map #96: can a Go program with no cgo and no
// system security library log in to SSAS over the native TCP binding with NTLM, send one sealed
// DAX query and read the rows back? Every knob is a flag so one CI job can run a matrix and
// print what the wire did. No error handling beyond what makes it runnable. See README.md.
//
// Wire format ported from druarnfield/xmla-extension (Apache-2.0), branch claude/chunked-execute:
// src/xmla/dime.cpp, sealing.cpp, auth.cpp, envelopes.cpp. Seal written from [MS-NLMP] 3.4.
package main

import (
	"bufio"
	"bytes"
	"crypto/hmac"
	"crypto/md5"
	"crypto/rc4"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Azure/go-ntlmssp"
)

// ---- NTLM session security: NTLMv2 + ESS + KEY_EXCH + 128, connection-oriented ([MS-NLMP] 3.4) ----

type dir struct {
	signKey []byte
	rc4     *rc4.Cipher
	seq     uint32
}

func derive(key []byte, magic string) []byte {
	h := md5.New()
	h.Write(key)
	h.Write([]byte(magic + "\x00"))
	return h.Sum(nil)
}

func newDir(sessionKey []byte, side string) *dir {
	c, _ := rc4.NewCipher(derive(sessionKey, "session key to "+side+" sealing key magic constant"))
	return &dir{signKey: derive(sessionKey, "session key to "+side+" signing key magic constant"), rc4: c}
}

func (d *dir) mac(plain []byte) []byte {
	sig := make([]byte, 16)
	binary.LittleEndian.PutUint32(sig[0:], 1)
	binary.LittleEndian.PutUint32(sig[12:], d.seq)
	h := hmac.New(md5.New, d.signKey)
	h.Write(sig[12:16])
	h.Write(plain)
	d.rc4.XORKeyStream(sig[4:12], h.Sum(nil)[:8])
	d.seq++
	return sig
}

func (d *dir) seal(plain []byte) (ct, sig []byte) {
	ct = make([]byte, len(plain))
	d.rc4.XORKeyStream(ct, plain)
	return ct, d.mac(plain)
}

func (d *dir) unseal(ct, sig []byte) ([]byte, error) {
	plain := make([]byte, len(ct))
	d.rc4.XORKeyStream(plain, ct)
	want := d.mac(plain)
	if !hmac.Equal(want, sig) {
		return nil, fmt.Errorf("bad signature: got %x want %x", sig, want)
	}
	return plain, nil
}

// ---- DIME ([MS-SSAS] 2.1.1) ----

type record struct {
	mb, me, cf bool
	typeT      byte
	options    []byte
	id         []byte
	typ        string
	data       []byte
}

func pad(n int) int { return (4 - n%4) % 4 }

func encodeRecord(options []byte, data []byte) []byte {
	typ := "text/xml"
	out := []byte{1<<3 | 1<<2 | 1<<1, 1 << 4}
	out = binary.BigEndian.AppendUint16(out, uint16(len(options)))
	out = binary.BigEndian.AppendUint16(out, 0)
	out = binary.BigEndian.AppendUint16(out, uint16(len(typ)))
	out = binary.BigEndian.AppendUint32(out, uint32(len(data)))
	for _, f := range [][]byte{options, nil, []byte(typ), data} {
		out = append(out, f...)
		out = append(out, make([]byte, pad(len(f)))...)
	}
	return out
}

func readRecord(r io.Reader) (record, error) {
	var h [12]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return record{}, fmt.Errorf("reading DIME header: %w", err)
	}
	if h[0]>>3 != 1 {
		return record{}, fmt.Errorf("DIME version %d, header % x", h[0]>>3, h)
	}
	rec := record{mb: h[0]&4 != 0, me: h[0]&2 != 0, cf: h[0]&1 != 0, typeT: h[1] >> 4}
	lens := []int{int(binary.BigEndian.Uint16(h[2:])), int(binary.BigEndian.Uint16(h[4:])),
		int(binary.BigEndian.Uint16(h[6:])), int(binary.BigEndian.Uint32(h[8:]))}
	fields := make([][]byte, 4)
	for i, n := range lens {
		b := make([]byte, n+pad(n))
		if _, err := io.ReadFull(r, b); err != nil {
			return record{}, fmt.Errorf("reading DIME field %d (%d bytes): %w", i, n, err)
		}
		fields[i] = b[:n]
	}
	rec.options, rec.id, rec.typ, rec.data = fields[0], fields[1], string(fields[2]), fields[3]
	return rec, nil
}

func (r record) String() string {
	return fmt.Sprintf("MB=%v ME=%v CF=%v TYPE_T=%d options=%x id=%x type=%q data=%d",
		r.mb, r.me, r.cf, r.typeT, r.options, r.id, r.typ, len(r.data))
}

// ---- flags ----

var (
	addr      = flag.String("addr", "127.0.0.1:2383", "host:port")
	user      = flag.String("user", os.Getenv("SSAS_USER"), `DOMAIN\user`)
	pass      = flag.String("pass", os.Getenv("SSAS_PASSWORD"), "password")
	catalog   = flag.String("catalog", "probe", "database")
	queryFile = flag.String("queryfile", "", "file holding the statement")
	query2    = flag.String("queryfile2", "", "optional second statement on the same connection, sent with the SessionId")
	negotiate = flag.String("negotiate", "azure", "azure, or a hex flag word such as e2088237 for a hand-built NEGOTIATE")
	chunk     = flag.Int("chunk", 2888, "plaintext bytes per sealed frame on send")
	bom       = flag.Bool("bom", true, "send the UTF-8 BOM (in the clear on Authenticate, as its own sealed frame after)")
	optBits   = flag.String("options", "00", "extra bits for the DIME OPTIONS byte, hex (10 = RESP_XPRESS, 08 = RESP_SX)")
	padBytes  = flag.Int("pad", 0, "append a comment of this many bytes to the statement")
	dump      = flag.String("dump", "", "write the unsealed response (before decompression) to this file")
	show      = flag.Int("show", 6000, "bytes of the head of each response to print")
	tailN     = flag.Int("tail", 1500, "bytes of the tail of each response to print")
	carryOn   = flag.Bool("continue", false, "send the second statement even if the first came back as a fault")
	format    = flag.String("format", "Tabular", "the Format property: Tabular or Multidimensional")
	catalog2  = flag.String("catalog2", "", "database for the second statement, if it is not the first one's")
	rawCmd    = flag.Bool("command", false, "the file holds an XMLA command element, placed in <Command> as it is, not a statement")
	endSess   = flag.Bool("endsession", false, "after the statements, send EndSession for the session and then try the ended session once more")
)

var start = time.Now()

func logf(format string, a ...any) {
	fmt.Printf("[%7.3fs] "+format+"\n", append([]any{time.Since(start).Seconds()}, a...)...)
}

func die(format string, a ...any) {
	logf("VERDICT FAIL: "+format, a...)
	os.Exit(1)
}

var first = true

func options() []byte {
	extra, err := strconv.ParseUint(*optBits, 16, 8)
	if err != nil {
		die("bad -options: %v", err)
	}
	o := []byte{byte(extra), 0, 0, 0}
	if !first {
		o[0] |= 1 // NEGO: clear on the first record, set on every later one
	}
	first = false
	return o
}

func rawNegotiate(flags uint32) []byte {
	b := make([]byte, 40)
	copy(b, "NTLMSSP\x00")
	binary.LittleEndian.PutUint32(b[8:], 1)
	binary.LittleEndian.PutUint32(b[12:], flags)
	binary.LittleEndian.PutUint32(b[20:], 40) // empty domain
	binary.LittleEndian.PutUint32(b[28:], 40) // empty workstation
	b[32], b[33] = 10, 0                      // version 10.0.20348, NTLM revision 15
	binary.LittleEndian.PutUint16(b[34:], 20348)
	b[39] = 15
	return b
}

var tokenRe = regexp.MustCompile(`<(?:\w+:)?(SspiHandshake)\b[^>]*>([^<]*)<`)
var faultRe = regexp.MustCompile(`(?i)<(?:\w+:)?(Fault|Error|Exception)\b`)
var sessionRe = regexp.MustCompile(`SessionId="([^"]+)"`)
var codeRe = regexp.MustCompile(`ErrorCode="(\d+)"`)
var faultCodeRe = regexp.MustCompile(`<faultcode>[^<]*</faultcode>`)

func authenticate(conn net.Conn, r *bufio.Reader, token []byte, step string) string {
	env := `<Envelope xmlns="http://schemas.xmlsoap.org/soap/envelope/"><Body><Authenticate xmlns="http://schemas.microsoft.com/analysisservices/2003/ext"><SspiHandshake>` +
		base64.StdEncoding.EncodeToString(token) + `</SspiHandshake></Authenticate></Body></Envelope>`
	var payload []byte
	if *bom {
		payload = []byte{0xEF, 0xBB, 0xBF}
	}
	payload = append(payload, env...)
	o := options()
	logf("%s: send Authenticate, options=%x, token %d bytes", step, o, len(token))
	if _, err := conn.Write(encodeRecord(o, payload)); err != nil {
		die("%s: write: %v", step, err)
	}
	var body []byte
	for {
		rec, err := readRecord(r)
		if err != nil {
			die("%s: %v (a server that dislikes the bytes closes with no reply)", step, err)
		}
		logf("%s: recv record %s", step, rec)
		body = append(body, rec.data...)
		if rec.me {
			break
		}
	}
	logf("%s: response starts with BOM=%v, %d bytes", step, bytes.HasPrefix(body, []byte{0xEF, 0xBB, 0xBF}), len(body))
	return string(body)
}

// sink receives unsealed plaintext.
type sink struct {
	total      int
	head, tail []byte
	all        []byte
	keepAll    bool
	rows       int
	carry      []byte
	f          *os.File
}

func (s *sink) write(p []byte) {
	s.total += len(p)
	if len(s.head) < *show {
		s.head = append(s.head, p...)
	}
	s.tail = append(s.tail, p...)
	if len(s.tail) > *tailN {
		s.tail = s.tail[len(s.tail)-*tailN:]
	}
	if s.keepAll {
		s.all = append(s.all, p...)
	}
	if s.f != nil {
		s.f.Write(p)
	}
	b := append(s.carry, p...)
	s.rows += bytes.Count(b, []byte("</row>"))
	if len(b) > 5 {
		s.carry = append([]byte(nil), b[len(b)-5:]...)
	} else {
		s.carry = append([]byte(nil), b...)
	}
}

func clip(b []byte, n int) string {
	if len(b) > n {
		b = b[:n]
	}
	return string(b)
}

func execute(conn net.Conn, r *bufio.Reader, send, recv *dir, statement, sessionID, name string) (string, bool) {
	header := `<Header><BeginSession xmlns="urn:schemas-microsoft-com:xml-analysis" mustUnderstand="1"/></Header>`
	if strings.HasPrefix(sessionID, "end:") {
		header = `<Header><EndSession xmlns="urn:schemas-microsoft-com:xml-analysis" mustUnderstand="1" SessionId="` + sessionID[4:] + `"/></Header>`
	} else if sessionID != "" {
		header = `<Header><Session xmlns="urn:schemas-microsoft-com:xml-analysis" mustUnderstand="1" SessionId="` + sessionID + `"/></Header>`
	}
	var esc bytes.Buffer
	for _, c := range statement {
		switch c {
		case '&':
			esc.WriteString("&amp;")
		case '<':
			esc.WriteString("&lt;")
		case '>':
			esc.WriteString("&gt;")
		default:
			esc.WriteRune(c)
		}
	}
	command := `<Statement>` + esc.String() + `</Statement>`
	if *rawCmd && statement != "" {
		command = statement
	}
	env := `<Envelope xmlns="http://schemas.xmlsoap.org/soap/envelope/">` + header +
		`<Body><Execute xmlns="urn:schemas-microsoft-com:xml-analysis"><Command>` + command +
		`</Command><Properties><PropertyList><Format>` + *format + `</Format><Catalog>` + *catalog +
		`</Catalog></PropertyList></Properties></Execute></Body></Envelope>`
	return exchange(conn, r, send, recv, env, name)
}

// lastHead is the head of the last unsealed response, for the lookup to parse.
var lastHead []byte

func exchange(conn net.Conn, r *bufio.Reader, send, recv *dir, env, name string) (string, bool) {
	var msg []byte
	frames := 0
	frame := func(p []byte) {
		ct, sig := send.seal(p)
		msg = binary.LittleEndian.AppendUint16(msg, uint16(len(ct)))
		msg = binary.LittleEndian.AppendUint16(msg, uint16(len(sig)))
		msg = append(append(msg, ct...), sig...)
		frames++
	}
	if *bom {
		frame([]byte{0xEF, 0xBB, 0xBF})
	}
	for b := []byte(env); len(b) > 0; {
		n := min(len(b), *chunk)
		frame(b[:n])
		b = b[n:]
	}
	o := options()
	logf("%s: send sealed request, options=%x, envelope %d bytes in %d sealed frames, one DIME record of %d", name, o, len(env), frames, len(msg))
	sent := time.Now()
	if _, err := conn.Write(encodeRecord(o, msg)); err != nil {
		die("%s: write: %v", name, err)
	}

	out := &sink{}
	if *dump != "" {
		out.f, _ = os.Create(*dump + "." + name)
		defer out.f.Close()
	}
	var buf []byte
	var firstRec record
	records, frameCount, spanning := 0, 0, 0
	recSizes, dataSizes, tokSizes := map[int]int{}, map[int]int{}, map[int]int{}
	var ttfb time.Duration
	for {
		rec, err := readRecord(r)
		if err != nil {
			die("%s: after %d records: %v (a server that cannot unseal the request closes with no reply)", name, records, err)
		}
		if records == 0 {
			ttfb = time.Since(sent)
			firstRec = rec
			out.keepAll = strings.Contains(rec.typ, "xpress") || strings.Contains(rec.typ, "sx")
		}
		if records < 4 {
			logf("%s: recv record %d: %s", name, records, rec)
		}
		records++
		recSizes[len(rec.data)]++
		buf = append(buf, rec.data...)
		for len(buf) >= 4 {
			ds, ts := int(binary.LittleEndian.Uint16(buf)), int(binary.LittleEndian.Uint16(buf[2:]))
			if len(buf) < 4+ds+ts {
				break
			}
			plain, err := recv.unseal(buf[4:4+ds], buf[4+ds:4+ds+ts])
			if err != nil {
				die("%s: unseal frame %d (data %d, token %d): %v; first 64 bytes of record: % x", name, frameCount, ds, ts, err, clip(buf, 64))
			}
			if frameCount < 4 {
				logf("%s: frame %d: data=%d token=%d plain starts % x", name, frameCount, ds, ts, clip(plain, 8))
			}
			frameCount++
			dataSizes[ds]++
			tokSizes[ts]++
			out.write(plain)
			buf = buf[4+ds+ts:]
		}
		if len(buf) > 0 && !rec.me {
			spanning++
		}
		if rec.me {
			break
		}
	}
	elapsed := time.Since(sent)
	if len(buf) > 0 {
		die("%s: %d bytes left over after the last record", name, len(buf))
	}
	logf("%s: response complete: %d DIME records, %d sealed frames, %d plaintext bytes, first byte after %v, done after %v (%.1f MB/s)",
		name, records, frameCount, out.total, ttfb.Round(time.Millisecond), elapsed.Round(time.Millisecond), float64(out.total)/1e6/elapsed.Seconds())
	logf("%s: first record type=%q options=%x; records where a sealed frame spanned into the next record: %d", name, firstRec.typ, firstRec.options, spanning)
	logf("%s: DIME data sizes: %s", name, hist(recSizes))
	logf("%s: sealed frame data sizes: %s", name, hist(dataSizes))
	logf("%s: sealed frame token sizes: %s", name, hist(tokSizes))

	plainHead := out.head
	if out.keepAll {
		logf("%s: COMPRESSED OR BINARY response. First 256 unsealed bytes:\n%s", name, hex.Dump([]byte(clip(out.all, 256))))
		if strings.Contains(firstRec.typ, "xpress") {
			if d := walkBlocks(name, out.all); d != nil {
				plainHead = d
				out.rows = bytes.Count(d, []byte("</row>"))
				out.tail = d[max(0, len(d)-1500):]
			}
		}
	}
	logf("%s: plaintext starts with BOM=%v", name, bytes.HasPrefix(plainHead, []byte{0xEF, 0xBB, 0xBF}))
	fmt.Printf("----- %s: head (%d of %d bytes) -----\n%s\n", name, min(len(plainHead), *show), out.total, clip(plainHead, *show))
	if out.total > *show {
		fmt.Printf("----- %s: tail -----\n%s\n", name, out.tail)
	}
	fmt.Println("-----")
	lastHead = plainHead
	fault := faultRe.Match(plainHead) || faultRe.Match(out.tail)
	logf("%s: rows=%d fault=%v", name, out.rows, fault)
	both := string(plainHead) + "\n" + string(out.tail)
	var codes []string
	seen := map[string]bool{}
	for _, m := range codeRe.FindAllStringSubmatch(both, -1) {
		n, _ := strconv.ParseUint(m[1], 10, 32)
		c := fmt.Sprintf("0x%08X", n)
		if !seen[c] {
			seen[c] = true
			codes = append(codes, c)
		}
	}
	shape := "rows"
	switch {
	case strings.Contains(both, "Fault>"):
		shape = "soap-fault"
	case strings.Contains(both, "<Exception") || strings.Contains(both, "<Error "):
		shape = "messages-with-error"
	case out.rows == 0 && strings.Contains(both, "xsd:schema"):
		shape = "schema-no-rows"
	case out.rows == 0:
		shape = "empty-result"
	}
	logf("%s: RESULT shape=%s rows=%d codes=%v faultcode=%v session-header=%v", name, shape, out.rows, codes,
		faultCodeRe.FindAllString(both, 1), strings.Contains(string(plainHead), "<Session "))
	sid := ""
	if m := sessionRe.FindSubmatch(plainHead); m != nil {
		sid = string(m[1])
		logf("%s: SessionId present in response (%d chars)", name, len(sid))
	}
	return sid, !fault && out.rows > 0
}

func hist(m map[int]int) string {
	keys := make([]int, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return m[keys[i]] > m[keys[j]] })
	var parts []string
	for i, k := range keys {
		if i == 6 {
			parts = append(parts, fmt.Sprintf("... %d distinct", len(keys)))
			break
		}
		parts = append(parts, fmt.Sprintf("%d x%d", k, m[k]))
	}
	return strings.Join(parts, ", ")
}

// walkBlocks reads the unsealed bytes as [MS-SSAS] 2.1.4 compression blocks and reports what
// the research for #108 could not see without a server.
func walkBlocks(name string, msg []byte) []byte {
	var out []byte
	n, equal, storedLooksPlain, strictOK, strictFail, ones, zeros, other := 0, 0, 0, 0, 0, 0, 0, 0
	origSizes := map[int]int{}
	maxOrig, maxComp := 0, 0
	rest := msg
	for len(rest) > 0 {
		if len(rest) < 8 {
			logf("%s: xpress: %d trailing bytes, short of a block header: % x", name, len(rest), rest)
			return nil
		}
		orig, comp := int(binary.LittleEndian.Uint32(rest)), int(binary.LittleEndian.Uint32(rest[4:]))
		if comp > len(rest)-8 {
			logf("%s: xpress: block %d wants %d bytes, %d left; the bytes are not 2.1.4 blocks", name, n, comp, len(rest)-8)
			return nil
		}
		body := rest[8 : 8+comp]
		rest = rest[8+comp:]
		if n < 6 {
			logf("%s: xpress block %d: original=%d compressed=%d, body starts % x", name, n, orig, comp, clip(body, 16))
		}
		origSizes[orig]++
		maxOrig, maxComp = max(maxOrig, orig), max(maxComp, comp)
		dec, err := decompressBlock(body, orig)
		if orig == comp {
			equal++
			if err != nil {
				storedLooksPlain++
				logf("%s: xpress block %d: sizes equal (%d) and strict decode fails: treating as stored. Starts %q", name, n, orig, clip(body, 40))
				dec, err = body, nil
			} else {
				logf("%s: xpress block %d: sizes equal (%d) and strict decode SUCCEEDS", name, n, orig)
			}
		}
		if err != nil {
			strictFail++
			logf("%s: xpress block %d: strict decode failed: %v", name, n, err)
			return nil
		}
		strictOK++
		// The last flag word: which bits are left after the output is complete?
		if w, bits := lastFlagWord(body, orig); bits > 0 {
			mask := uint32(1)<<bits - 1
			switch w & mask {
			case mask:
				ones++
			case 0:
				zeros++
			default:
				other++
			}
		}
		out = append(out, dec...)
		n++
	}
	logf("%s: xpress: %d blocks, %d -> %d bytes (%.1fx); max original=%d max compressed=%d; original sizes: %s",
		name, n, len(msg), len(out), float64(len(out))/float64(len(msg)), maxOrig, maxComp, hist(origSizes))
	logf("%s: xpress: blocks with equal sizes=%d (of which stored, not decodable=%d); decoded ok=%d failed=%d", name, equal, storedLooksPlain, strictOK, strictFail)
	logf("%s: xpress: unused bits of the last flag word: all ones in %d blocks, all zeros in %d, mixed in %d", name, ones, zeros, other)
	return out
}

// lastFlagWord re-runs the decoder's flag accounting and returns the last flag word read and
// how many of its low bits were never consumed.
func lastFlagWord(in []byte, size int) (uint32, int) {
	var kind uint32
	kindBit, i, produced := 0, 0, 0
	haveNibble := false
	for produced < size {
		if kindBit == 0 {
			if len(in)-i < 4 {
				return 0, 0
			}
			kind = binary.LittleEndian.Uint32(in[i:])
			i += 4
			kindBit = 32
		}
		kindBit--
		if kind&(1<<kindBit) == 0 {
			i++
			produced++
			continue
		}
		if len(in)-i < 2 {
			return 0, 0
		}
		length := int(binary.LittleEndian.Uint16(in[i:])) & 7
		i += 2
		if length == 7 {
			if !haveNibble {
				if i >= len(in) {
					return 0, 0
				}
				haveNibble = true
				length = int(in[i] & 15)
				nib := in[i]
				i++
				_ = nib
				lastNibble = nib
			} else {
				length = int(lastNibble >> 4)
				haveNibble = false
			}
			if length == 15 {
				if i >= len(in) {
					return 0, 0
				}
				length = int(in[i])
				i++
				if length == 255 {
					if len(in)-i < 2 {
						return 0, 0
					}
					length = int(binary.LittleEndian.Uint16(in[i:])) - 22
					i += 2
				}
				length += 15
			}
			length += 7
		}
		produced += length + 3
	}
	return kind, kindBit
}

var lastNibble byte

func readStatement(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		die("%v", err)
	}
	s := strings.TrimSpace(strings.TrimPrefix(string(b), "\xef\xbb\xbf"))
	if *padBytes > 0 {
		s += "\n/* " + strings.Repeat("x", *padBytes) + " */"
	}
	return s
}

func login(conn net.Conn, r *bufio.Reader) (*dir, *dir) {
	var err error
	var neg []byte
	if *negotiate == "azure" {
		neg, err = ntlmssp.NewNegotiateMessageWithOptions(ntlmssp.NegotiateMessageOptions{RequestSealing: true})
		if err != nil {
			die("negotiate: %v", err)
		}
	} else {
		f, err := strconv.ParseUint(*negotiate, 16, 32)
		if err != nil {
			die("bad -negotiate: %v", err)
		}
		neg = rawNegotiate(uint32(f))
	}
	logf("NEGOTIATE flags=0x%08x, %d bytes", binary.LittleEndian.Uint32(neg[12:]), len(neg))

	resp := authenticate(conn, r, neg, "auth 1")
	m := tokenRe.FindStringSubmatch(resp)
	if m == nil {
		fmt.Printf("----- auth 1 response -----\n%s\n-----\n", resp)
		die("no token in the first AuthenticateResponse")
	}
	chal, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(m[2]), "")) // the server wraps at 76 with " \r\n"
	if err != nil || len(chal) < 24 {
		fmt.Printf("----- auth 1 response -----\n%s\n-----\n", resp)
		die("challenge token is not base64: %v", err)
	}
	// The envelope around the token, with the token cut out: the challenge names the machine.
	fmt.Printf("----- auth 1 response (token elided) -----\n%s\n-----\n", strings.Replace(resp, m[2], "...", 1))
	chalFlags := binary.LittleEndian.Uint32(chal[20:])
	logf("CHALLENGE in <%s>, %d bytes, flags=0x%08x (SEAL=%v SIGN=%v ESS=%v KEY_EXCH=%v 128=%v 56=%v VERSION=%v TARGET_INFO=%v)", m[1], len(chal), chalFlags,
		chalFlags&0x20 != 0, chalFlags&0x10 != 0, chalFlags&0x80000 != 0, chalFlags&0x40000000 != 0, chalFlags&0x20000000 != 0, chalFlags&0x80000000 != 0, chalFlags&0x02000000 != 0, chalFlags&0x00800000 != 0)
	if chalFlags&0x02000000 != 0 && len(chal) >= 56 {
		logf("CHALLENGE version: %d.%d build %d, NTLM revision %d", chal[48], chal[49], binary.LittleEndian.Uint16(chal[50:]), chal[55])
	}
	const need = 0x20 | 0x10 | 0x80000 | 0x40000000 | 0x20000000
	if chalFlags&need != need {
		die("the server did not agree to SEAL+SIGN+ESS+KEY_EXCH+128; refusing to send anything in the clear")
	}

	var key []byte
	auth, err := ntlmssp.NewAuthenticateMessage(chal, *user, *pass, &ntlmssp.AuthenticateMessageOptions{
		ExportedSessionKey: &key, RequireSealing: true, NegotiateMessage: neg})
	if err != nil {
		die("building AUTHENTICATE: %v", err)
	}
	logf("AUTHENTICATE %d bytes, flags=0x%08x, session key %d bytes", len(auth), binary.LittleEndian.Uint32(auth[60:]), len(key))
	resp = authenticate(conn, r, auth, "auth 2")
	fmt.Printf("----- auth 2 response -----\n%s\n-----\n", resp)
	if faultRe.MatchString(resp) {
		die("the server refused the login")
	}
	logf("LOGIN OK after %v", time.Since(start).Round(time.Millisecond))

	return newDir(key, "client-to-server"), newDir(key, "server-to-client")
}

func main() {
	flag.Parse()
	switch *mode {
	case "relay":
		relay()
		return
	case "lookup":
		lookupMode()
		return
	case "resolve":
		resolveMode()
	}
	logf("probe: addr=%s user=%s catalog=%s format=%s command=%v", *addr, *user, *catalog, *format, *rawCmd)
	conn, err := net.DialTimeout("tcp", *addr, 10*time.Second)
	if err != nil {
		die("dial: %v", err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(15 * time.Minute))
	r := bufio.NewReaderSize(conn, 1<<20)

	send, recv := login(conn, r)
	sid, ok := execute(conn, r, send, recv, readStatement(*queryFile), "", "query1")
	if (ok || *carryOn) && *query2 != "" {
		if sid == "" {
			logf("no SessionId came back; sending the second query with BeginSession again")
		}
		if *catalog2 != "" {
			*catalog = *catalog2
		}
		_, ok = execute(conn, r, send, recv, readStatement(*query2), sid, "query2")
	}
	if *endSess && sid != "" {
		execute(conn, r, send, recv, "", "end:"+sid, "endsession")
		execute(conn, r, send, recv, readStatement(*queryFile), sid, "after-endsession")
	}
	if !ok {
		die("logged in and unsealed a reply, but it was a fault or held no rows")
	}
	logf("VERDICT OK: pure-Go NTLM login, sealed query, rows read back")
}
