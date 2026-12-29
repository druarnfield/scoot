package definition

import (
	"fmt"
	"strings"

	"github.com/druarnfield/scoot/internal/sqltext"
)

// GroupValue is a grouping column whose values are given as text: its name in
// the target and its type there, and whether that is a text type.
type GroupValue struct {
	Name, Type string
	Text       bool
}

// DeleteGroupsOf is the statement that deletes from a target every row of the
// groups given, under a table lock: each group is a text for each grouping
// column, in their order, and none is NULL. Each text is cast to its column's
// type and the server compares, a text type's under the collation of the
// target's database, which is what a column of it has.
//
// A text the type cannot hold as it is, one too long or with a character its
// code page lacks, is the value of no row. The cast would cut it or put
// another character in its place, and it would then name another group, so
// such a text matches nothing.
func DeleteGroupsOf(target Table, columns []GroupValue, collation string, groups [][]string) string {
	const exactly = "Latin1_General_100_BIN2"
	names, same := make([]string, len(columns)), []string{}
	for i, c := range columns {
		names[i] = fmt.Sprintf("v%d", i)
		given := "k." + names[i]
		if !c.Text {
			same = append(same, fmt.Sprintf("t.%s = CAST(%s AS %s)", sqltext.Bracket(c.Name), given, c.Type))
			continue
		}
		cast := fmt.Sprintf("CAST(%s COLLATE %s AS %s)", given, collation, c.Type)
		same = append(same, fmt.Sprintf("t.%s = %s", sqltext.Bracket(c.Name), cast),
			fmt.Sprintf("CAST(%s AS nvarchar(4000)) COLLATE %s = %s COLLATE %s", cast, exactly, given, exactly))
	}
	rows := make([]string, len(groups))
	for i, group := range groups {
		texts := make([]string, len(group))
		for j, text := range group {
			texts[j] = sqltext.NString(text)
		}
		rows[i] = "(" + strings.Join(texts, ", ") + ")"
	}
	return fmt.Sprintf("DELETE t FROM %s AS t WITH (TABLOCK) WHERE EXISTS (SELECT 1 FROM (VALUES %s) AS k (%s) WHERE %s)",
		target.Quoted(), strings.Join(rows, ", "), strings.Join(names, ", "), strings.Join(same, " AND "))
}
