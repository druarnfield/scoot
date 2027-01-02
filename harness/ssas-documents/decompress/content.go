package decompress

import (
	"fmt"
	"strings"
)

// rng is xorshift64*, written out here so that the bytes it gives are the
// same on every machine and under every version of Go.
type rng uint64

func (r *rng) next() uint64 {
	x := uint64(*r)
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	*r = rng(x)
	return x * 2685821657736338717
}

// noise returns n bytes with no pattern a compressor can use.
func noise(n int, seed uint64) []byte {
	r := rng(seed*0x9E3779B97F4A7C15 + 1)
	p := make([]byte, n)
	for i := range p {
		p[i] = byte(r.next() >> 56)
	}
	return p
}

var words = strings.Fields(`Adventure Works Sales Amount Internet Reseller
	Customer Geography Product Category Subcategory Date Calendar Fiscal Year
	Quarter Month Promotion Currency Territory Employee Department Measures
	Order Quantity Freight Cost Gross Profit Margin Tax Discount Unit Price`)

// text returns n bytes shaped like the rowsets the protocol carries: tags
// that repeat, with names and numbers between them that do not.
func text(n int, seed uint64) []byte {
	r := rng(seed*0x9E3779B97F4A7C15 + 7)
	var sb strings.Builder
	sb.WriteString(`<root xmlns="urn:schemas-microsoft-com:xml-analysis:rowset">`)
	for sb.Len() < n {
		w := func() string { return words[r.next()>>33%uint64(len(words))] }
		fmt.Fprintf(&sb, "<row><CATALOG_NAME>%s %s</CATALOG_NAME><CUBE_NAME>%s</CUBE_NAME><VALUE>%d</VALUE></row>\r\n",
			w(), w(), w(), r.next()>>40)
	}
	return []byte(sb.String()[:n])
}

// soapRequest is the client's authentication request of [MS-SSAS] 4.1.2,
// the 316 bytes its DIME record carries as DATA, with one change.
//
// The text of the SspiHandshake element is made up. The document has a login
// token there, which names a real domain and a workstation; the repository
// that holds the cases allows made-up names only and no login token. In its
// place is the word "MadeUpWord" over and over, cut to the token's 76
// characters and ending in the same one "=" of padding, so that it is plainly
// not a token and the request is still 316 bytes. Every other byte is as the
// document has it.
const soapRequest = "\xEF\xBB\xBF" +
	"<Envelope xmlns=\"http://schemas.xmlsoap.org/soap/envelope/\">\r\n" +
	"  <Body>\r\n" +
	"    <Authenticate xmlns=\"http://schemas.microsoft.com/analysisservices/2003/ext\">\r\n" +
	"      <SspiHandshake>MadeUpWordMadeUpWordMadeUpWordMadeUpWordMadeUpWordMadeUpWordMadeUpWordMadeU=</SspiHandshake>\r\n" +
	"    </Authenticate>\r\n" +
	"  </Body>\r\n" +
	"</Envelope>"
