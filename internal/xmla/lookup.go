package xmla

// The instance lookup: one Discover of DISCOVER_INSTANCES, sent in the clear
// and with no login to the SQL Server Browser, which answers with the port an
// instance listens on ([MS-SSAS] note 395).

import (
	"context"
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"
)

// browserPort is the SQL Server Browser's TCP port for Analysis Services. It
// cannot be configured on the server.
const browserPort = 2382

// Instance is what the SQL Server Browser said of a named instance.
type Instance struct {
	Name string // as the Browser writes it
	Port int
	// State is 4 for a running instance and 1 for a stopped one, whose port
	// is the last it had. No other state has been seen.
	State int
}

// lookupInstance asks the Browser at addr for cfg.Instance, on a socket of
// its own. The Browser leaves the socket open after its reply, so the client
// closes it.
func lookupInstance(ctx context.Context, cfg Config, addr string) (*Instance, error) {
	var found *Instance
	c, err := connect(ctx, cfg, addr, ActivityLookup, func(c *Conn) (err error) {
		found, err = c.discoverInstance(cfg.Instance)
		return err
	})
	if err != nil {
		return nil, err
	}
	_ = c.nc.Close()
	return found, nil
}

// discoverInstance sends the request and reads the reply. No byte-order mark
// precedes the request.
func (c *Conn) discoverInstance(name string) (*Instance, error) {
	var escaped strings.Builder
	_ = xml.EscapeText(&escaped, []byte(name))
	err := c.send([]byte(`<Envelope xmlns="http://schemas.xmlsoap.org/soap/envelope/"><Body><Discover xmlns="` + nsXMLA + `">` +
		`<RequestType>DISCOVER_INSTANCES</RequestType>` +
		`<Restrictions><RestrictionList><INSTANCE_NAME>` + escaped.String() + `</INSTANCE_NAME></RestrictionList></Restrictions>` +
		`<Properties><PropertyList/></Properties></Discover></Body></Envelope>`))
	if err != nil {
		return nil, err
	}
	r, err := c.receive()
	if err != nil {
		return nil, err
	}
	var reply lookupReply
	if err := xml.NewDecoder(r).Decode(&reply); err != nil {
		return nil, xmlError(err)
	}
	return reply.find(name)
}

// lookupReply is the Browser's answer: the DISCOVER_INSTANCES rowset, or a
// fault in its place.
type lookupReply struct {
	Fault *struct {
		Reason string        `xml:"faultstring"`
		Errors []serverError `xml:"detail>Error"`
	} `xml:"Body>Fault"`
	Root *struct {
		Schema *struct{}     `xml:"http://www.w3.org/2001/XMLSchema schema"`
		Errors []serverError `xml:"Messages>Error"`
		Rows   []struct {
			Name  string `xml:"INSTANCE_NAME"`
			Port  string `xml:"INSTANCE_PORT_NUMBER"`
			State string `xml:"INSTANCE_STATE"`
		} `xml:"row"`
	} `xml:"Body>DiscoverResponse>return>root"`
}

type serverError struct {
	Code        string `xml:"ErrorCode,attr"`
	Description string `xml:"Description,attr"`
}

// find returns the row for name, which matches without regard to case. The
// state is kept and not acted on: only 1 and 4 have been seen, so the connect
// is tried whatever it says.
func (l *lookupReply) find(name string) (*Instance, error) {
	if l.Fault != nil {
		return nil, browserRefusal(name, l.Fault.Reason, l.Fault.Errors)
	}
	if l.Root != nil && len(l.Root.Errors) > 0 {
		return nil, browserRefusal(name, "", l.Root.Errors)
	}
	if l.Root == nil || l.Root.Schema == nil {
		return nil, responseError("look up instance %s: the SQL Server Browser's reply is not a rowset", name)
	}
	for _, row := range l.Root.Rows {
		if !strings.EqualFold(row.Name, name) {
			continue
		}
		port, err := strconv.Atoi(strings.TrimSpace(row.Port))
		if err != nil || !isPort(port) {
			return nil, responseError("look up instance %s: the SQL Server Browser gives port %q, which is not a TCP port", name, row.Port)
		}
		found := &Instance{Name: row.Name, Port: port}
		// The schema lets a row leave the state out, and the connect does not
		// need it.
		if row.State != "" {
			if found.State, err = strconv.Atoi(strings.TrimSpace(row.State)); err != nil {
				return nil, responseError("look up instance %s: the SQL Server Browser gives state %q, which is not a number", name, row.State)
			}
		}
		return found, nil
	}
	return nil, &Error{Kind: Refused, text: fmt.Sprintf("the SQL Server Browser knows no Analysis Services instance named %s", name)}
}

// browserRefusal is the error for a Browser that answered with one of its own.
func browserRefusal(name, reason string, errs []serverError) *Error {
	e := &Error{Kind: Refused, Message: reason}
	if len(errs) > 0 {
		e.Code, e.Message = errs[0].Code, errs[0].Description
		// The wire has the code in decimal; it is documented in hex.
		if n, err := strconv.ParseUint(e.Code, 10, 32); err == nil {
			e.Code = fmt.Sprintf("0x%08X", n)
		}
	}
	e.text = fmt.Sprintf("look up instance %s: the SQL Server Browser refused: %s %s", name, e.Code, e.Message)
	return e
}
