package xmla

// Ticket #573: the dumps the relay of _adomd kept of ADOMD.NET's
// connections, read offline. For every connection of every scenario under
// WIRE_DIR it lists each message either way (its DIME records, OPTIONS
// bytes, TYPE and sizes) and what the message holds where it can be read:
// text XML as it is, compressed and binary XML decoded. A report a scenario
// is written under WIRE_OUT.

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"unicode/utf8"
)

type wireRecord struct {
	flags   byte
	options []byte
	id      []byte
	data    int
}

type wireMessage struct {
	toServer bool
	at       float64 // seconds since the relay began, of its first byte
	end      float64 // of its last
	offset   int
	typ      string
	records  []wireRecord
	body     []byte
	cut      bool // the stream ended inside it
}

// wireChunks maps an offset in one direction's stream to when it passed.
type wireChunks struct {
	ends  []int
	times []float64
}

func (c *wireChunks) at(offset int) float64 {
	i := sort.SearchInts(c.ends, offset+1)
	if i >= len(c.times) {
		if len(c.times) == 0 {
			return 0
		}
		return c.times[len(c.times)-1]
	}
	return c.times[i]
}

func wireParse(stream []byte, toServer bool, chunks *wireChunks) (out []wireMessage, note string) {
	off := 0
	var cur *wireMessage
	for off < len(stream) {
		if len(stream)-off < dimeHeaderLen {
			return out, fmt.Sprintf("%d bytes are left at offset %d, less than a record's header", len(stream)-off, off)
		}
		h := stream[off:]
		if v := h[0] >> 3; v != dimeVersion {
			return out, fmt.Sprintf("offset %d is not a DIME record (version %d): % x", off, v, h[:min(len(h), 16)])
		}
		optionsLen, idLen, typeLen := int(binary.BigEndian.Uint16(h[2:])), int(binary.BigEndian.Uint16(h[4:])), int(binary.BigEndian.Uint16(h[6:]))
		dataLen := int(binary.BigEndian.Uint32(h[8:]))
		p := off + dimeHeaderLen
		need := optionsLen + dimePadding(optionsLen) + idLen + dimePadding(idLen) + typeLen + dimePadding(typeLen)
		if p+need > len(stream) {
			return out, fmt.Sprintf("the stream ends inside a record's fields at offset %d", off)
		}
		rec := wireRecord{flags: h[0] & 7, options: stream[p : p+optionsLen], data: dataLen}
		p += optionsLen + dimePadding(optionsLen)
		rec.id = stream[p : p+idLen]
		p += idLen + dimePadding(idLen)
		typ := string(stream[p : p+typeLen])
		p += typeLen + dimePadding(typeLen)
		if rec.flags&4 != 0 || cur == nil {
			out = append(out, wireMessage{toServer: toServer, at: chunks.at(off), offset: off, typ: typ})
			cur = &out[len(out)-1]
		}
		cur.records = append(cur.records, rec)
		end := min(p+dataLen, len(stream))
		cur.body = append(cur.body, stream[p:end]...)
		cur.end = chunks.at(end - 1)
		if p+dataLen > len(stream) {
			cur.cut = true
			return out, fmt.Sprintf("the stream ends inside a record's data: %d of %d bytes", len(stream)-p, dataLen)
		}
		off = p + dataLen + dimePadding(dataLen%4)
		if rec.flags&2 != 0 {
			cur = nil
		}
	}
	return out, ""
}

// wireFrames reads a body as the sealed frames of [MS-SSAS] 2.1.2.1: a
// data size and a token size, the data, the token. It reports whether the
// whole body is such frames.
func wireFrames(body []byte) (data []byte, frames, tokenBytes int, ok bool) {
	off := 0
	for off < len(body) {
		if len(body)-off < frameHeaderLen {
			return nil, 0, 0, false
		}
		d, t := int(binary.LittleEndian.Uint16(body[off:])), int(binary.LittleEndian.Uint16(body[off+2:]))
		if off+frameHeaderLen+d+t > len(body) || d == 0 && t == 0 {
			return nil, 0, 0, false
		}
		data = append(data, body[off+frameHeaderLen:off+frameHeaderLen+d]...)
		frames++
		tokenBytes += t
		off += frameHeaderLen + d + t
	}
	return data, frames, tokenBytes, frames > 0
}

// wireTokens finds a login token: the reports give its length, the raw
// dumps keep it.
var wireTokens = regexp.MustCompile(`(?s)<SspiHandshake>(.*?)</SspiHandshake>`)

func wireLooksXML(b []byte) bool {
	t := bytes.TrimLeft(b, "\xef\xbb\xbf \r\n\t")
	return len(t) > 0 && t[0] == '<' && utf8.Valid(b[:min(len(b), 4096)])
}

// wireBinary walks a binary XML document to its end. It gives the document
// as text, as far as limit characters, and what it held.
func wireBinary(doc []byte, limit int) (text string, stats string, err error) {
	r := newBinReader(bytes.NewReader(doc))
	var b strings.Builder
	write := func(s string) {
		if b.Len() < limit {
			b.WriteString(s)
		}
	}
	var stack []string
	open := false // a start tag is not yet closed
	elements := 0
	firstName, lastName, lastNames := int64(-1), int64(-1), 0
	for {
		k, e := r.Next()
		if n := len(r.names) + len(r.qnames); n != lastNames {
			if firstName < 0 {
				firstName = r.off
			}
			lastName, lastNames = r.off, n
		}
		if e != nil {
			err = e
			break
		}
		if k == binEOF {
			break
		}
		qname := func() string {
			if r.Name.Prefix != "" {
				return r.Name.Prefix + ":" + r.Name.Local
			}
			return r.Name.Local
		}
		switch k {
		case binStart:
			if open {
				write(">")
			}
			elements++
			name := qname()
			stack = append(stack, name)
			write("<" + name)
			open = true
		case binAttr:
			write(" " + qname() + "=")
		case binEndAttrs:
		case binValue, binCData:
			v := atomText(&r.Atom)
			if r.inAttrs {
				write(`"` + v + `"`)
			} else {
				if open {
					write(">")
					open = false
				}
				write("{" + bxTokenName(r.Atom.Type) + "}" + v)
			}
		case binEnd:
			if open {
				write("/>")
				open = false
			} else if len(stack) > 0 {
				write("</" + stack[len(stack)-1] + ">")
			}
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}
	}
	var tokens []string
	for t, n := range r.Seen.Tokens {
		if n > 0 {
			tokens = append(tokens, fmt.Sprintf("%s %d", bxTokenName(byte(t)), n))
		}
	}
	stats = fmt.Sprintf("binary XML version %d, declaration %q; %d elements; name definitions %d, qname definitions %d (the first at byte %d, the last at byte %d of %d); flushes %d; extensions %v; tokens: %s",
		r.Seen.Version, r.Seen.XMLDecl, elements, r.Seen.Names, r.Seen.QNames, firstName, lastName, len(doc), r.Seen.Flushes, r.Seen.Extension, strings.Join(tokens, ", "))
	text = b.String()
	if b.Len() >= limit {
		text += " …"
	}
	return text, stats, err
}

// wireDescribe says what a message's body is, and shows it.
func wireDescribe(m *wireMessage, limit int) string {
	var b strings.Builder
	body := m.body
	if data, frames, tokens, ok := wireFrames(body); ok && !wireLooksXML(body) {
		fmt.Fprintf(&b, "- framed: %d frames, %d bytes of data, %d bytes of tokens\n", frames, len(data), tokens)
		body = data
	}
	show := func(text string) {
		text = wireTokens.ReplaceAllStringFunc(text, func(m string) string {
			sub := wireTokens.FindStringSubmatch(m)
			return fmt.Sprintf("<SspiHandshake>(a token of %d characters, left out)</SspiHandshake>", len(sub[1]))
		})
		if len(text) > limit {
			text = text[:limit] + " …"
		}
		b.WriteString("\n```\n" + strings.ToValidUTF8(text, "?") + "\n```\n")
	}
	decoded := body
	if strings.HasSuffix(m.typ, "+xpress") {
		plain, err := io.ReadAll(&xpressReader{r: bytes.NewReader(body)})
		if err != nil {
			fmt.Fprintf(&b, "- does not decompress: %v; the first bytes: % x\n", err, body[:min(len(body), 48)])
			return b.String()
		}
		fmt.Fprintf(&b, "- decompresses: %d bytes to %d\n", len(body), len(plain))
		decoded = plain
	}
	switch {
	case strings.HasPrefix(m.typ, typeSX):
		text, stats, err := wireBinary(decoded, limit)
		if err != nil {
			fmt.Fprintf(&b, "- the binary XML reader stopped: %v\n", err)
		}
		fmt.Fprintf(&b, "- %s\n", stats)
		show(text)
	case wireLooksXML(decoded):
		fmt.Fprintf(&b, "- text XML, %d bytes\n", len(decoded))
		show(string(decoded))
	default:
		strs := wirePrintable(decoded)
		fmt.Fprintf(&b, "- not readable as its type says: %d bytes, the first: % x\n", len(decoded), decoded[:min(len(decoded), 64)])
		if strs != "" {
			fmt.Fprintf(&b, "- printable runs in it: %s\n", strs)
		}
	}
	return b.String()
}

// wirePrintable gives the runs of printable ASCII, and of UTF-16 ASCII, of
// 6 characters or more in the first 4 KiB.
func wirePrintable(b []byte) string {
	b = b[:min(len(b), 4096)]
	var runs []string
	for _, step := range []int{1, 2} {
		var run []byte
		flush := func() {
			if len(run) >= 6 && len(runs) < 12 {
				runs = append(runs, fmt.Sprintf("%q", run))
			}
			run = nil
		}
		for i := 0; i+step <= len(b); i += step {
			if c := b[i]; c >= 0x20 && c < 0x7f && (step == 1 || b[i+1] == 0) {
				run = append(run, c)
			} else {
				flush()
			}
		}
		flush()
	}
	return strings.Join(runs, " ")
}

func TestWireDumps(t *testing.T) {
	dir, out := os.Getenv("WIRE_DIR"), os.Getenv("WIRE_OUT")
	if dir == "" || out == "" {
		t.Skip("WIRE_DIR and WIRE_OUT are not both set")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	only := os.Getenv("WIRE_ONLY")
	scenarios, _ := filepath.Glob(filepath.Join(dir, "*", "about.txt"))
	sort.Strings(scenarios)
	index, err := os.Create(filepath.Join(out, "index.md"))
	if err != nil {
		t.Fatal(err)
	}
	defer index.Close()
	fmt.Fprintln(index, "| scenario | connections | messages to the server | to the client | bytes to the server | to the client | OPTIONS sent | OPTIONS received | types received | records to the client, most data in one |")
	fmt.Fprintln(index, "|---|---|---|---|---|---|---|---|---|---|")
	for _, about := range scenarios {
		sdir := filepath.Dir(about)
		name := filepath.Base(sdir)
		if only != "" && !strings.Contains(name, only) {
			continue
		}
		var b strings.Builder
		fmt.Fprintf(&b, "# %s\n\n", name)
		if text, err := os.ReadFile(about); err == nil {
			fmt.Fprintf(&b, "%s\n", strings.TrimSpace(strings.TrimPrefix(string(text), "\ufeff")))
		}
		if text, err := os.ReadFile(filepath.Join(sdir, "client.txt")); err == nil {
			fmt.Fprintf(&b, "\nWhat the client said:\n\n```\n%s\n```\n", strings.TrimSpace(strings.TrimPrefix(string(text), "\ufeff")))
		}
		conns, _ := filepath.Glob(filepath.Join(sdir, "conn-*.c2s.bin"))
		sort.Strings(conns)
		var nOut, nIn, bytesOut, bytesIn, mostData int
		optionsOut, optionsIn, typesIn := map[string]int{}, map[string]int{}, map[string]int{}
		for _, c2sFile := range conns {
			base := strings.TrimSuffix(c2sFile, ".c2s.bin")
			c2s, _ := os.ReadFile(c2sFile)
			s2c, _ := os.ReadFile(base + ".s2c.bin")
			bytesOut += len(c2s)
			bytesIn += len(s2c)
			var chunksOut, chunksIn wireChunks
			if f, err := os.Open(base + ".log"); err == nil {
				sc := bufio.NewScanner(f)
				var offOut, offIn int
				for sc.Scan() {
					var ns int64
					var direction string
					var n int
					if _, err := fmt.Sscan(sc.Text(), &ns, &direction, &n); err != nil {
						continue
					}
					if direction == "c2s" {
						offOut += n
						chunksOut.ends, chunksOut.times = append(chunksOut.ends, offOut), append(chunksOut.times, float64(ns)/1e9)
					} else {
						offIn += n
						chunksIn.ends, chunksIn.times = append(chunksIn.ends, offIn), append(chunksIn.times, float64(ns)/1e9)
					}
				}
				f.Close()
			}
			sent, noteOut := wireParse(c2s, true, &chunksOut)
			received, noteIn := wireParse(s2c, false, &chunksIn)
			all := append(append([]wireMessage(nil), sent...), received...)
			sort.SliceStable(all, func(i, j int) bool { return all[i].at < all[j].at })
			fmt.Fprintf(&b, "\n## %s: %d bytes to the server in %d messages, %d bytes to the client in %d messages\n", filepath.Base(base), len(c2s), len(sent), len(s2c), len(received))
			if noteOut != "" {
				fmt.Fprintf(&b, "\nTo the server: %s.\n", noteOut)
			}
			if noteIn != "" {
				fmt.Fprintf(&b, "\nTo the client: %s.\n", noteIn)
			}
			start := 0.0
			if len(all) > 0 {
				start = all[0].at
			}
			for i := range all {
				m := &all[i]
				who := "client to server"
				if !m.toServer {
					who = "server to client"
					nIn++
				} else {
					nOut++
				}
				opts := map[string]int{}
				var order []string
				least, most := -1, 0
				for _, r := range m.records {
					o := fmt.Sprintf("% x", r.options)
					if opts[o] == 0 {
						order = append(order, o)
					}
					opts[o]++
					if least < 0 || r.data < least {
						least = r.data
					}
					most = max(most, r.data)
					if m.toServer {
						optionsOut[o]++
					} else {
						optionsIn[o]++
					}
				}
				if !m.toServer {
					typesIn[m.typ]++
					mostData = max(mostData, most)
				}
				var optionList []string
				for _, o := range order {
					optionList = append(optionList, fmt.Sprintf("`%s` ×%d", o, opts[o]))
				}
				fmt.Fprintf(&b, "\n### %d. %s, at %.3f s (to %.3f s)\n\n", i+1, who, m.at-start, m.end-start)
				fmt.Fprintf(&b, "- TYPE `%s`; %d records, data of %d to %d bytes, %d in all; flags of the first %03b, of the last %03b; an ID of %d bytes\n", m.typ, len(m.records), least, most, len(m.body),
					m.records[0].flags, m.records[len(m.records)-1].flags, len(m.records[0].id))
				fmt.Fprintf(&b, "- OPTIONS: %s\n", strings.Join(optionList, ", "))
				if m.cut {
					fmt.Fprintf(&b, "- the stream ends inside this message\n")
				}
				limit := 1500
				if m.toServer {
					limit = 8000
				}
				b.WriteString(wireDescribe(m, limit))
			}
		}
		if err := os.WriteFile(filepath.Join(out, name+".md"), []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		keys := func(m map[string]int) string {
			var k []string
			for s, n := range m {
				k = append(k, fmt.Sprintf("`%s` ×%d", s, n))
			}
			sort.Strings(k)
			return strings.Join(k, ", ")
		}
		fmt.Fprintf(index, "| %s | %d | %d | %d | %d | %d | %s | %s | %s | %d |\n", name, len(conns), nOut, nIn, bytesOut, bytesIn, keys(optionsOut), keys(optionsIn), keys(typesIn), mostData)
	}
}
