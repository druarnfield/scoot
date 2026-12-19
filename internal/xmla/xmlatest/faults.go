package xmlatest

// The failures the fake serves, written by hand: most cannot be had from a
// server on request. Their form is the one SSAS 2022 was seen to send (the logs
// on prototype/xmla-fault-probe and prototype/xmla-read-only-account, and the
// recorded bad-syntax and late-error fixtures), without the Location element
// that some errors hold.

import (
	"strconv"
	"strings"
)

// Error is one Error element of a fault or of a Messages element.
type Error struct {
	Code        uint32
	Description string
}

func (e Error) xml() string {
	return `<Error ErrorCode="` + strconv.FormatUint(uint64(e.Code), 10) + `" Description="` + escapeText(e.Description) +
		`" Source="Microsoft Analysis Services" HelpFile=""/>`
}

// Fault is a whole reply that is a soap:Fault. As SSAS does, it repeats the
// last error in faultcode and faultstring.
func Fault(errs ...Error) string {
	var detail strings.Builder
	var last Error
	for _, e := range errs {
		detail.WriteString(e.xml())
		last = e
	}
	return envelope("", `<soap:Fault xmlns="http://schemas.xmlsoap.org/soap/envelope/"><faultcode>XMLAnalysisError.0x`+
		strconv.FormatUint(uint64(last.Code), 16)+`</faultcode><faultstring>`+escapeText(last.Description)+
		`</faultstring><detail>`+detail.String()+`</detail></soap:Fault>`)
}

// Exception is how SSAS reports an error in a reply it has begun: an empty
// Exception element, then Messages with the errors.
func Exception(errs ...Error) string {
	var b strings.Builder
	for _, e := range errs {
		b.WriteString(e.xml())
	}
	return `<Exception xmlns="urn:schemas-microsoft-com:xml-analysis:exception"/>` + Messages(b.String())
}

// Messages is a Messages element around the elements given.
func Messages(elements string) string {
	return `<Messages xmlns="urn:schemas-microsoft-com:xml-analysis:exception">` + elements + `</Messages>`
}

// AfterRows puts elements after the last row of a Rowset's document, inside
// its root. The document still closes normally.
func AfterRows(document, elements string) string {
	return strings.Replace(document, "</root>", elements+"</root>", 1)
}
