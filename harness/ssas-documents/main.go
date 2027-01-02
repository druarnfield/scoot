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
