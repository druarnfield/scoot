// Command research-probe runs SQL statements, one per "-- " block in a file,
// against the DuckDB go.mod pins, opened as internal/duck opens it, and
// prints each result or error. Throwaway, for docs/research.
package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/druarnfield/scoot/internal/duck"
)

func main() {
	ctx := context.Background()
	db, err := duck.Open(ctx, duck.Options{})
	if err != nil {
		panic(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	fmt.Printf("DuckDB %s on %s\n", db.Version, db.Platform)
	src, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	if len(os.Args) > 2 {
		if err := os.Chdir(os.Args[2]); err != nil {
			panic(err)
		}
	}
	for _, block := range strings.Split(string(src), "\n-- ")[1:] {
		title, q, _ := strings.Cut(block, "\n")
		q = strings.TrimSpace(q)
		fmt.Printf("\n=== %s\n%s\n", title, q)
		rows, err := db.QueryContext(ctx, q)
		if err != nil {
			fmt.Printf("ERROR: %v\n", err)
			continue
		}
		cols, _ := rows.Columns()
		fmt.Println(strings.Join(cols, " | "))
		n := 0
		for rows.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				fmt.Printf("SCAN ERROR: %v\n", err)
				break
			}
			parts := make([]string, len(vals))
			for i, v := range vals {
				parts[i] = fmt.Sprintf("%v", v)
				if b, ok := v.([]byte); ok {
					parts[i] = string(b)
				}
			}
			if n < 40 {
				fmt.Println(strings.Join(parts, " | "))
			}
			n++
		}
		if err := rows.Err(); err != nil {
			fmt.Printf("ERROR: %v\n", err)
		}
		rows.Close()
		fmt.Printf("(%d rows)\n", n)
	}
}
