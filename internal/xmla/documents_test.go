package xmla_test

// The documents' cases: made from Microsoft's published documents alone, by
// a program whose author has not seen this package (spec #581, "The
// independent harness"). testdata/documents/README.md says what a case is.
// Nobody here writes, edits or regenerates one: the cases and the program,
// harness/ssas-documents, have an owner of their own.

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/xmla"
)

const documentsDir = "testdata/documents"

// A ruling is what the owner decided about a case the documents and this
// package disagree on (spec #581, "The independent harness"). The case is
// kept, and docs/maintainers/where-ssas-departs-from-its-documents.md names
// it with the reason.
type ruling int

const (
	// refusedByDesign: the documents allow the message and the decompressor
	// refuses it on purpose. The case passes when it is refused.
	refusedByDesign ruling = iota + 1
	// serverDeparts: real SSAS does not do what the documents say, and the
	// decompressor reads the server. The case passes when the result is not
	// the documents'.
	serverDeparts
)

// decompressRulings are the ruled cases of the decompressor, by name.
var decompressRulings = map[string]ruling{
	// A block whose two sizes are equal: the documents know only compressed
	// data, and SSAS 2022 sends such a block stored.
	"compressed-size-equals-original-size": serverDeparts,
	// Data left in a block after its original size is reached: the
	// documents' algorithm stops there and does not look at it. It is
	// refused, but for the four bytes of a flag word that SSAS 2022 leaves
	// when the last item used up the word before (the owner's ruling of 2
	// January 2027). A block that says fewer original bytes than its data
	// holds would otherwise be read short, with no error.
	"trailing-bytes-after-last-item": refusedByDesign,
	"block-after-trailing-bytes":     refusedByDesign,
}

// decompressCases reads the pairs of a folder of decompressor cases. A file
// that is half of no pair, or is named as no case is, is an error.
func decompressCases(dir string) (map[string][2][]byte, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	name := regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	cases := map[string][2][]byte{}
	for _, e := range entries {
		stem, kind, _ := strings.Cut(e.Name(), ".")
		half := map[string]int{"compressed": 0, "original": 1}
		i, ok := half[kind]
		if e.IsDir() || !ok || !name.MatchString(stem) {
			return nil, fmt.Errorf("%s is not a case's file: a case is <name>.compressed and <name>.original", filepath.Join(dir, e.Name()))
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		c := cases[stem]
		c[i] = b
		if c[i] == nil {
			c[i] = []byte{}
		}
		cases[stem] = c
	}
	for stem, c := range cases {
		if c[0] == nil || c[1] == nil {
			return nil, fmt.Errorf("the case %s in %s is one file of two", stem, dir)
		}
	}
	return cases, nil
}

// runDecompressCases runs every case of a folder and says how many ran.
func runDecompressCases(t *testing.T, dir string, rulings map[string]ruling) int {
	t.Helper()
	cases, err := decompressCases(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(cases))
	for name := range cases {
		names = append(names, name)
	}
	sort.Strings(names)
	for name, how := range rulings {
		if _, ok := cases[name]; !ok {
			t.Errorf("the case %s has a ruling (%d) and is not in %s: a ruled case is kept", name, how, dir)
		}
	}
	ran := 0
	for _, name := range names {
		c := cases[name]
		ran++
		t.Run(name, func(t *testing.T) {
			got, err := xmla.Decompress(c[0])
			switch rulings[name] {
			case refusedByDesign:
				if err == nil {
					t.Errorf("ruled refused by design, and it was read: %d bytes", len(got))
				}
			case serverDeparts:
				if err == nil && bytes.Equal(got, c[1]) {
					t.Errorf("ruled a departure of the server's, and the result is the documents'")
				}
			default:
				if err != nil {
					t.Fatalf("expected %d bytes (%s), got the error: %v", len(c[1]), excerpt(c[1]), err)
				}
				if !bytes.Equal(got, c[1]) {
					t.Fatalf("expected %d bytes (%s), got %d bytes (%s); they first differ at byte %d",
						len(c[1]), excerpt(c[1]), len(got), excerpt(got), firstDifference(got, c[1]))
				}
			}
		})
	}
	return ran
}

// excerpt is the start of b in hex, for a failure's message. The whole of a
// case is in its files.
func excerpt(b []byte) string {
	if len(b) > 32 {
		return fmt.Sprintf("%x...", b[:32])
	}
	return fmt.Sprintf("%x", b)
}

func firstDifference(a, b []byte) int {
	i := 0
	for i < len(a) && i < len(b) && a[i] == b[i] {
		i++
	}
	return i
}

// Every case of the decompressor gives the bytes the documents say. Until
// the first cases are committed there is no folder and nothing to run; from
// then on a run in which no case ran fails.
func TestTheDecompressorReadsTheDocumentsCases(t *testing.T) {
	dir := filepath.Join(documentsDir, "decompress")
	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		if len(decompressRulings) > 0 {
			t.Fatalf("%d cases have rulings and %s is not there", len(decompressRulings), dir)
		}
		t.Skipf("%s is not there: the documents' cases are not committed yet", dir)
	}
	if ran := runDecompressCases(t, dir, decompressRulings); ran == 0 {
		t.Fatalf("no case ran: %s holds none", dir)
	}
}

func TestAFolderOfCasesIsPairsAndNothingElse(t *testing.T) {
	write := func(t *testing.T, files ...string) string {
		dir := t.TempDir()
		for _, f := range files {
			if err := os.WriteFile(filepath.Join(dir, f), nil, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return dir
	}
	t.Run("a pair is a case, and an empty file is a file", func(t *testing.T) {
		cases, err := decompressCases(write(t, "empty-message.compressed", "empty-message.original"))
		if err != nil || len(cases) != 1 {
			t.Fatalf("got %d cases and %v, want 1", len(cases), err)
		}
	})
	t.Run("an empty folder holds no case", func(t *testing.T) {
		cases, err := decompressCases(write(t))
		if err != nil || len(cases) != 0 {
			t.Fatalf("got %d cases and %v, want none", len(cases), err)
		}
	})
	for name, files := range map[string][]string{
		"half a pair":            {"one.compressed"},
		"another kind of file":   {"one.compressed", "one.original", "one.json"},
		"a name no case has":     {"One_Case.compressed", "One_Case.original"},
		"a file that is no case": {"notes.md"},
	} {
		t.Run(name, func(t *testing.T) {
			if cases, err := decompressCases(write(t, files...)); err == nil {
				t.Fatalf("read as %d cases, want an error", len(cases))
			}
		})
	}
}
