package plan_test

// A matching file whose name the list of loaded files cannot hold blocks the
// pipeline before anything is read (the owner's ruling on the calls of file
// sources spec #394, entry 17; the fix pass): the name is too long for the
// list's column, ends in a space, which SQL Server does not tell from the
// name without it, or is not valid UTF-8, which SQL Server would keep as
// another name.

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/plan"
)

func TestAMatchingFileWhoseNameTheListCannotHoldBlocksNamingItAndWhy(t *testing.T) {
	long := "2026/sales-" + strings.Repeat("n", 450) + ".csv"
	for name, c := range map[string]struct {
		file string
		want string
	}{
		"too long":        {long, `"` + long + `" is 465 characters long, and the list holds a name of 450 at most`},
		"ends in a space": {"2026/sales-10-north.csv ", `"2026/sales-10-north.csv " ends in a space, and SQL Server does not tell it from the name without one`},
		"not valid UTF-8": {"2026/Verk\xe4ufe-10.csv", `"2026/Verk\xe4ufe-10.csv" is not valid UTF-8, and SQL Server would keep it under another name`},
		"a letter of two code units counts as two": {"2026/" + strings.Repeat("\U0001F600", 224) + ".csv", "is 457 characters long"},
	} {
		t.Run(name, func(t *testing.T) {
			in := salesFiles()
			files := in.Source.Files
			files.Matching = append(files.Matching, plan.File{Name: c.file, NameParts: []string{"10", "north"}})
			files.Matched++
			d := plan.Decide(in)
			if d.Block == nil || d.Block.Code != engine.BlockInvalidFileName {
				t.Fatalf("the block is %+v, want invalid_file_name", d.Block)
			}
			for _, want := range []string{
				"the name of 1 matching file on the source share cannot be kept in the list of loaded files, so nothing is read: ",
				c.want, "rename the file, or leave it out with except",
			} {
				if !strings.Contains(d.Block.Message, want) {
					t.Errorf("the block says\n  %s\nwant it to say\n  %s", d.Block.Message, want)
				}
			}
		})
	}
	// A name of exactly the list's width is held, and so is one with a space
	// inside it.
	in := salesFiles()
	in.Source.Files.Matching = append(in.Source.Files.Matching,
		plan.File{Name: strings.Repeat("n", 450), NameParts: []string{"10", "north"}}, plan.File{Name: "2026/sales 10 north.csv", NameParts: []string{"10", "north"}})
	if d := plan.Decide(in); d.Block != nil {
		t.Errorf("a name of 450 characters and one with spaces inside it are blocked: %+v", d.Block)
	}
}
