package binxml

// The description of the tree is two files, which are handed as they stand
// to an author who has Microsoft's documents and nothing of scoot: the
// interface file, binxml.go, and the decoder's section of
// ../testdata/documents/README.md. These tests hold the two to each other,
// to the form the test over the cases reads, and to holding nothing else of
// scoot's.

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

const descriptionHeading = "## The binary XML decoder"

// descriptionSection is the decoder's section of the cases' page: from its
// heading to the end of the page.
func descriptionSection(t *testing.T) string {
	t.Helper()
	page, err := os.ReadFile(filepath.Join("..", "testdata", "documents", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, section, found := strings.Cut(string(page), "\n"+descriptionHeading+"\n")
	if !found {
		t.Fatalf("the cases' page has no section %q", descriptionHeading)
	}
	if strings.Contains(section, "\n## ") {
		t.Fatalf("the section %q is not the page's last: this test reads it to the end of the page", descriptionHeading)
	}
	return section
}

var codeSpan = regexp.MustCompile("`([^`]+)`")

// The page's table of values has a row for every atomic type of the
// grammar, and each example in it is read, as a value of each type of its
// row, by the form the test over the cases reads.
func TestThePageSpellsEveryAtomicType(t *testing.T) {
	section := descriptionSection(t)
	_, table, found := strings.Cut(section, "| Type | The value is written as | Example of `\"value\"` |\n|---|---|---|\n")
	if !found {
		t.Fatal("the section has no table of values under the heading this test knows")
	}
	rows := map[Type]int{}
	examples := 0
	for row := range strings.SplitSeq(table, "\n") {
		if !strings.HasPrefix(row, "|") {
			break
		}
		cells := strings.Split(strings.Trim(row, "|"), "|")
		if len(cells) != 3 {
			t.Fatalf("a row of the table of values has %d cells, want 3: %s", len(cells), row)
		}
		var types []Type
		for _, m := range codeSpan.FindAllStringSubmatch(cells[0], -1) {
			typ, ok := typesByName[m[1]]
			if !ok {
				t.Errorf("the table of values names %s, which is no atomic type", m[1])
				continue
			}
			rows[typ]++
			types = append(types, typ)
		}
		spans := codeSpan.FindAllStringSubmatch(cells[2], -1)
		if len(spans) == 0 || len(types) == 0 {
			t.Errorf("a row of the table of values has no type or no example: %s", row)
		}
		for _, m := range spans {
			for _, typ := range types {
				examples++
				if _, err := parseExpected([]byte(one(typ.String(), m[1]))); err != nil {
					t.Errorf("the page's example %s is not read as a value of %s: %v", m[1], typ, err)
				}
			}
		}
	}
	for _, typ := range Types() {
		if rows[typ] != 1 {
			t.Errorf("%s is in %d rows of the page's table of values, want 1", typ, rows[typ])
		}
	}
	if examples < len(Types()) {
		t.Errorf("%d examples were read, and there are %d types", examples, len(Types()))
	}
}

// Every tree and refusal the page shows is in the form, and the tree it
// gives for the example of [MS-BINXML] 3.1 is that example's.
func TestThePagesTreesAreInTheForm(t *testing.T) {
	section := descriptionSection(t)
	blocks := regexp.MustCompile("(?s)```json\n(.*?)```").FindAllStringSubmatch(section, -1)
	if len(blocks) < 5 {
		t.Fatalf("the section shows %d blocks of JSON, want at least 5", len(blocks))
	}
	var refusals int
	var example *Document
	for _, b := range blocks {
		e, err := parseExpected([]byte(b[1]))
		if err != nil {
			t.Errorf("a block of JSON on the page is not in the form: %v\n%s", err, b[1])
			continue
		}
		if e.refusal {
			refusals++
		} else if len(e.tree.Content) == 1 {
			if root, ok := e.tree.Content[0].(*Element); ok && root.Name.Local == "root" {
				example = e.tree
			}
		}
	}
	if refusals != 1 {
		t.Errorf("the section shows %d refusals, want 1", refusals)
	}
	// The table of section 3.1, token by token.
	want := &Document{Version: 1, Content: []Node{&Element{
		Name:       QName{"", "", "root"},
		Attributes: []Attribute{},
		Content: []Node{
			Value{SQLNVarChar, "\n\t"},
			PI{"pi", "text"},
			Value{SQLNVarChar, "\n\t"},
			Comment{"comment"},
			Value{SQLNVarChar, "\n"},
		},
	}}}
	if !reflect.DeepEqual(example, want) {
		got, _ := encodeTree(example)
		t.Errorf("the page's tree for the example of 3.1 is not that example's:\n%s", got)
	}
}

// The page and the interface file say the same function, and the page sends
// its reader to the file.
func TestThePageAndTheInterfaceFileSayOneFunction(t *testing.T) {
	section := descriptionSection(t)
	file, err := os.ReadFile("binxml.go")
	if err != nil {
		t.Fatal(err)
	}
	const signature = "func Decode(document []byte) (*Document, error)"
	if !strings.Contains(section, "```go\n"+signature+"\n```") {
		t.Errorf("the page does not show the function as %q", signature)
	}
	if !strings.Contains(string(file), "\n"+signature+" {\n") {
		t.Errorf("binxml.go does not declare %q", signature)
	}
	if !strings.Contains(section, "`binxml.go`, which is handed over with this page") {
		t.Error("the page does not send its reader to binxml.go")
	}
	// The bound on nesting is said in both, and is the same.
	if !strings.Contains(section, "its bound is not under 100") || !strings.Contains(string(file), "the bound is not under 100") {
		t.Error("the page and binxml.go do not both say that the bound on nesting is not under 100")
	}
}

// What is handed over holds nothing of scoot's but the interface and the
// tree: no name of the product, of another package or of a ticket, and no
// word of what a server sends.
func TestWhatIsHandedOverHoldsNothingElseOfScoots(t *testing.T) {
	page, err := os.ReadFile(filepath.Join("..", "testdata", "documents", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	file, err := os.ReadFile("binxml.go")
	if err != nil {
		t.Fatal(err)
	}
	not := []*regexp.Regexp{
		regexp.MustCompile(`(?i)scoot`),
		regexp.MustCompile(`(?i)xmla`),
		regexp.MustCompile(`(?i)\bduckdb\b`),
		regexp.MustCompile(`(?i)\b(rowsets?|cellsets?|harness|tickets?|spec|wire|captured?|fake)\b`),
		regexp.MustCompile(`(?i)\bservers?\b`),
		regexp.MustCompile(`(?i)\bSSAS (20\d\d|sends|sent)\b`),
		regexp.MustCompile(`#[0-9]+`),
		regexp.MustCompile(`(?i)\b(xsd|xs):[a-z]+`),
	}
	for name, text := range map[string]string{"the cases' page": string(page), "binxml.go": string(file)} {
		// The name of Microsoft's document holds the product's.
		text = strings.ReplaceAll(text, "SQL Server", "")
		for line := range strings.SplitSeq(text, "\n") {
			for _, re := range not {
				if m := re.FindString(line); m != "" {
					t.Errorf("%s says %q, and it is handed to an author who is to know nothing of scoot but the interface and the tree:\n%s", name, m, line)
				}
			}
		}
	}
	// The interface file imports the standard library, and no more of it
	// than the tree needs.
	imports := regexp.MustCompile(`(?s)\nimport \((.*?)\)`).FindStringSubmatch(string(file))
	if imports == nil || strings.Join(strings.Fields(imports[1]), " ") != `"fmt" "math/big"` {
		t.Errorf("binxml.go imports %v, want fmt and math/big alone", imports)
	}
}
