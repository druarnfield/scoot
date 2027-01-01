package xmla_test

// The capture of ticket #549: what a compressed response from real SSAS looks
// like below the decode stage. It runs only where SCOOT_CAPTURE_DIR names a
// directory, against the live server of each mode there is, and writes a
// report and the unsealed bytes there.

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

type captureStatement struct {
	name string
	text string
	// volatile: two runs do not give the same reply, so nothing is compared.
	volatile bool
	// fault: the reply is an error, so no rows are read.
	fault bool
}

// literal is a seeded run of n characters drawn from an alphabet, with no
// character a statement would have to escape.
func literal(seed uint64, n int, alphabet []rune) string {
	r := rand.New(rand.NewPCG(seed, 549))
	var b strings.Builder
	for range n {
		b.WriteRune(alphabet[r.IntN(len(alphabet))])
	}
	return b.String()
}

var (
	ascii64 = []rune("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_")
	cjk     = func() []rune {
		var all []rune
		for r := rune(0x4E00); r < 0x4E00+20000; r++ {
			all = append(all, r)
		}
		return all
	}()
)

const wideDAX = `EVALUATE SELECTCOLUMNS(GENERATESERIES(1, 150000),
  "id", [Value],
  "name", "customer " & [Value],
  "city", SWITCH(MOD([Value], 5), 0, "Leeds", 1, "York", 2, "Hull", 3, "Ripon", "Wakefield"),
  "amount", CURRENCY([Value]) / 7,
  "ratio", [Value] / 3,
  "at", DATE(2020, 1, 1) + [Value] / 1440,
  "ok", MOD([Value], 2) = 0,
  "qty", MOD([Value] * 7919, 1000),
  "note", IF(MOD([Value], 10) = 0, BLANK(), "n" & MOD([Value] * 31, 977)),
  "total", [Value] * 1.25)
ORDER BY [id]`

const wideMDX = `SELECT {[Measures].[Internet Sales Amount], [Measures].[Internet Order Quantity]} ON COLUMNS,
  NON EMPTY [Customer].[Customer].[Customer].MEMBERS * [Product].[Subcategory].[Subcategory].MEMBERS ON ROWS
FROM [Adventure Works]`

// cellOf is a statement of one row and one cell that holds the text.
func cellOf(mode xmlatest.ServerKind, text string) string {
	if mode == xmlatest.Tabular {
		return `EVALUATE ROW("s", "` + text + `")`
	}
	return `WITH MEMBER [Measures].[s] AS "` + text + `" SELECT {[Measures].[s]} ON COLUMNS FROM [Adventure Works]`
}

func captureStatements(mode xmlatest.ServerKind) []captureStatement {
	all := []captureStatement{
		{name: "one-row", text: cellOf(mode, "x")},
		{name: "ascii64-300k", text: cellOf(mode, literal(1, 300_000, ascii64))},
		{name: "cjk-100k", text: cellOf(mode, literal(2, 100_000, cjk))},
	}
	if mode == xmlatest.Tabular {
		return append(all,
			captureStatement{name: "wide", text: wideDAX},
			captureStatement{name: "fault", text: `EVALUATE ROW("x", 1 +)`, fault: true},
			captureStatement{name: "random-doubles", text: `EVALUATE SELECTCOLUMNS(GENERATESERIES(1, 100000), "r", RAND())`, volatile: true},
		)
	}
	return append(all,
		captureStatement{name: "wide", text: wideMDX},
		captureStatement{name: "fault", text: `SELECT {[Measures].[Internet Sales Amount]} ON COLUMNS FROM`, fault: true},
	)
}

// blocks is what a walk of a message's compression data blocks found.
type blocks struct {
	count            int
	original         map[int]int // ORIGINAL_SIZE -> blocks
	compressedMin    int
	compressedMax    int
	smaller, larger  int // COMPRESSED_SIZE below and above ORIGINAL_SIZE
	equal            int // blocks whose two sizes are equal
	equalDecodes     int // of those, how many the LZ77 decoder reads to ORIGINAL_SIZE bytes
	equalDecodesSame int // and gives the block's own bytes
	padding          map[string]int
	trailing         map[string]int // bytes of a block the decoder did not read
	atFrameStart     int            // blocks whose header begins a sealed frame
	widestBlock      int            // the most bytes of a block on the wire, header included
	decoded          []byte
	err              string
}

// walk reads raw as [MS-SSAS] 2.1.4 blocks. A block of equal sizes is taken
// as stored, and tried through the decoder too.
func walk(raw []byte, frames []int) blocks {
	b := blocks{original: map[int]int{}, padding: map[string]int{}, trailing: map[string]int{}, compressedMin: -1}
	starts := map[int]bool{}
	at := 0
	for _, n := range frames {
		starts[at] = true
		at += n
	}
	for pos := 0; pos < len(raw); {
		if len(raw)-pos < 8 {
			b.err = fmt.Sprintf("%d bytes are left at offset %d, short of a block header", len(raw)-pos, pos)
			return b
		}
		orig := int(binary.LittleEndian.Uint32(raw[pos:]))
		comp := int(binary.LittleEndian.Uint32(raw[pos+4:]))
		if comp > len(raw)-pos-8 {
			b.err = fmt.Sprintf("block %d at offset %d says %d bytes of %d compressed, and %d are left", b.count+1, pos, orig, comp, len(raw)-pos-8)
			return b
		}
		if starts[pos] {
			b.atFrameStart++
		}
		body := raw[pos+8 : pos+8+comp]
		pos += 8 + comp
		b.count++
		b.original[orig]++
		b.widestBlock = max(b.widestBlock, comp+8)
		if b.compressedMin < 0 || comp < b.compressedMin {
			b.compressedMin = comp
		}
		b.compressedMax = max(b.compressedMax, comp)
		out, end, err := xmla.DecompressBlock(body, orig)
		switch {
		case comp == orig:
			b.equal++
			if err == nil {
				b.equalDecodes++
				if string(out) == string(body) {
					b.equalDecodesSame++
				}
			}
			b.decoded = append(b.decoded, body...)
			continue
		case comp < orig:
			b.smaller++
		default:
			b.larger++
		}
		if err != nil {
			b.err = fmt.Sprintf("block %d (%d bytes, %d compressed) does not decompress: %v at byte %d", b.count, orig, comp, err, end.Consumed)
			return b
		}
		b.decoded = append(b.decoded, out...)
		mask := uint32(1)<<end.FlagBitsLeft - 1
		switch bits := end.Flags & mask; {
		case end.FlagBitsLeft == 0:
			b.padding["the last flag word is full"]++
		case bits == mask:
			b.padding["unused flag bits all 1"]++
		case bits == 0:
			b.padding["unused flag bits all 0"]++
		default:
			b.padding["unused flag bits mixed"]++
		}
		rest := body[end.Consumed:]
		key := fmt.Sprintf("%d bytes", len(rest))
		if len(rest) > 0 && len(rest) <= 8 {
			key += " " + hex.EncodeToString(rest)
		}
		if end.FlagBitsLeft == 0 {
			key += " after a full flag word"
		}
		b.trailing[key]++
	}
	return b
}

func counts[K comparable](m map[K]int, most int) string {
	type kv struct {
		k K
		n int
	}
	var all []kv
	for k, n := range m {
		all = append(all, kv{k, n})
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].n != all[j].n {
			return all[i].n > all[j].n
		}
		return fmt.Sprint(all[i].k) < fmt.Sprint(all[j].k)
	})
	var parts []string
	for i, e := range all {
		if i == most {
			parts = append(parts, fmt.Sprintf("and %d more", len(all)-most))
			break
		}
		parts = append(parts, fmt.Sprintf("%v x%d", e.k, e.n))
	}
	return strings.Join(parts, "; ")
}

func (b blocks) String() string {
	var s strings.Builder
	largest := 0
	for size := range b.original {
		largest = max(largest, size)
	}
	fmt.Fprintf(&s, "  blocks: %d, decoded to %d bytes; largest ORIGINAL_SIZE %d; COMPRESSED_SIZE %d to %d; widest block with header %d\n",
		b.count, len(b.decoded), largest, b.compressedMin, b.compressedMax, b.widestBlock)
	fmt.Fprintf(&s, "  ORIGINAL_SIZE: %s\n", counts(b.original, 8))
	fmt.Fprintf(&s, "  compressed smaller: %d, equal: %d, larger: %d\n", b.smaller, b.equal, b.larger)
	if b.equal > 0 {
		fmt.Fprintf(&s, "  of the equal blocks the LZ77 decoder reads %d, and %d of those to the block's own bytes\n", b.equalDecodes, b.equalDecodesSame)
	}
	fmt.Fprintf(&s, "  padding: %s\n", counts(b.padding, 8))
	fmt.Fprintf(&s, "  not read by the decoder: %s\n", counts(b.trailing, 12))
	fmt.Fprintf(&s, "  blocks that begin a sealed frame: %d of %d\n", b.atFrameStart, b.count)
	if b.err != "" {
		fmt.Fprintf(&s, "  STOPPED: %s\n", b.err)
	}
	return s.String()
}

func digest(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8])
}

func optionBits(b byte) string { return fmt.Sprintf("0x%02x", b) }

// capture is one server mode's run.
type capture struct {
	t      *testing.T
	mode   xmlatest.ServerKind
	cfg    xmla.Config
	dir    string
	report *os.File
	frames []int             // plaintext sizes of the frames of the reply being read
	text   map[string][]byte // the text/xml reply to each statement
}

func (c *capture) say(format string, args ...any) {
	line := fmt.Sprintf(format, args...)
	c.t.Log(line)
	fmt.Fprintln(c.report, line)
}

func (c *capture) open() (*xmla.Conn, error) {
	cfg := c.cfg
	cfg.Trace = func(e xmla.TraceEvent) {
		if !e.Sent && e.Activity == xmla.ActivityStatement {
			c.frames = append(c.frames, len(e.Bytes))
		}
	}
	return xmla.Open(context.Background(), cfg)
}

// raw sends one statement and describes its reply.
func (c *capture) raw(conn *xmla.Conn, st captureStatement, arm string, keep bool) (xmla.RawReply, blocks, error) {
	c.frames = nil
	reply, err := xmla.Raw(conn, st.text, 10*time.Minute)
	if err != nil {
		c.say("- %s, %s: FAILED after %d bytes: %v", st.name, arm, len(reply.Unsealed), err)
		return reply, blocks{}, err
	}
	frameMax := 0
	for _, n := range c.frames {
		frameMax = max(frameMax, n)
	}
	c.say("- %s, %s: TYPE %q, OPTIONS %s, unsealed %d bytes (sha %s), on the wire %d bytes in %d DIME records, %d sealed frames of at most %d",
		st.name, arm, reply.Type, optionBits(reply.Options), len(reply.Unsealed), digest(reply.Unsealed), reply.Wire, reply.Records, len(c.frames), frameMax)
	var found blocks
	if strings.HasSuffix(reply.Type, "+xpress") {
		found = walk(reply.Unsealed, c.frames)
		c.say("%s", found.String())
		if text, ok := c.text[st.name]; ok && !st.volatile {
			if reply.Type == "application/xml+xpress" {
				c.say("  decoded sha %s; equal to the text/xml reply (%d bytes, sha %s): %v; unsealed size is %.2f%% of it",
					digest(found.decoded), len(text), digest(text), string(found.decoded) == string(text), 100*float64(len(reply.Unsealed))/float64(len(text)))
			} else {
				c.say("  decoded %d bytes (sha %s), begins %x; the text/xml reply is %d bytes; unsealed size is %.2f%% of it",
					len(found.decoded), digest(found.decoded), found.decoded[:min(16, len(found.decoded))], len(text), 100*float64(len(reply.Unsealed))/float64(len(text)))
			}
		}
		if keep {
			name := fmt.Sprintf("%s-%s-%s.bin", c.mode, st.name, strings.NewReplacer(" ", "-", ",", "").Replace(arm))
			if err := os.WriteFile(filepath.Join(c.dir, name), reply.Unsealed, 0o644); err != nil {
				c.t.Error(err)
			}
		}
	} else if reply.Type != "text/xml" {
		c.say("  begins %x; the text/xml reply is %d bytes", reply.Unsealed[:min(16, len(reply.Unsealed))], len(c.text[st.name]))
	}
	return reply, found, nil
}

func (c *capture) run() {
	t := c.t
	statements := captureStatements(c.mode)
	var logins []string
	xmla.SeeMessages(t, func(s xmla.Seen) {
		if s.Activity == xmla.ActivityLogin {
			logins = append(logins, fmt.Sprintf("%s/%s", s.Type, optionBits(s.Options)))
		}
	})
	loginsSeen := func(arm string) {
		c.say("- login replies, %s: %s", arm, strings.Join(logins, ", "))
		logins = nil
	}

	c.say("## %s", c.mode)
	c.say("")
	c.say("### Asking for nothing (0x00)")
	conn, err := c.open()
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	loginsSeen("0x00")
	usable := statements[:0:0]
	for _, st := range statements {
		reply, _, err := c.raw(conn, st, "0x00", false)
		if err != nil {
			_ = conn.Close()
			if conn, err = c.open(); err != nil {
				t.Fatalf("Open: %v", err)
			}
			logins = nil
			continue
		}
		c.text[st.name] = reply.Unsealed
		usable = append(usable, st)
	}
	_ = conn.Close()
	statements = usable

	for _, arm := range []struct {
		bits byte
		from int
	}{
		{xmla.RespXpress, xmla.FromTheFirstRecord}, {xmla.RespSX | xmla.RespXpress, xmla.FromTheFirstRecord}, {xmla.RespSX, xmla.FromTheFirstRecord},
		{xmla.RespXpress, xmla.AfterTheLogin}, {xmla.RespSX | xmla.RespXpress, xmla.AfterTheLogin},
		{xmla.RespSX | xmla.RespXpress, xmla.AfterTheSession}, {xmla.RespSX, xmla.AfterTheSession},
	} {
		name := optionBits(arm.bits) + []string{"", " after the login only", " once the session has begun"}[arm.from]
		// Binary XML is not read here, so its rowsets are reached only by the
		// arm that begins the session in text.
		brief := arm.from == xmla.AfterTheLogin
		c.say("")
		c.say("### Asking for %s", name)
		xmla.SetCaptureOptions(t, arm.bits, arm.from)
		conn, err := c.open()
		loginsSeen(name)
		if err != nil {
			c.say("- Open FAILED: %v", err)
			continue
		}
		for _, st := range statements {
			if brief && st.name != "wide" && st.name != "one-row" {
				continue
			}
			if _, _, err := c.raw(conn, st, name, !brief); err != nil {
				_ = conn.Close()
				if conn, err = c.open(); err != nil {
					c.say("- Open FAILED: %v", err)
					break
				}
				logins = nil
			}
		}
		_ = conn.Close()
	}

	// The server is said to keep no state of the negotiation: one connection
	// asks, does not ask, and asks again.
	c.say("")
	c.say("### One connection asking 0x10, then 0x00, then 0x10")
	bits := xmla.RespXpress
	xmla.SetCaptureOptions(t, 0, xmla.FromTheFirstRecord)
	if conn, err := c.open(); err != nil {
		c.say("- Open FAILED: %v", err)
	} else {
		logins = nil
		for _, b := range []byte{xmla.RespXpress, 0, xmla.RespXpress} {
			bits = b
			xmla.SetCaptureOptions(t, bits, xmla.FromTheFirstRecord)
			if _, _, err := c.raw(conn, statements[0], "this request "+optionBits(bits), false); err != nil {
				break
			}
		}
		_ = conn.Close()
	}

	// How a block ends: replies that differ by one literal character each,
	// so the last flag word stops at each bit in turn.
	c.say("")
	c.say("### A sweep of 70 one-row replies under 0x10, each one character longer")
	xmla.SetCaptureOptions(t, xmla.RespXpress, xmla.FromTheFirstRecord)
	if conn, err := c.open(); err != nil {
		c.say("- Open FAILED: %v", err)
	} else {
		logins = nil
		padding, trailing, types := map[string]int{}, map[string]int{}, map[string]int{}
		seed := literal(3, 200, ascii64)
		for n := 100; n < 170; n++ {
			c.frames = nil
			reply, err := xmla.Raw(conn, cellOf(c.mode, seed[:n]), time.Minute)
			if err != nil {
				c.say("- length %d FAILED: %v", n, err)
				break
			}
			types[reply.Type]++
			if !strings.HasSuffix(reply.Type, "+xpress") {
				continue
			}
			found := walk(reply.Unsealed, c.frames)
			if found.err != "" {
				c.say("- length %d: %s", n, found.err)
			}
			for k, v := range found.padding {
				padding[k] += v
			}
			for k, v := range found.trailing {
				trailing[k] += v
			}
		}
		c.say("- TYPE: %s", counts(types, 8))
		c.say("- padding: %s", counts(padding, 8))
		c.say("- not read by the decoder: %s", counts(trailing, 40))
		_ = conn.Close()
	}

	// The client itself, through the decode stage: the same rows?
	c.say("")
	c.say("### The client's rows under 0x10 against its rows under 0x00")
	for _, st := range statements {
		if st.volatile || st.fault {
			continue
		}
		read := func(bits byte) ([]xmla.Column, [][]xmla.Value, error) {
			xmla.SetCaptureOptions(t, bits, xmla.FromTheFirstRecord)
			conn, err := c.open()
			if err != nil {
				return nil, nil, err
			}
			defer conn.Close()
			rows, err := conn.Query(context.Background(), st.text)
			if err != nil {
				return nil, nil, err
			}
			cols := append([]xmla.Column(nil), rows.Columns()...)
			var all [][]xmla.Value
			for rows.Next() {
				all = append(all, append([]xmla.Value(nil), rows.Row()...))
			}
			return cols, all, rows.Err()
		}
		wantCols, want, err := read(0)
		if err != nil {
			c.say("- %s: text/xml FAILED: %v", st.name, err)
			continue
		}
		gotCols, got, err := read(xmla.RespXpress)
		if err != nil {
			c.say("- %s: compressed FAILED: %v", st.name, err)
			t.Errorf("%s: %v", st.name, err)
			continue
		}
		same := reflect.DeepEqual(gotCols, wantCols) && reflect.DeepEqual(got, want)
		c.say("- %s: %d columns and %d rows as text/xml, %d columns and %d rows compressed; the same: %v", st.name, len(wantCols), len(want), len(gotCols), len(got), same)
		if !same {
			t.Errorf("%s: the compressed rows differ from the text/xml rows", st.name)
		}
	}
	logins = nil
	c.say("")
}

func TestCaptureCompressedResponses(t *testing.T) {
	dir := os.Getenv("SCOOT_CAPTURE_DIR")
	if dir == "" {
		t.Skip("SCOOT_CAPTURE_DIR is not set")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, mode := range xmlatest.ServerKinds {
		srv, found, err := xmlatest.Live(mode)
		if err != nil {
			t.Fatal(err)
		}
		if !found {
			continue
		}
		t.Run(string(mode), func(t *testing.T) {
			report, err := os.Create(filepath.Join(dir, string(mode)+"-report.md"))
			if err != nil {
				t.Fatal(err)
			}
			defer report.Close()
			c := &capture{t: t, mode: mode, cfg: liveConfig(srv, srv.Database), dir: dir, report: report, text: map[string][]byte{}}
			c.run()
		})
	}
}

// The decode stage reads blocks the way walk does. Offline, on a message made
// here: two literal-only blocks and a stored one.
func TestCaptureWalkReadsBlocksMadeByHand(t *testing.T) {
	block := func(orig int, data []byte) []byte {
		out := binary.LittleEndian.AppendUint32(nil, uint32(orig))
		out = binary.LittleEndian.AppendUint32(out, uint32(len(data)))
		return append(out, data...)
	}
	// "abc" as three literals under a flag word whose unused bits are 1.
	lit := append([]byte{0xFF, 0xFF, 0xFF, 0x1F}, "abc"...)
	msg := append(block(3, lit), block(5, []byte("hello"))...)
	found := walk(msg, []int{len(msg)})
	if found.err != "" || string(found.decoded) != "abchello" || found.equal != 1 || found.larger != 1 || found.padding["unused flag bits all 1"] != 1 {
		t.Fatalf("walk: %+v", found)
	}
}
