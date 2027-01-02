package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"ssas-documents/binxml"
	"ssas-documents/decompress"
)

// Two runs write the same files of the binary XML decoder's cases, two for
// each case and no others, and the files are the cases.
func TestWritesTheSameBinxmlTwice(t *testing.T) {
	read := func() map[string][]byte {
		dir := filepath.Join(t.TempDir(), "not", "there", "binxml")
		if err := writeBinxml(dir); err != nil {
			t.Fatal(err)
		}
		files := map[string][]byte{}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			p, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err != nil {
				t.Fatal(err)
			}
			files[e.Name()] = p
		}
		return files
	}
	a, b := read(), read()
	cases := binxml.Cases()
	if want := 2 * len(cases); len(a) != want || len(b) != want {
		t.Fatalf("%d and %d files, want %d", len(a), len(b), want)
	}
	for name, p := range a {
		if !bytes.Equal(p, b[name]) {
			t.Errorf("%s differs between runs", name)
		}
	}
	for _, c := range cases {
		if !bytes.Equal(a[c.Name+".binxml"], c.Document) || !bytes.Equal(a[c.Name+".json"], c.JSON()) {
			t.Errorf("%s: the files are not the case", c.Name)
		}
	}
}

// Two runs write the same files, two for each case and no others.
func TestWritesTheSameFilesTwice(t *testing.T) {
	read := func() map[string][]byte {
		dir := filepath.Join(t.TempDir(), "not", "there", "decompress")
		if err := writeDecompress(dir); err != nil {
			t.Fatal(err)
		}
		files := map[string][]byte{}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			p, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err != nil {
				t.Fatal(err)
			}
			files[e.Name()] = p
		}
		return files
	}
	a, b := read(), read()
	if want := 2 * len(decompress.Cases()); len(a) != want || len(b) != want {
		t.Fatalf("%d and %d files, want %d", len(a), len(b), want)
	}
	for name, p := range a {
		if !bytes.Equal(p, b[name]) {
			t.Errorf("%s differs between runs", name)
		}
	}
	for _, c := range decompress.Cases() {
		if !bytes.Equal(a[c.Name+".compressed"], c.Compressed) || !bytes.Equal(a[c.Name+".original"], c.Original) {
			t.Errorf("%s: the files are not the case", c.Name)
		}
	}
}
