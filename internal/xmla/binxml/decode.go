package binxml

import "strings"

// decode builds the tree of a document from what the scanner reads of it.
// The grammar and the rules are the scanner's; this only puts each item
// where it belongs.
func decode(document []byte) (*Document, error) {
	s := &scanner{in: input{doc: document}}
	if err := s.header(); err != nil {
		return nil, err
	}
	doc := &Document{Version: s.version, XMLDecl: s.xmlDecl}
	var open []*Element       // the elements that have not ended, outermost first
	var values *[]Value       // the values of the attribute being read, or nil
	var cdata strings.Builder // the chunks so far of the CDATA section being read
	add := func(n Node) {
		if len(open) == 0 {
			doc.Content = append(doc.Content, n)
			return
		}
		top := open[len(open)-1]
		top.Content = append(top.Content, n)
	}
	for {
		ev, err := s.next()
		if err != nil {
			return nil, err
		}
		switch ev.kind {
		case evElement:
			e := &Element{Name: ev.name}
			add(e)
			open = append(open, e)
		case evAttribute:
			top := open[len(open)-1]
			top.Attributes = append(top.Attributes, Attribute{Name: ev.name})
			values = &top.Attributes[len(top.Attributes)-1].Values
		case evEndAttributes:
			values = nil
		case evEndElement:
			open = open[:len(open)-1]
		case evValue:
			if values != nil {
				*values = append(*values, ev.value)
			} else {
				add(ev.value)
			}
		case evCData:
			cdata.WriteString(ev.text)
		case evCDataEnd:
			add(CData{Text: cdata.String()})
			cdata.Reset()
		case evComment:
			add(Comment{Text: ev.text})
		case evPI:
			add(PI{Target: ev.target, Data: ev.text})
		case evEnd:
			return doc, nil
		}
	}
}
