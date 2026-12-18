// Throughput of Go XML tokenizers on a synthetic XMLA rowset shaped like the
// fork's measured case: 30 columns, about 8 KiB per row, ~100 MiB in all.
package main

import (
	"bufio"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"time"
)

var short bool

func makeDoc(rows int) []byte {
	var b bytes.Buffer
	b.WriteString(`<?xml version="1.0"?><soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><ExecuteResponse xmlns="urn:schemas-microsoft-com:xml-analysis"><return><root xmlns="urn:schemas-microsoft-com:xml-analysis:rowset" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xmlns:xsd="http://www.w3.org/2001/XMLSchema">`)
	b.WriteString(`<xsd:schema><xsd:complexType name="row"><xsd:sequence>`)
	names := make([]string, 30)
	for c := range names {
		// MDX tabular column names come back long and _xHHHH_-encoded.
		if short {
			names[c] = fmt.Sprintf("Table_x005B_Column%02d_x005D_", c)
			b.WriteString(`<xsd:element minOccurs="0" name="` + names[c] + `" type="xsd:string"/>`)
			continue
		}
		names[c] = fmt.Sprintf("_x005B_Dimension_x0020_Name_x0020_%02d_x005D_._x005B_Hierarchy_x0020_Name_x005D_._x005B_Level_x0020_%02d_x005D_._x005B_MEMBER_CAPTION_x005D_", c, c)
		b.WriteString(`<xsd:element minOccurs="0" name="` + names[c] + `" type="xsd:string"/>`)
	}
	b.WriteString(`</xsd:sequence></xsd:complexType></xsd:schema>`)
	for r := 0; r < rows; r++ {
		b.WriteString("<row>")
		for c, n := range names {
			b.WriteString("<" + n)
			if c >= 20 {
				b.WriteString(` xsi:type="xsd:double"`)
			}
			b.WriteString(">")
			if c >= 20 {
				fmt.Fprintf(&b, "%d.%06d", r*31+c, r%999999)
			} else {
				fmt.Fprintf(&b, "Member caption &amp; text %d-%d", r%977, c)
			}
			b.WriteString("</" + n + ">")
		}
		b.WriteString("</row>")
	}
	b.WriteString(`</root></return></ExecuteResponse></soap:Body></soap:Envelope>`)
	return b.Bytes()
}

// Rows counts rows and cells via Decoder.Token (namespace-resolving).
func viaToken(r io.Reader, raw bool) (rows, cells int) {
	d := xml.NewDecoder(r)
	depth, rowDepth := 0, -1
	for {
		var t xml.Token
		var err error
		if raw {
			t, err = d.RawToken()
		} else {
			t, err = d.Token()
		}
		if err == io.EOF {
			return
		}
		if err != nil {
			panic(err)
		}
		switch e := t.(type) {
		case xml.StartElement:
			if rowDepth < 0 && e.Name.Local == "row" {
				rowDepth = depth
			} else if rowDepth >= 0 && depth == rowDepth+1 {
				cells++
			}
			depth++
		case xml.EndElement:
			depth--
			if depth == rowDepth {
				rows++
				rowDepth = -1
			}
		case xml.CharData:
			_ = e
		}
	}
}

// viaScan is a minimal hand-rolled scanner: find '<', read the name, take the
// text up to the next '<'. No entities, no comments: a lower bound on cost.
func viaScan(r io.Reader) (rows, cells int) {
	br := bufio.NewReaderSize(r, 1<<16)
	depth, rowDepth := 0, -1
	for {
		if _, err := br.ReadSlice('<'); err == io.EOF {
			return
		}
		tag, err := br.ReadSlice('>')
		if err != nil {
			panic(err)
		}
		if len(tag) > 0 && (tag[0] == '?' || tag[0] == '!') {
			continue
		}
		closing := tag[0] == '/'
		self := len(tag) > 1 && tag[len(tag)-2] == '/'
		end := bytes.IndexAny(tag, " />")
		if closing {
			end = bytes.IndexAny(tag[1:], " >") + 1
		}
		name := tag[:end]
		if closing {
			depth--
			if depth == rowDepth {
				rows++
				rowDepth = -1
			}
			continue
		}
		if self {
			continue
		}
		local := name
		if i := bytes.LastIndexByte(name, ':'); i >= 0 {
			local = name[i+1:]
		}
		if rowDepth < 0 && string(local) == "row" {
			rowDepth = depth
		} else if rowDepth >= 0 && depth == rowDepth+1 {
			cells++
		}
		depth++
	}
}

// viaScanValues is viaScan plus the work a real row reader does per cell:
// copy the value out as a string and decode entities when there are any.
func viaScanValues(r io.Reader) (rows, cells int) {
	br := bufio.NewReaderSize(r, 1<<16)
	depth, rowDepth := 0, -1
	var sink int
	for {
		text, err := br.ReadSlice('<')
		if err == io.EOF {
			return
		}
		if rowDepth >= 0 && len(text) > 1 {
			v := string(text[:len(text)-1])
			if strings.IndexByte(v, '&') >= 0 {
				v = entities.Replace(v)
			}
			sink += len(v)
		}
		tag, err := br.ReadSlice('>')
		if err != nil {
			panic(err)
		}
		if len(tag) > 0 && (tag[0] == '?' || tag[0] == '!') {
			continue
		}
		closing := tag[0] == '/'
		self := len(tag) > 1 && tag[len(tag)-2] == '/'
		end := bytes.IndexAny(tag, " />")
		if closing {
			end = bytes.IndexAny(tag[1:], " >") + 1
		}
		name := tag[:end]
		if closing {
			depth--
			if depth == rowDepth {
				rows++
				rowDepth = -1
			}
			continue
		}
		if self {
			continue
		}
		local := name
		if i := bytes.LastIndexByte(name, ':'); i >= 0 {
			local = name[i+1:]
		}
		if rowDepth < 0 && string(local) == "row" {
			rowDepth = depth
		} else if rowDepth >= 0 && depth == rowDepth+1 {
			cells++
		}
		depth++
	}
}

var entities = strings.NewReplacer("&amp;", "&", "&lt;", "<", "&gt;", ">", "&quot;", "\"", "&apos;", "'")

func run(label string, doc []byte, f func(io.Reader) (int, int)) {
	runtime.GC()
	var ms0, ms1 runtime.MemStats
	runtime.ReadMemStats(&ms0)
	start := time.Now()
	rows, cells := f(bytes.NewReader(doc))
	el := time.Since(start)
	runtime.ReadMemStats(&ms1)
	mb := float64(len(doc)) / (1 << 20)
	fmt.Printf("%-34s %6.0f MiB  %7.2f s  %6.0f MiB/s  rows=%d cells=%d  alloc=%.0f MiB\n",
		label, mb, el.Seconds(), mb/el.Seconds(), rows, cells, float64(ms1.TotalAlloc-ms0.TotalAlloc)/(1<<20))
}

func main() {
	rows := 12864
	if len(os.Args) > 1 {
		fmt.Sscan(os.Args[1], &rows)
	}
	short = len(os.Args) > 2 && os.Args[2] == "short"
	doc := makeDoc(rows)
	fmt.Println(runtime.Version(), strings.Repeat("-", 20))
	run("encoding/xml Decoder.Token", doc, func(r io.Reader) (int, int) { return viaToken(r, false) })
	run("encoding/xml Decoder.RawToken", doc, func(r io.Reader) (int, int) { return viaToken(r, true) })
	run("hand-rolled bufio scanner", doc, viaScan)
	run("hand-rolled, values copied", doc, viaScanValues)
}
