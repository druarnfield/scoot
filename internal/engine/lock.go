package engine

import (
	"bufio"
	"bytes"
	_ "embed"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"sync"
)

// Extension is one line of extensions.lock.
type Extension struct {
	// Name is the name DuckDB loads the extension by.
	Name string
	// Version is the version DuckDB must report once it is loaded.
	Version string
	// SHA256 is the hex SHA-256 of the installed <name>.duckdb_extension file.
	// It is checked when the image is built, not at start-up.
	SHA256 string
}

//go:embed extensions.lock
var lockText []byte

var locked = sync.OnceValue(func() []Extension {
	exts, err := ParseLock(lockText)
	if err != nil {
		panic("extensions.lock: " + err.Error())
	}
	return exts
})

// Extensions returns the extensions in the lock compiled into the engine, in
// the lock's order.
func Extensions() []Extension { return slices.Clone(locked()) }

// LockedExtension returns the named extension from the compiled-in lock.
func LockedExtension(name string) (Extension, bool) {
	for _, e := range locked() {
		if e.Name == name {
			return e, true
		}
	}
	return Extension{}, false
}

// ParseLock reads the text of an extensions.lock: one extension per line as
// name, version and SHA-256 separated by spaces. Blank lines and lines
// starting with # are ignored.
func ParseLock(text []byte) ([]Extension, error) {
	var exts []Extension
	seen := map[string]bool{}
	sc := bufio.NewScanner(bytes.NewReader(text))
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Fields(line)
		if len(f) != 3 {
			return nil, fmt.Errorf("line %d: want name, version and sha256, got %d fields", n, len(f))
		}
		if sum, err := hex.DecodeString(f[2]); err != nil || len(sum) != 32 {
			return nil, fmt.Errorf("line %d: %q is not a SHA-256", n, f[2])
		}
		if seen[f[0]] {
			return nil, fmt.Errorf("line %d: %s is listed twice", n, f[0])
		}
		seen[f[0]] = true
		exts = append(exts, Extension{Name: f[0], Version: f[1], SHA256: strings.ToLower(f[2])})
	}
	return exts, sc.Err()
}
