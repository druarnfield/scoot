package binxml

import "strings"

// decode builds the tree of a document from what the scanner reads of it.
// The grammar and the rules are the scanner's; this only puts each item
// where it belongs.
func decode(document []byte) (*Document, error) {
	return decodeFrom(&scanner{in: input{doc: document}})
}

// decodeFrom builds the tree of the document a scanner stands at the start
// of, whether it is whole or arrives.
func decodeFrom(s *scanner) (*Document, error) {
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
		switch ev.Kind {
		case ElementStart:
			e := &Element{Name: ev.Name}
			add(e)
			open = append(open, e)
		case AttributeStart:
			top := open[len(open)-1]
			top.Attributes = append(top.Attributes, Attribute{Name: ev.Name})
			values = &top.Attributes[len(top.Attributes)-1].Values
		case AttributesEnd:
			values = nil
		case ElementEnd:
			open = open[:len(open)-1]
		case AtomicValue:
			if values != nil {
				*values = append(*values, boxed(&ev))
			} else {
				add(boxed(&ev))
			}
		case CDataChunk:
			cdata.WriteString(ev.Text)
		case CDataEnd:
			add(CData{Text: cdata.String()})
			cdata.Reset()
		case CommentItem:
			add(Comment{Text: ev.Text})
		case PIItem:
			add(PI{Target: ev.Target, Data: ev.Text})
		case End:
			return doc, nil
		}
	}
}
