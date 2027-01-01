package xmla

// Offline: the captures of a run, compared again from its artifact.
// CAPTURES names a directory holding .bin files (gh run download), a text
// reply and a binary reply to each statement.

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// unsealed gives a capture's document: decompressed when the file holds
// compression data blocks.
func unsealed(t testing.TB, path string) []byte {
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.HasPrefix(raw, []byte{0xDF, 0xFF}) || bytes.HasPrefix(raw, []byte("<")) {
		return raw
	}
	out, err := Unxpress(raw)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return out
}

// offlinePairs finds, for each binary reply under dir, the text reply to the
// same statement.
func offlinePairs(t testing.TB, dir string) map[string][2]string {
	pairs := map[string][2]string{}
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".bin") {
			return err
		}
		base := strings.TrimSuffix(filepath.Base(path), ".bin")
		for _, arm := range []string{"-0x08-once-the-session-has-begun", "-0x18-once-the-session-has-begun"} {
			name, ok := strings.CutSuffix(base, arm)
			if !ok {
				continue
			}
			for _, text := range []string{name + "-0x00.bin", name + "-0x10.bin"} {
				if _, err := os.Stat(filepath.Join(filepath.Dir(path), text)); err == nil {
					if _, have := pairs[name]; !have || strings.Contains(arm, "0x08") {
						pairs[name] = [2]string{filepath.Join(filepath.Dir(path), text), path}
					}
					break
				}
			}
		}
		return nil
	})
	return pairs
}

func TestOfflineCompare(t *testing.T) {
	dir := os.Getenv("CAPTURES")
	if dir == "" {
		t.Skip("CAPTURES is not set")
	}
	for name, pair := range offlinePairs(t, dir) {
		if only := os.Getenv("ONLY"); only != "" && !strings.Contains(name, only) {
			continue
		}
		text, sx := unsealed(t, pair[0]), unsealed(t, pair[1])
		c := CompareSX(text, sx, false)
		t.Logf("%s: text %d bytes, binary %d bytes\n%s%s", name, len(text), len(sx), c, CompareRows(text, sx))
		if !c.Clean() {
			t.Errorf("%s: the binary reply is not the text reply", name)
		}
	}
}
