package main_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/testdb"
)

// The scoot in the image reads the env file of the mounted project, as the
// binary does, when the image's own user can read it.
func TestImageReadsTheEnvFileOfTheMountedProject(t *testing.T) {
	img := image(t)
	f := testdb.New(t)
	var held []string
	for name, value := range f.Env() {
		held = append(held, name+"="+value+"\n")
	}
	slices.Sort(held)
	dir := imageProject(t, f, nil, map[string]string{"scoot.env": strings.Join(held, "")})

	// No variable reaches the container: every one is the file's.
	r := scootCommand(t, img, dir, nil, "doctor")
	if r.code != 0 {
		t.Errorf("doctor: exit %d, want 0:\n%s%s", r.code, r.stdout, r.stderr)
	}
	m := logLine.FindStringSubmatch(strings.TrimSuffix(r.stderr, "\n"))
	if m == nil || m[1] != "INFO" || !strings.HasPrefix(m[3], "took ") || !strings.HasSuffix(m[3], " from the env file scoot.env") {
		t.Errorf("stderr is %q, want one INFO line that names the env file", r.stderr)
	}
	if !strings.Contains(r.stdout, "environment_connects test: connected to ") {
		t.Errorf("doctor did not connect with what the file holds:\n%s", r.stdout)
	}

	// Readable by its owner alone, as a file of passwords often is: the image
	// runs as a user of its own, and stops rather than go on without it.
	if err := os.Chmod(filepath.Join(dir, "scoot.env"), 0o600); err != nil {
		t.Fatal(err)
	}
	message := wantExitTwo(t, scootCommand(t, img, dir, nil, "doctor"))
	for _, want := range []string{"the env file could not be read", "scoot.env", "permission denied"} {
		if !strings.Contains(message, want) {
			t.Errorf("the message does not say %q: %s", want, message)
		}
	}
}
