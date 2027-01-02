// Command ssas-documents writes the test cases made from Microsoft's
// documents: go run . <folder>.
//
// Each kind of case has a package of its own in this module and a folder of
// its own under <folder>. The program writes the same bytes on every run.
package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"

	"ssas-documents/binxml"
	"ssas-documents/bxml"
	"ssas-documents/decompress"
	"ssas-documents/xpress"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: go run . <folder>")
		os.Exit(2)
	}
	if err := writeDecompress(filepath.Join(os.Args[1], "decompress")); err != nil {
		fmt.Fprintln(os.Stderr, "ssas-documents:", err)
		os.Exit(1)
	}
	if err := writeBinxml(filepath.Join(os.Args[1], "binxml")); err != nil {
		fmt.Fprintln(os.Stderr, "ssas-documents:", err)
		os.Exit(1)
	}
}

// writeBinxml writes the cases of the binary XML decoder under dir. A case
// that the module's own reader does not read as the case expects, its tree
// or its refusal, is not written, and is an error.
func writeBinxml(dir string) error {
	if err := os.MkdirAll(dir, 0o777); err != nil {
		return err
	}
	for _, c := range binxml.Cases() {
		tree, err := bxml.Decode(c.Document)
		expected := c.JSON()
		what := "refused"
		switch {
		case c.Tree == nil && err == nil:
			return fmt.Errorf("%s: is read, and the case expects a refusal", c.Name)
		case c.Tree != nil && err != nil:
			return fmt.Errorf("%s: %v", c.Name, err)
		case c.Tree != nil:
			if !bytes.Equal(tree.JSON(), expected) {
				return fmt.Errorf("%s: is not read as the tree the case expects", c.Name)
			}
			what = "read"
		}
		base := filepath.Join(dir, c.Name)
		if err := os.WriteFile(base+".binxml", c.Document, 0o666); err != nil {
			return err
		}
		if err := os.WriteFile(base+".json", expected, 0o666); err != nil {
			return err
		}
		fmt.Printf("binxml/%s: %d bytes, %s\n", c.Name, len(c.Document), what)
	}
	return nil
}

// writeDecompress writes the cases of the decompressor under dir. A case
// that the module's own decompressor does not turn back into its original
// is not written, and is an error.
func writeDecompress(dir string) error {
	if err := os.MkdirAll(dir, 0o777); err != nil {
		return err
	}
	for _, c := range decompress.Cases() {
		got, _, err := xpress.DecompressMessage(c.Compressed)
		if err != nil {
			return fmt.Errorf("%s: %v", c.Name, err)
		}
		if !bytes.Equal(got, c.Original) {
			return fmt.Errorf("%s: does not decompress to its original", c.Name)
		}
		base := filepath.Join(dir, c.Name)
		if err := os.WriteFile(base+".compressed", c.Compressed, 0o666); err != nil {
			return err
		}
		if err := os.WriteFile(base+".original", c.Original, 0o666); err != nil {
			return err
		}
		fmt.Printf("decompress/%s: %d bytes compressed, %d original\n", c.Name, len(c.Compressed), len(c.Original))
	}
	return nil
}
