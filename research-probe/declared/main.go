// Command declared runs the statements of a file, one per "-- " block, on the
// DuckDB go.mod pins, opened as scoot opens it, and prints each result or
// error whole. Unlike ../main.go it quotes text, so that an empty value, a
// space, a byte-order mark and NULL can be told apart, and it can time each
// statement. Throwaway, for docs/research/csv-parquet-declared-reads.md.
//
//	go run ./research-probe/declared [-time] [-only title] statements.sql [directory]
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/druarnfield/scoot/internal/duck"
)

func main() {
	timed := flag.Bool("time", false, "print each statement's time and the process's peak memory")
	only := flag.String("only", "", "run only the blocks whose title contains this")
	flag.Parse()
	src, err := os.ReadFile(flag.Arg(0))
	check(err)
	if dir := flag.Arg(1); dir != "" {
		check(os.Chdir(dir))
	}
	ctx := context.Background()
	db, err := duck.Open(ctx, duck.Options{})
	check(err)
	defer db.Close()
	db.SetMaxOpenConns(1)
	fmt.Printf("DuckDB %s on %s\n", db.Version, db.Platform)

	for _, block := range strings.Split("\n"+string(src), "\n-- ")[1:] {
		title, q, _ := strings.Cut(block, "\n")
		if !strings.Contains(title, *only) {
			continue
		}
		q = strings.TrimSpace(q)
		fmt.Printf("\n=== %s\n", title)
		if !*timed {
			fmt.Println(q)
		}
		resetPeak()
		start := time.Now()
		run(ctx, db, q)
		if *timed {
			fmt.Printf("[%.2fs, peak memory %s]\n", time.Since(start).Seconds(), peak())
		}
	}
}

func run(ctx context.Context, db *duck.DB, q string) {
	rows, err := db.QueryContext(ctx, q)
	if err != nil {
		fmt.Printf("ERROR: %s\n", clip(err.Error()))
		return
	}
	defer rows.Close()
	cols, err := rows.Columns()
	check(err)
	if len(cols) > 0 {
		fmt.Printf("%q\n", cols)
	}
	n := 0
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			fmt.Printf("SCAN ERROR: %v\n", err)
			return
		}
		if n++; n <= 60 {
			parts := make([]string, len(vals))
			for i, v := range vals {
				switch v := v.(type) {
				case nil:
					parts[i] = "NULL"
				case string:
					parts[i] = fmt.Sprintf("%q", v)
				case []byte:
					parts[i] = fmt.Sprintf("bytes %q", v)
				default:
					parts[i] = fmt.Sprint(v)
				}
			}
			fmt.Println("  " + strings.Join(parts, " | "))
		}
	}
	if err := rows.Err(); err != nil {
		fmt.Printf("ERROR: %s\n", clip(err.Error()))
	}
	fmt.Printf("(%d rows)\n", n)
}

// clip cuts the middle out of an error that quotes a long stretch of a file.
func clip(s string) string {
	if len(s) <= 4000 {
		return s
	}
	return fmt.Sprintf("%s\n[... %d bytes of the error left out ...]\n%s", s[:300], len(s)-2300, s[len(s)-2000:])
}

// resetPeak starts the kernel's peak-memory count for this process again.
func resetPeak() { _ = os.WriteFile("/proc/self/clear_refs", []byte("5"), 0) }

func peak() string {
	status, _ := os.ReadFile("/proc/self/status")
	for _, line := range strings.Split(string(status), "\n") {
		if v, ok := strings.CutPrefix(line, "VmHWM:"); ok {
			return strings.TrimSpace(v)
		}
	}
	return "unknown"
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}
