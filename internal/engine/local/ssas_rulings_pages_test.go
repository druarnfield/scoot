package local_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// What docs/reference/ssas-types.md promises of a 4-byte real beyond the
// value in a float column: a target loaded before the reader read a real as
// itself, and a column override.

// A merge whose key, or a group replace whose group_by, is a 4-byte real
// does not find the rows an older release landed, which are the doubles of
// the printed digits: they stay beside the new ones, until one full refresh.
// The same digits declared xsd:double land what the older release landed.
func TestRowsKeyedOrGroupedByARealStayBesideTheNewUntilAFullRefresh(t *testing.T) {
	t.Parallel()
	const (
		old = "0x3FB999999DE51C94"
		now = "0x3FB99999A0000000"
		// 1.5 is the same value read either way, so its row is replaced.
		exact = "0x3FF8000000000000|new"
	)
	for name, rest := range map[string]string{
		"merge":         "strategy: merge\nkey: [Single]\n",
		"group_replace": "strategy: group_replace\ngroup_by: [Single]\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newCube(t, rest)
			serve := func(single, note string) {
				c.serve([]xmlatest.Field{{Name: "Single", Type: single}, {Name: "Note", Type: "xsd:string"}},
					[]string{"1.00000001E-1", note}, []string{"1.5E0", note})
			}
			lands := func(when string, want ...string) {
				t.Helper()
				if got := c.landed(floatBits("Single"), "Note"); !slices.Equal(got, want) {
					t.Errorf("%s the target's rows:\n got %q\nwant %q", when, got, want)
				}
			}

			serve("xsd:double", "old")
			result, err := c.run(t)
			succeeded(t, result, err)
			lands("after the older reading", old+"|old", "0x3FF8000000000000|old")

			serve("xsd:float", "new")
			result, err = c.run(t)
			succeeded(t, result, err)
			lands("after the next run", old+"|old", now+"|new", exact)

			result, _, err = runWith(t, env(c.vars), engine.RunRequest{ProjectDir: c.dir, FullRefresh: true}, nil)
			succeeded(t, result, err)
			lands("after a full refresh", now+"|new", exact)
		})
	}
}

// A declared real overridden to a text type is the text of the widened
// value, up to 17 digits, and a NaN is the text nan. A type with room for the
// nine printed digits alone fails the check.
func TestADeclaredRealOverriddenToTextIsTheTextOfTheWidenedValue(t *testing.T) {
	t.Parallel()
	typed := func(typ string) *cube {
		c := newCube(t, fmt.Sprintf("strategy: full\ncolumns: {Single: {type: %q}}\n", typ))
		c.serve(singleAndRatio, []string{"1", "1.00000001E-1", "1"}, []string{"2", "-1.17549435E-38", "1"}, []string{"3", "NaN", "1"}, []string{"4", "-0", "1"})
		return c
	}

	c := typed("nvarchar(30)")
	result, err := c.run(t)
	succeeded(t, result, err)
	want := []string{"1|0.10000000149011612", "2|-1.1754943508222875e-38", "3|nan", "4|0.0"}
	if got := c.landed("Id", "Single"); !slices.Equal(got, want) {
		t.Errorf("the target's rows:\n got %q\nwant %q", got, want)
	}

	c = typed("nvarchar(15)")
	result, err = c.run(t)
	says(t, failedPipeline(t, result, err, engine.FailCheckFailed).Error.Message, "Single", "nvarchar(15)")
}

// An override to real lands the real the server holds, which is what the
// printed digits landed too, and a NaN fails the check as in a float column.
func TestADeclaredRealOverriddenToRealIsTheRealItself(t *testing.T) {
	t.Parallel()
	c := newCube(t, "strategy: full\ncolumns: {Single: {type: real}, Ratio: {type: real}}\n")
	c.serve(singleAndRatio, []string{"1", "1.00000001E-1", "1.00000001E-1"}, []string{"2", "-0", "-0"})
	result, err := c.run(t)
	succeeded(t, result, err)
	bits := func(column string) string {
		return "CONVERT(varchar(10), CONVERT(binary(4), " + bracketed(column) + "), 1)"
	}
	if got, want := c.landed("Id", bits("Single"), bits("Ratio")), []string{"1|0x3DCCCCCD|0x3DCCCCCD", "2|0x00000000|0x00000000"}; !slices.Equal(got, want) {
		t.Errorf("the target's rows:\n got %q\nwant %q", got, want)
	}

	c.serve(singleAndRatio, []string{"1", "NaN", "1"})
	result, err = c.run(t)
	says(t, failedPipeline(t, result, err, engine.FailCheckFailed).Error.Message, "Single")
}
