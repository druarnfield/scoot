package cli_test

import (
	"strings"
	"testing"
)

// The files read are counted apart as new, changed and read again with their
// group (issue #410).
func TestStatusOfOneRunShowsNewAndChangedFilesApart(t *testing.T) {
	for _, c := range []struct {
		name                 string
		read, changed, again int64
		want                 string
	}{
		{"new and changed", 2, 1, 0, "2 read (1 new, 1 changed)"},
		{"all new", 1234, 0, 0, "1,234 read (1,234 new, 0 changed)"},
		{"one with its group", 3, 1, 1, "3 read (1 new, 1 changed, 1 read again with its group)"},
		{"several with their group", 1205, 0, 1204, "1,205 read (1 new, 0 changed, 1,204 read again with their group)"},
		{"none read", 0, 0, 0, "0 read"},
	} {
		h := oneRun()
		p := &h.Pipelines[0]
		p.Source, p.SourceKind, p.SourceObject, p.FilePattern = ptr("share"), ptr("local"), ptr(""), ptr("in/*.csv")
		p.FilesMatched, p.FilesRead, p.FilesLeftOut = ptr(int64(2000)), ptr(c.read), ptr(int64(1))
		p.FilesChanged, p.FilesGroupReadAgain = ptr(c.changed), ptr(c.again)
		r := statusCommand(statusEngine{result: h}, nil, "--run", h.Run.RunID)
		if want := "\n    files: 2,000 matched, " + c.want + ", 1 left out\n"; !strings.Contains(r.stdout, want) {
			t.Errorf("%s: the status lacks %q:\n%s", c.name, want, r.stdout)
		}
	}
}
