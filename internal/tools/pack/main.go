// Command pack makes one archive of a release: the binary, scoot's own
// licence and notice (#235), the licence and attribution of the client ported
// from the xmla extension, and the licence texts of every module linked in (Go
// drivers spec #209, change R). The same files make the same archive, byte for
// byte.
//
// Usage, from the repository's root:
//
//	go run ./internal/tools/pack -platform linux-amd64 -version 1.2.3 \
//	  -binary <file> -licences <file> -o <directory>
package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// packed is one file of an archive.
type packed struct {
	name string
	mode fs.FileMode
	data []byte
}

// written is the time every file of an archive carries, so that when it was
// packed changes nothing.
var written = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)

// platforms are those a release has a binary for.
var platforms = map[string]struct {
	program, extension string
	archive            func([]packed) ([]byte, error)
}{
	"linux-amd64":   {"scoot", ".tar.gz", tarGz},
	"windows-amd64": {"scoot.exe", ".zip", zipped},
}

func main() {
	platform := flag.String("platform", "", "linux-amd64 or windows-amd64")
	version := flag.String("version", "", "the engine version")
	binary := flag.String("binary", "", "the built program")
	licences := flag.String("licences", "", "the licence texts of what it links (make licences)")
	out := flag.String("o", ".", "the directory to write the archive to")
	flag.Parse()
	if *version == "" || *binary == "" || *licences == "" || flag.NArg() > 0 {
		flag.Usage()
		os.Exit(2)
	}
	if err := pack(".", *platform, *version, *binary, *licences, *out); err != nil {
		fmt.Fprintln(os.Stderr, "pack:", err)
		os.Exit(1)
	}
}

// pack writes scoot-<version>-<platform> as an archive to the directory out,
// its files under one directory of that name.
func pack(root, platform, version, binary, licences, out string) error {
	p, ok := platforms[platform]
	if !ok {
		return fmt.Errorf("a release has no binary for %q", platform)
	}
	name := "scoot-" + version + "-" + platform
	var files []packed
	for _, f := range []struct {
		name, from string
		mode       fs.FileMode
	}{
		{p.program, binary, 0o755},
		{"LICENSE", filepath.Join(root, "LICENSE"), 0o644},
		{"NOTICE", filepath.Join(root, "NOTICE"), 0o644},
		// The port's own, under its path in the repo, which NOTICE names.
		{"internal/xmla/LICENSE", filepath.Join(root, "internal", "xmla", "LICENSE"), 0o644},
		{"internal/xmla/ATTRIBUTION.md", filepath.Join(root, "internal", "xmla", "ATTRIBUTION.md"), 0o644},
		{"THIRD_PARTY_LICENCES.txt", licences, 0o644},
	} {
		data, err := os.ReadFile(f.from)
		if err != nil {
			return err
		}
		files = append(files, packed{name + "/" + f.name, f.mode, data})
	}
	archive, err := p.archive(files)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(out, name+p.extension), archive, 0o644)
}

func tarGz(files []packed) ([]byte, error) {
	var out bytes.Buffer
	gz := gzip.NewWriter(&out)
	w := tar.NewWriter(gz)
	for _, f := range files {
		h := &tar.Header{Typeflag: tar.TypeReg, Name: f.name, Mode: int64(f.mode), Size: int64(len(f.data)), ModTime: written}
		if err := w.WriteHeader(h); err != nil {
			return nil, err
		}
		if _, err := w.Write(f.data); err != nil {
			return nil, err
		}
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	if err := gz.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func zipped(files []packed) ([]byte, error) {
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	for _, f := range files {
		h := &zip.FileHeader{Name: f.name, Method: zip.Deflate, Modified: written}
		h.SetMode(f.mode)
		file, err := w.CreateHeader(h)
		if err != nil {
			return nil, err
		}
		if _, err := file.Write(f.data); err != nil {
			return nil, err
		}
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
