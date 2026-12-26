package xmlatest

import (
	"fmt"
	"strings"
)

// Field is one column of a rowset the fake serves.
type Field struct {
	// Name is the column's readable name, the one sql:field carries.
	Name string
	// Type is the declared type as the schema writes it, "xsd:long" say.
	// Empty declares none.
	Type string
}

// Rowset writes by hand a statement's whole response in the form SSAS 2022 sends
// (the run log on prototype/xmla-ntlm-probe): the envelope, the xsd:schema
// naming each field, then the rows. Each row is the XML between <row> and
// </row>, written by the test; ElementName gives a field's element name.
func Rowset(fields []Field, rows ...string) string {
	var b strings.Builder
	b.WriteString(`<ExecuteResponse xmlns="urn:schemas-microsoft-com:xml-analysis"><return>` +
		`<root xmlns="urn:schemas-microsoft-com:xml-analysis:rowset" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" ` +
		`xmlns:xsd="http://www.w3.org/2001/XMLSchema" xmlns:msxmla="http://schemas.microsoft.com/analysisservices/2003/xmla">` +
		`<xsd:schema targetNamespace="urn:schemas-microsoft-com:xml-analysis:rowset" xmlns:sql="urn:schemas-microsoft-com:xml-sql" elementFormDefault="qualified">` +
		`<xsd:element name="root"><xsd:complexType><xsd:sequence minOccurs="0" maxOccurs="unbounded"><xsd:element name="row" type="row"/></xsd:sequence></xsd:complexType></xsd:element>` +
		`<xsd:simpleType name="uuid"><xsd:restriction base="xsd:string"><xsd:pattern value="[0-9a-zA-Z]{8}-[0-9a-zA-Z]{4}-[0-9a-zA-Z]{4}-[0-9a-zA-Z]{4}-[0-9a-zA-Z]{12}"/></xsd:restriction></xsd:simpleType>` +
		`<xsd:complexType name="xmlDocument"><xsd:sequence><xsd:any/></xsd:sequence></xsd:complexType>` +
		`<xsd:complexType name="row"><xsd:sequence>`)
	for _, f := range fields {
		b.WriteString(`<xsd:element sql:field="` + escapeText(f.Name) + `" name="` + ElementName(f.Name) + `"`)
		if f.Type != "" {
			b.WriteString(` type="` + f.Type + `"`)
		}
		b.WriteString(` minOccurs="0"/>`)
	}
	b.WriteString(`</xsd:sequence></xsd:complexType></xsd:schema>`)
	for _, row := range rows {
		b.WriteString("<row>" + row + "</row>")
	}
	b.WriteString(`</root></return></ExecuteResponse>`)
	return envelope("", b.String())
}

// ElementName is the name of the element that carries a field in a row: the
// field's name with every character an XML name cannot hold written as
// _xHHHH_, as SSAS writes it ("t[id]" is t_x005B_id_x005D_).
func ElementName(field string) string {
	var b strings.Builder
	for i, r := range field {
		letter := r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r > 0x7F
		digit := r >= '0' && r <= '9' || r == '-' || r == '.'
		if letter || digit && i > 0 {
			b.WriteRune(r)
			continue
		}
		fmt.Fprintf(&b, "_x%04X_", r)
	}
	return b.String()
}

func escapeText(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}

// MDXRowset is Rowset for an MDX statement with a row axis, as SSAS answers
// it, Tabular and Multidimensional alike: with no member on the row axis, and
// so no row, the schema block leaves out the columns of that axis and keeps
// those of the column axis, the measures.
func MDXRowset(rowAxis, columnAxis []Field, rows ...string) string {
	if len(rows) == 0 {
		return Rowset(columnAxis)
	}
	return Rowset(append(append([]Field{}, rowAxis...), columnAxis...), rows...)
}
