package xmlatest

import (
	"bytes"
	"errors"
	"io"
	"math"
	"math/rand/v2"
	"strconv"
	"strings"
	"time"
)

// Workload is one shape of rowset the client is measured with (spec #123,
// section 15). Its rows are generated from a seed, in the form SSAS sends;
// Statement is a query of Adventure Works that gives the same shape, and the
// fixture named Fixture is the recorded reply to it.
type Workload struct {
	Name string
	// Server is the server mode Statement runs on.
	Server    ServerKind
	Statement string
	Fixture   string

	columns []column
}

// Workloads are the four shapes.
var Workloads = []Workload{NarrowTyped, WideMixed, LongStrings, UntypedMDX}

// NarrowTyped is 8 columns of integers, doubles and dates.
var NarrowTyped = Workload{
	Name: "narrow-typed", Server: Tabular, Fixture: "workload-narrow-typed.xml",
	Statement: `EVALUATE
SELECTCOLUMNS(
  TOPN(24, 'Internet Sales', MOD('Internet Sales'[Customer Id] * 7907, 10007), ASC, 'Internet Sales'[Sales Order Number], ASC, 'Internet Sales'[Sales Order Line Number], ASC),
  "Product Id", 'Internet Sales'[Product Id],
  "Sales Territory Id", 'Internet Sales'[Sales Territory Id],
  "Order Quantity", 'Internet Sales'[Order Quantity],
  "List Price", CONVERT(RELATED('Product'[List Price]), DOUBLE),
  "Margin Pct", DIVIDE('Internet Sales'[Sales Amount] - 'Internet Sales'[Total Product Cost], 'Internet Sales'[Sales Amount]),
  "Weight", RELATED('Product'[Weight]),
  "Order Date", 'Internet Sales'[Order Date],
  "Ship Date", 'Internet Sales'[Ship Date]
)
ORDER BY [Order Date], [Product Id], [Ship Date]`,
	columns: []column{
		{"[Product Id]", "xsd:long", 0, integer(210, 606)},
		{"[Sales Territory Id]", "xsd:long", 0, integer(1, 10)},
		{"[Order Quantity]", "xsd:long", 0, integer(1, 9)},
		{"[List Price]", "xsd:double", 0, double(2, 60, 2)},
		{"[Margin Pct]", "xsd:double", 0, double(0.2, 0.7, 16)},
		{"[Weight]", "xsd:double", 0.6, double(2, 30, 2)},
		{"[Order Date]", "xsd:dateTime", 0, date},
		{"[Ship Date]", "xsd:dateTime", 0, date},
	},
}

// WideMixed is 30 columns of strings, integers, decimals, dates and nulls.
var WideMixed = Workload{
	Name: "wide-mixed", Server: Tabular, Fixture: "workload-wide-mixed.xml",
	Statement: `EVALUATE
SELECTCOLUMNS(
  TOPN(16, 'Internet Sales', MOD('Internet Sales'[Customer Id] * 7907, 10007), ASC, 'Internet Sales'[Sales Order Number], ASC, 'Internet Sales'[Sales Order Line Number], ASC),
  "Sales Order Number", 'Internet Sales'[Sales Order Number],
  "Sales Order Line Number", 'Internet Sales'[Sales Order Line Number],
  "Product Id", 'Internet Sales'[Product Id],
  "Order Quantity", 'Internet Sales'[Order Quantity],
  "Carrier Tracking Number", 'Internet Sales'[Carrier Tracking Number],
  "Product Alternate Id", RELATED('Product'[Product Alternate Id]),
  "Product Name", RELATED('Product'[Product Name]),
  "Model Name", RELATED('Product'[Model Name]),
  "Color", RELATED('Product'[Color]),
  "Size", RELATED('Product'[Size]),
  "Size Range", RELATED('Product'[Size Range]),
  "Product Line", RELATED('Product'[Product Line]),
  "Class", RELATED('Product'[Class]),
  "Style", RELATED('Product'[Style]),
  "Weight Unit Code", RELATED('Product'[Weight Unit Code]),
  "Product Status", RELATED('Product'[Product Status]),
  "Description", RELATED('Product'[Description]),
  "Unit Price", 'Internet Sales'[Unit Price],
  "Extended Amount", 'Internet Sales'[Extended Amount],
  "Product Standard Cost", 'Internet Sales'[Product Standard Cost],
  "Total Product Cost", 'Internet Sales'[Total Product Cost],
  "Sales Amount", 'Internet Sales'[Sales Amount],
  "Tax Amt", 'Internet Sales'[Tax Amt],
  "Freight", 'Internet Sales'[Freight],
  "List Price", RELATED('Product'[List Price]),
  "Order Date", 'Internet Sales'[Order Date],
  "Due Date", 'Internet Sales'[Due Date],
  "Ship Date", 'Internet Sales'[Ship Date],
  "Product Start Date", RELATED('Product'[Product Start Date]),
  "Product End Date", RELATED('Product'[Product End Date])
)
ORDER BY [Sales Order Number], [Sales Order Line Number]`,
	columns: []column{
		{"[Sales Order Number]", "xsd:string", 0, code("SO", 43697, 75123)},
		{"[Sales Order Line Number]", "xsd:long", 0, integer(1, 8)},
		{"[Product Id]", "xsd:long", 0, integer(210, 606)},
		{"[Order Quantity]", "xsd:long", 0, integer(1, 9)},
		{"[Carrier Tracking Number]", "xsd:string", 1, nil},
		{"[Product Alternate Id]", "xsd:string", 0, code("BK-R79Y-", 38, 62)},
		{"[Product Name]", "xsd:string", 0, prose(15, 30)},
		{"[Model Name]", "xsd:string", 0, prose(10, 25)},
		{"[Color]", "xsd:string", 0, oneOf("Black", "Blue", "Multi", "NA", "Red", "Silver", "White", "Yellow")},
		{"[Size]", "xsd:string", 0.5, oneOf("38", "42", "48", "L", "M", "S", "XL")},
		{"[Size Range]", "xsd:string", 0, oneOf("38-40 CM", "42-46 CM", "48-52 CM", "L", "M", "NA", "S")},
		{"[Product Line]", "xsd:string", 0, oneOf("M", "R", "S", "T")},
		{"[Class]", "xsd:string", 0.6, oneOf("H", "L", "M")},
		{"[Style]", "xsd:string", 0.6, oneOf("M", "U", "W")},
		{"[Weight Unit Code]", "xsd:string", 0.7, oneOf("G", "LB")},
		{"[Product Status]", "xsd:string", 0.3, oneOf("Current")},
		{"[Description]", "xsd:string", 0, prose(20, 150)},
		{"[Unit Price]", "xsd:decimal", 0, decimal(3578, 2)},
		{"[Extended Amount]", "xsd:decimal", 0, decimal(3578, 2)},
		{"[Product Standard Cost]", "xsd:decimal", 0, decimal(2171, 4)},
		{"[Total Product Cost]", "xsd:decimal", 0, decimal(2171, 4)},
		{"[Sales Amount]", "xsd:decimal", 0, decimal(3578, 2)},
		{"[Tax Amt]", "xsd:decimal", 0, decimal(286, 4)},
		{"[Freight]", "xsd:decimal", 0, decimal(89, 4)},
		{"[List Price]", "xsd:decimal", 0, decimal(3578, 2)},
		{"[Order Date]", "xsd:dateTime", 0, date},
		{"[Due Date]", "xsd:dateTime", 0, date},
		{"[Ship Date]", "xsd:dateTime", 0, date},
		{"[Product Start Date]", "xsd:dateTime", 0, date},
		{"[Product End Date]", "xsd:dateTime", 0.7, date},
	},
}

// LongStrings is three columns of strings near 4,000 characters, and the
// integer that tells the rows apart.
var LongStrings = Workload{
	Name: "long-strings", Server: Tabular, Fixture: "workload-long-strings.xml",
	Statement: `EVALUATE
VAR Described = FILTER('Product', NOT ISBLANK('Product'[Description]))
RETURN
SELECTCOLUMNS(
  TOPN(3, Described, 'Product'[Product Id], ASC),
  "Product Id", 'Product'[Product Id],
  "Upwards", LEFT(CONCATENATEX(FILTER(Described, 'Product'[Product Id] >= EARLIER('Product'[Product Id])), 'Product'[Description], " ", 'Product'[Product Id], ASC), 4000),
  "Downwards", LEFT(CONCATENATEX(Described, 'Product'[Description], " ", 'Product'[Product Id], DESC), 3990 + MOD('Product'[Product Id], 10)),
  "Names", LEFT(CONCATENATEX(Described, 'Product'[Product Name] & " & " & 'Product'[Description], " ", 'Product'[Product Id], ASC), 3900 + MOD('Product'[Product Id], 100))
)
ORDER BY [Product Id]`,
	columns: []column{
		{"[Product Id]", "xsd:long", 0, integer(210, 606)},
		{"[Upwards]", "xsd:string", 0, prose(3980, 4000)},
		{"[Downwards]", "xsd:string", 0, prose(3980, 4000)},
		{"[Names]", "xsd:string", 0, joined(3900, 4000)},
	},
}

// UntypedMDX is an MDX statement's flattened rowset: the members' captions,
// and measures that declare no type. Each measure's cell says its own, which
// for the last changes from row to row, and an empty one is left out.
var UntypedMDX = Workload{
	Name: "untyped-mdx", Server: Multidimensional, Fixture: "workload-untyped-mdx.xml",
	Statement: `WITH MEMBER [Measures].[Mixed] AS
  IIF([Measures].[Internet Order Quantity] > 400, [Measures].[Internet Sales Amount],
  IIF([Measures].[Internet Order Quantity] > 100, [Measures].[Internet Order Quantity],
  IIF([Measures].[Internet Order Quantity] > 20, [Measures].[Internet Gross Profit Margin], "few")))
SELECT {
  [Measures].[Internet Sales Amount], [Measures].[Internet Order Quantity],
  [Measures].[Internet Gross Profit Margin], [Measures].[Internet Average Unit Price],
  [Measures].[Reseller Sales Amount], [Measures].[Mixed]
} ON 0,
Head(NonEmpty([Product].[Product].[Product].Members * [Date].[Calendar Year].[Calendar Year].Members, [Measures].[Internet Sales Amount]), 40) ON 1
FROM [Adventure Works]`,
	columns: []column{
		{"[Product].[Product].[Product].[MEMBER_CAPTION]", "xsd:string", 0, prose(12, 28)},
		{"[Date].[Calendar Year].[Calendar Year].[MEMBER_CAPTION]", "xsd:string", 0, code("CY ", 2011, 2014)},
		{"[Measures].[Internet Sales Amount]", "", 0, typed("xsd:decimal", decimal(400000, 2))},
		{"[Measures].[Internet Order Quantity]", "", 0, typed("xsd:int", integer(1, 4000))},
		{"[Measures].[Internet Gross Profit Margin]", "", 0, typed("xsd:double", double(0.2, 0.7, 16))},
		{"[Measures].[Internet Average Unit Price]", "", 0, typed("xsd:double", double(2, 60, 2))},
		{"[Measures].[Reseller Sales Amount]", "", 0.6, typed("xsd:decimal", decimal(400000, 2))},
		{"[Measures].[Mixed]", "", 0, anyOf(
			typed("xsd:decimal", decimal(400000, 2)), typed("xsd:int", integer(100, 400)),
			typed("xsd:double", double(0.2, 0.7, 16)), oneOf("few"))},
	},
}

// Fields are the workload's columns.
func (w Workload) Fields() []Field {
	fields := make([]Field, len(w.columns))
	for i, c := range w.columns {
		fields[i] = Field{Name: c.name, Type: c.xsdType}
	}
	return fields
}

// blockRows is how many different rows a generated reply has. They are
// written once and repeated, so that what a benchmark measures is the client
// and not the generator.
const blockRows = 256

// Document is a whole response of generated rows.
type Document struct {
	head, tail string
	block      []byte // the rows that are repeated
	ends       []int  // where each ends in the block
	rows       int
}

// Document generates the reply of that many rows from the seed. The same seed
// always gives the same reply, and a shorter one is the start of a longer.
func (w Workload) Document(seed uint64, rows int) Document {
	empty := Rowset(w.Fields())
	at := strings.LastIndex(empty, "</root>")
	doc := Document{head: empty[:at], tail: empty[at:], rows: rows}

	names := make([]string, len(w.columns))
	for i, c := range w.columns {
		names[i] = ElementName(c.name)
	}
	random := rand.New(rand.NewPCG(seed, 0))
	for range min(rows, blockRows) {
		doc.block = append(doc.block, "<row>"...)
		for i, c := range w.columns {
			if random.Float64() < c.missing {
				continue // SSAS leaves a blank cell out of its row
			}
			attributes, text := c.cell(random)
			doc.block = append(doc.block, "<"+names[i]+attributes+">"+text+"</"+names[i]+">"...)
		}
		doc.block = append(doc.block, "</row>"...)
		doc.ends = append(doc.ends, len(doc.block))
	}
	return doc
}

// Write writes the document, however long, and holds no more of it than the
// rows it repeats. It has the form Server.Stream takes.
func (d Document) Write(w io.Writer) error {
	if _, err := io.WriteString(w, d.head); err != nil {
		return err
	}
	for left := d.rows; left > 0; left -= len(d.ends) {
		n := min(left, len(d.ends))
		if _, err := w.Write(d.block[:d.ends[n-1]]); err != nil {
			return err
		}
	}
	_, err := io.WriteString(w, d.tail)
	return err
}

// Len is the document's length in bytes.
func (d Document) Len() int64 {
	n := int64(len(d.head) + len(d.tail))
	if d.rows > 0 {
		n += int64(d.rows/len(d.ends)) * int64(len(d.block))
		if rest := d.rows % len(d.ends); rest > 0 {
			n += int64(d.ends[rest-1])
		}
	}
	return n
}

// Binary is the document as SSAS sends it in binary XML: its Write writes
// what Binary makes of the text's.
func (d Document) Binary() (Document, error) {
	var out bytes.Buffer
	w := NewBinaryWriter(&out, BinaryOptions{})
	take := func(text string) string {
		_, _ = io.WriteString(w, text) // w keeps its error for Close
		written := out.String()
		out.Reset()
		return written
	}
	twin := Document{head: take(d.head), rows: d.rows}
	from := 0
	for i, end := range d.ends {
		row := take(string(d.block[from:end]))
		if i == 0 {
			// The name "row" is declared right before the first row, and the
			// rows are repeated: the declaration goes with the head.
			if w.err != nil {
				return Document{}, w.err
			}
			if w.firstRow == 0 {
				return Document{}, errors.New("xmlatest: the document's first row has no row element of a rowset")
			}
			at := w.firstRow - len(twin.head)
			twin.head, row = twin.head+row[:at], row[at:]
		}
		twin.block = append(twin.block, row...)
		twin.ends = append(twin.ends, len(twin.block))
		from = end
	}
	twin.tail = take(d.tail)
	return twin, w.Close()
}

// column is one column of a workload, and how its cells are generated.
type column struct {
	name, xsdType string
	missing       float64 // the share of rows that leave the cell out
	cell          cell
}

// cell generates one cell: its attributes, with a space before them, and its
// text as the XML holds it.
type cell func(r *rand.Rand) (attributes, text string)

func integer(from, to int) cell {
	return func(r *rand.Rand) (string, string) { return "", strconv.Itoa(from + r.IntN(to-from+1)) }
}

// double is a number between from and to with at most that many decimal
// places, and never a whole one.
func double(from, to float64, places int) cell {
	scale := math.Pow10(places)
	return func(r *rand.Rand) (string, string) {
		f := math.Round((from+r.Float64()*(to-from))*scale) / scale
		if f == math.Trunc(f) {
			f += 0.5
		}
		return "", printDouble(f)
	}
}

// printDouble prints a double as SSAS does: 8.99 and 0 as they are, and a
// number below 1 or from 10 up with an exponent, 1.577E1 and 1.E-1.
func printDouble(f float64) string {
	mantissa, exponent, _ := strings.Cut(strconv.FormatFloat(f, 'E', -1, 64), "E")
	power, _ := strconv.Atoi(exponent)
	if power == 0 {
		return mantissa
	}
	if !strings.Contains(mantissa, ".") {
		mantissa += "."
	}
	return mantissa + "E" + strconv.Itoa(power)
}

// decimal is a number below most, with up to that many decimal places and no
// trailing zero. One in eight is whole.
func decimal(most, places int) cell {
	return func(r *rand.Rand) (string, string) {
		text := strconv.Itoa(1 + r.IntN(most-1))
		if r.IntN(8) == 0 {
			return "", text
		}
		fraction := 1 + r.IntN(int(math.Pow10(places))-1)
		digits := strconv.Itoa(fraction)
		digits = strings.Repeat("0", places-len(digits)) + digits
		return "", text + "." + strings.TrimRight(digits, "0")
	}
}

func date(r *rand.Rand) (string, string) {
	day := time.Date(2010, 12, 29, 0, 0, 0, 0, time.UTC).AddDate(0, 0, r.IntN(1200))
	return "", day.Format("2006-01-02T15:04:05")
}

func code(prefix string, from, to int) cell {
	number := integer(from, to)
	return func(r *rand.Rand) (string, string) {
		_, digits := number(r)
		return "", prefix + digits
	}
}

func oneOf(texts ...string) cell {
	return func(r *rand.Rand) (string, string) { return "", texts[r.IntN(len(texts))] }
}

func anyOf(cells ...cell) cell {
	return func(r *rand.Rand) (string, string) { return cells[r.IntN(len(cells))](r) }
}

func typed(xsdType string, c cell) cell {
	return func(r *rand.Rand) (string, string) {
		_, text := c(r)
		return ` xsi:type="` + xsdType + `"`, text
	}
}

var words = strings.Fields(`aluminum frame lightweight comfortable ride - fits all mountain road touring
	wheel tire seat pedal and the for with our best high-strength steel provides control, replacement brake
	chain women's men's cushioning absorbs shock; offers on or off`)

// prose is words of between from and to characters in all.
func prose(from, to int) cell { return sentence(from, to, false) }

// joined is prose with an ampersand now and then, which XML escapes.
func joined(from, to int) cell { return sentence(from, to, true) }

func sentence(from, to int, ampersands bool) cell {
	return func(r *rand.Rand) (string, string) {
		length := from + r.IntN(to-from+1)
		var b strings.Builder
		for b.Len() < length {
			if b.Len() > 0 {
				b.WriteByte(' ')
			}
			if ampersands && r.IntN(16) == 0 {
				b.WriteString("& ")
			}
			b.WriteString(words[r.IntN(len(words))])
		}
		// Cut to the length, and no space at the end.
		return "", escapeText(strings.TrimSpace(b.String()[:length]))
	}
}
