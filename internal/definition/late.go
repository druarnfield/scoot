package definition

import (
	"fmt"
	"strings"

	"github.com/druarnfield/scoot/internal/sqltext"
)

// LateRows is the query that counts the late rows of a load table: those with
// a value in the column below, less those the target already holds with the
// same key and the same value of its watermark column, which were merely read
// again. Its one row is how many there are and the lowest value of below, as
// text: NULL when there are none, and a rowversion without the 0x. def is the
// load table's definition, whose types and names are the target's, and key and
// watermark are columns of it as it spells them. below, whose type is
// belowType, holds the watermark as the source has it, which the target's
// column may have rounded.
func LateRows(target, load Table, key []string, watermark, below, belowType string) string {
	held := make([]string, 0, len(key)+1)
	for _, name := range append(append([]string{}, key...), watermark) {
		column := sqltext.Bracket(name)
		held = append(held, "t."+column+" = l."+column)
	}
	lowest := "l." + sqltext.Bracket(below)
	return fmt.Sprintf("SELECT COUNT_BIG(*), CONVERT(nvarchar(60), MIN(%s)%s) FROM %s AS l WHERE %[1]s IS NOT NULL AND NOT EXISTS (SELECT 1 FROM %[4]s AS t WHERE %s)",
		lowest, writtenStyle(belowType), load.Quoted(), target.Quoted(), strings.Join(held, " AND "))
}
