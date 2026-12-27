package mssql

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/druarnfield/scoot/internal/sqltext"
)

// sameTextBatch is how many texts one INSERT of SameText holds: a table
// value constructor takes 1,000.
const sameTextBatch = 1000

// SameText asks the server which texts are one value in a column of a text
// type with the collation given, as its = and its GROUP BY have it: whether
// case, accents and trailing spaces count is the collation's, and no rule in
// scoot could be trusted to agree. It gives each text a number, which two
// texts share when they are one value. Nothing is asked where all the texts
// are written alike.
func SameText(ctx context.Context, r Executor, collation, typ string, texts []string) ([]int64, error) {
	if !collationName.MatchString(collation) {
		return nil, fmt.Errorf("%q is not a collation's name", collation)
	}
	distinct := slices.Compact(slices.Sorted(slices.Values(texts)))
	number := make(map[string]int64, len(distinct))
	if len(distinct) > 1 {
		var b strings.Builder
		// The texts are kept as they are, and compared only in the last
		// statement, as the column has them: a varchar's code page is its
		// collation's.
		b.WriteString("SET NOCOUNT ON;\nDECLARE @t TABLE (i int NOT NULL PRIMARY KEY, v nvarchar(4000) COLLATE Latin1_General_100_BIN2 NOT NULL);\n")
		for start := 0; start < len(distinct); start += sameTextBatch {
			b.WriteString("INSERT INTO @t (i, v) VALUES ")
			for i, text := range distinct[start:min(start+sameTextBatch, len(distinct))] {
				if i > 0 {
					b.WriteString(", ")
				}
				fmt.Fprintf(&b, "(%d, %s)", start+i, sqltext.NString(text))
			}
			b.WriteString(";\n")
		}
		fmt.Fprintf(&b, "SELECT i, MIN(i) OVER (PARTITION BY CAST(v COLLATE %s AS %s)) AS same FROM @t ORDER BY i", collation, typ)
		rows, err := r.Query(ctx, b.String())
		if err != nil {
			return nil, err
		}
		if len(rows) != len(distinct) {
			return nil, fmt.Errorf("the server compared %d texts and answered for %d", len(distinct), len(rows))
		}
		for i, row := range rows {
			number[distinct[i]] = Int(row[1])
		}
	}
	out := make([]int64, len(texts))
	for i, text := range texts {
		out[i] = number[text]
	}
	return out, nil
}
