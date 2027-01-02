package xmlatest

// The SQL Server Browser side of the fake: it answers the instance lookup on
// port 2382 in the clear, with no login. The replies are the ones the Browser
// of SQL Server 2022 sent (the run log on prototype/xmla-instance-lookup).

import (
	"bufio"
	"encoding/xml"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"strconv"
	"strings"
	"testing"
)

// browserPort is fixed: a client asks no other port.
const browserPort = 2382

// BrowserReply is what the fake's Browser does with a lookup.
type BrowserReply int

const (
	// BrowserReplies answers as the Browser does: a row for the instance it
	// knows, and the schema with no row for any other name.
	BrowserReplies BrowserReply = iota
	// BrowserNotRunning leaves nothing listening on port 2382.
	BrowserNotRunning
	// BrowserNeverReplies reads the request and sends nothing.
	BrowserNeverReplies
	// BrowserHangsUp closes the socket in place of a reply.
	BrowserHangsUp
	// BrowserFaults answers with a soap:Fault.
	BrowserFaults
	// BrowserGarbage answers with a message that is not XML.
	BrowserGarbage
	// BrowserSendsNoRowset answers with XML that is not a rowset.
	BrowserSendsNoRowset
)

// Browser puts a SQL Server Browser beside a fake server.
type Browser struct {
	// Instance is the one name the Browser knows. It stands for the server.
	Instance string
	// Stopped is an instance that has been stopped: its row gives the port it
	// last had and state 1, and nothing listens on that port.
	Stopped bool
	// State, when set, is the state the row gives whatever the server does.
	State int
	// Port, when set, is the text the row gives as the port.
	Port  string
	Reply BrowserReply
}

// listenWithBrowser takes a loopback address whose port 2382 is free, and a
// port on it for the server. The Browser's port is fixed, so each fake with a
// Browser has an address of its own in 127.0.0.0/8.
func listenWithBrowser(tb testing.TB) (server, browser net.Listener) {
	tb.Helper()
	var err error
	for range 20 {
		host := fmt.Sprintf("127.%d.%d.%d", 1+rand.IntN(254), rand.IntN(256), 1+rand.IntN(254))
		browser, err = net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(browserPort)))
		if err != nil {
			continue
		}
		server, err = net.Listen("tcp", net.JoinHostPort(host, "0"))
		if err == nil {
			return server, browser
		}
		_ = browser.Close()
	}
	tb.Fatalf("xmlatest: no loopback address has port %d free: %v", browserPort, err)
	return nil, nil
}

// discover is a Discover request as the Browser reads it.
type discover struct {
	RequestType  string `xml:"Body>Discover>RequestType"`
	Restrictions struct {
		Instance *string `xml:"INSTANCE_NAME"`
	} `xml:"Body>Discover>Restrictions>RestrictionList"`
	Properties *struct {
		Any []struct {
			XMLName xml.Name
		} `xml:",any"`
	} `xml:"Body>Discover>Properties>PropertyList"`
}

// serveBrowser answers lookups until the client closes the socket: the
// Browser leaves it open after a reply.
func (s *Server) serveBrowser(conn net.Conn) {
	p := &peer{s: s, conn: conn, r: bufio.NewReader(conn)}
	for {
		body, err := p.read()
		if err != nil {
			return
		}
		var req discover
		// Anything but the one request the spec describes is hung up on.
		if xml.Unmarshal(body, &req) != nil || req.RequestType != "DISCOVER_INSTANCES" ||
			req.Properties == nil || len(req.Properties.Any) != 0 {
			return
		}
		s.count(func(st *Stats) { st.Lookups++ })
		reply := ""
		switch b := s.opts.Browser; {
		case b.Reply == BrowserNeverReplies:
			_, _ = io.Copy(io.Discard, p.r)
			return
		case b.Reply == BrowserHangsUp:
			return
		case b.Reply == BrowserGarbage:
			reply = "\x00\x01 this is not XML"
		case b.Reply == BrowserSendsNoRowset:
			reply = envelope("", "")
		case b.Reply == BrowserFaults, req.Restrictions.Instance == nil:
			reply = noInstanceName
		case strings.EqualFold(*req.Restrictions.Instance, b.Instance):
			port, state := strconv.Itoa(s.Port()), 4
			if b.Port != "" {
				port = b.Port
			}
			if b.Stopped {
				state = 1
			}
			if b.State != 0 {
				state = b.State
			}
			reply = instances(instanceRow(b.Instance, port, state))
			if e := s.opts.Expanding; e != nil && e.Reply == ExpandLookup {
				if p.sendData(expanding(strings.Replace(reply, "<row>", "<Padding>"+expandAt+"</Padding><row>", 1), e.Bytes)) != nil {
					return
				}
				continue
			}
		default:
			reply = instances("")
		}
		if p.write(reply, "") != nil {
			return
		}
	}
}

var noInstanceName = Fault(Error{0xC10C002E, "XML for Analysis parser: The INSTANCE_NAME restriction is required but is missing from the request."})

func instanceRow(name, port string, state int) string {
	return fmt.Sprintf("<row><INSTANCE_NAME>%s</INSTANCE_NAME><INSTANCE_PORT_NUMBER>%s</INSTANCE_PORT_NUMBER><INSTANCE_STATE>%d</INSTANCE_STATE></row>", name, port, state)
}

// instances is the DISCOVER_INSTANCES rowset around its rows. The namespace
// declarations the Browser adds for Microsoft's extensions are left out.
func instances(rows string) string {
	return envelope("", `<DiscoverResponse xmlns="urn:schemas-microsoft-com:xml-analysis"><return>`+
		`<root xmlns="urn:schemas-microsoft-com:xml-analysis:rowset" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xmlns:xsd="http://www.w3.org/2001/XMLSchema" xmlns:msxmla="http://schemas.microsoft.com/analysisservices/2003/xmla">`+
		`<xsd:schema targetNamespace="urn:schemas-microsoft-com:xml-analysis:rowset" xmlns:sql="urn:schemas-microsoft-com:xml-sql" elementFormDefault="qualified">`+
		`<xsd:element name="root"><xsd:complexType><xsd:sequence minOccurs="0" maxOccurs="unbounded"><xsd:element name="row" type="row"/></xsd:sequence></xsd:complexType></xsd:element>`+
		`<xsd:complexType name="row"><xsd:sequence>`+
		`<xsd:element sql:field="INSTANCE_NAME" name="INSTANCE_NAME" type="xsd:string" minOccurs="0"/>`+
		`<xsd:element sql:field="INSTANCE_PORT_NUMBER" name="INSTANCE_PORT_NUMBER" type="xsd:int" minOccurs="0"/>`+
		`<xsd:element sql:field="INSTANCE_STATE" name="INSTANCE_STATE" type="xsd:int" minOccurs="0"/>`+
		`</xsd:sequence></xsd:complexType></xsd:schema>`+rows+`</root></return></DiscoverResponse>`)
}
