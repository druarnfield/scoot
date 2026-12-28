package cli_test

import (
	"strings"
	"testing"
)

// The files left out as still settling are counted apart from the loaded
// files left out, and the loaded files read for a reread apart from the new
// and the changed (the owner's ruling on the calls of file sources spec #394,
// entry 10).
func TestStatusOfOneRunShowsTheFilesStillSettlingAndThoseReadForAReread(t *testing.T) {
	for _, c := range []struct {
		name                  string
		read, reread, leftOut int64
		settling              *int64
		want                  string
	}{
		{"some still settling", 2, 0, 5, ptr(int64(3)), "2 read (2 new, 0 changed), 5 left out (3 still settling)"},
		{"none still settling", 2, 0, 5, ptr(int64(0)), "2 read (2 new, 0 changed), 5 left out"},
		{"a record with no count of them", 2, 0, 5, nil, "2 read (2 new, 0 changed), 5 left out"},
		{"a reread", 12, 10, 0, ptr(int64(0)), "12 read (2 new, 0 changed, 10 read for the reread), 0 left out"},
	} {
		h := oneRun()
		p := &h.Pipelines[0]
		p.Source, p.SourceKind, p.SourceObject, p.FilePattern = ptr("share"), ptr("local"), ptr(""), ptr("in/*.csv")
		p.FilesMatched, p.FilesRead, p.FilesLeftOut, p.FilesSettling = ptr(int64(2000)), ptr(c.read), ptr(c.leftOut), c.settling
		p.FilesChanged, p.FilesGroupReadAgain, p.FilesReread = ptr(int64(0)), ptr(int64(0)), ptr(c.reread)
		r := statusCommand(statusEngine{result: h}, nil, "--run", h.Run.RunID)
		if want := "\n    files: 2,000 matched, " + c.want + "\n"; !strings.Contains(r.stdout, want) {
			t.Errorf("%s: the status lacks %q:\n%s", c.name, want, r.stdout)
		}
	}
}
