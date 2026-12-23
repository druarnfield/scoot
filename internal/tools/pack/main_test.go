package main

// What a release's archives hold (Go drivers spec #209, change R): scoot's own
// licence and notice at the top (#235), and the SSAS client port's licence and
// attribution under the path they have in the repo, so neither LICENSE
// overwrites the other.

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

type entry struct {
	mode fs.FileMode
	text string
}

func readTarGz(t *testing.T, path string) map[string]entry {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	unzipped, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]entry{}
	r := tar.NewReader(unzipped)
	for {
		h, err := r.Next()
		if err == io.EOF {
			return found
		}
		if err != nil {
			t.Fatal(err)
		}
		text, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		found[h.Name] = entry{h.FileInfo().Mode(), string(text)}
	}
}

func readZip(t *testing.T, path string) map[string]entry {
	t.Helper()
	r, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	found := map[string]entry{}
	for _, f := range r.File {
		c, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		text, err := io.ReadAll(c)
		if err != nil {
			t.Fatal(err)
		}
		c.Close()
		found[f.Name] = entry{f.Mode(), string(text)}
	}
	return found
}

// files is a program and its licence texts, as a build leaves them.
func files(t *testing.T) (binary, licences string) {
	t.Helper()
	dir := t.TempDir()
	binary, licences = filepath.Join(dir, "built"), filepath.Join(dir, "licences.txt")
	for path, text := range map[string]string{binary: "the program", licences: "the licence texts"} {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return binary, licences
}

func repoFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", path))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestAnArchiveHoldsTheBinaryAndItsLicences(t *testing.T) {
	binary, licences := files(t)
	for _, c := range []struct {
		platform, archive, program string
		read                       func(*testing.T, string) map[string]entry
	}{
		{"linux-amd64", "scoot-1.2.3-linux-amd64.tar.gz", "scoot", readTarGz},
		{"windows-amd64", "scoot-1.2.3-windows-amd64.zip", "scoot.exe", readZip},
	} {
		t.Run(c.platform, func(t *testing.T) {
			out := t.TempDir()
			if err := pack("../../..", c.platform, "1.2.3", binary, licences, out); err != nil {
				t.Fatal(err)
			}
			got := c.read(t, filepath.Join(out, c.archive))
			top := "scoot-1.2.3-" + c.platform + "/"
			want := map[string]entry{
				top + c.program:                      {0o755, "the program"},
				top + "LICENSE":                      {0o644, repoFile(t, "LICENSE")},
				top + "NOTICE":                       {0o644, repoFile(t, "NOTICE")},
				top + "internal/xmla/LICENSE":        {0o644, repoFile(t, "internal/xmla/LICENSE")},
				top + "internal/xmla/ATTRIBUTION.md": {0o644, repoFile(t, "internal/xmla/ATTRIBUTION.md")},
				top + "THIRD_PARTY_LICENCES.txt":     {0o644, "the licence texts"},
			}
			for name, w := range want {
				if g, ok := got[name]; !ok {
					t.Errorf("no %s", name)
				} else if g != w {
					t.Errorf("%s: mode %v and %d bytes, want mode %v and %d bytes", name, g.mode, len(g.text), w.mode, len(w.text))
				}
			}
			for name := range got {
				if _, ok := want[name]; !ok {
					t.Errorf("it also holds %s", name)
				}
			}
		})
	}
}

// The publishing job packs again what an earlier job packed, or an earlier
// attempt published.
func TestTheSameFilesMakeTheSameArchive(t *testing.T) {
	binary, licences := files(t)
	for platform, archive := range map[string]string{
		"linux-amd64": "scoot-1.2.3-linux-amd64.tar.gz", "windows-amd64": "scoot-1.2.3-windows-amd64.zip",
	} {
		var made [2][]byte
		for i := range made {
			out := t.TempDir()
			if err := pack("../../..", platform, "1.2.3", binary, licences, out); err != nil {
				t.Fatal(err)
			}
			b, err := os.ReadFile(filepath.Join(out, archive))
			if err != nil {
				t.Fatal(err)
			}
			made[i] = b
		}
		if !bytes.Equal(made[0], made[1]) {
			t.Errorf("%s differs from one packing to the next", archive)
		}
	}
}

func TestAPlatformNoReleaseHasIsRefused(t *testing.T) {
	binary, licences := files(t)
	if err := pack("../../..", "darwin-arm64", "1.2.3", binary, licences, t.TempDir()); err == nil {
		t.Error("darwin-arm64 was packed")
	}
}
