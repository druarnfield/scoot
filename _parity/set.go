package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/druarnfield/scoot/internal/ssas"
)

// query is one query of a set.
type query struct {
	// name is the query's file, from the set's directory.
	name      string
	statement string
	server    server
	// readings are how scoot reads the columns that declare no type, by the
	// server's name: what a pipeline says in a column override.
	readings map[string]ssas.Reading
}

// server is the database the queries of one directory go to.
type server struct {
	host           string
	port           int
	database       string
	user, password string
}

// config is the server as scoot is told of it.
func (s server) config() ssas.Config {
	return ssas.Config{Host: s.host, Port: s.port, Database: s.database, User: s.user, Password: s.password}
}

var notInAVariable = regexp.MustCompile(`[^A-Z0-9]+`)

// readSet reads the set: each directory in it is one database, whose queries
// are its .dax and .mdx files, and whose address is in the environment. The
// queries to be timed are apart, in the directory "timed" of the database's.
func readSet(dir string, timed bool, getenv func(string) string) ([]query, error) {
	below := "."
	if timed {
		below = "timed"
	}
	var set []query
	for _, pattern := range []string{"*.dax", "*.mdx"} {
		files, err := filepath.Glob(filepath.Join(dir, "*", below, pattern))
		if err != nil {
			return nil, err
		}
		for _, file := range files {
			name, err := filepath.Rel(dir, file)
			if err != nil {
				return nil, err
			}
			text, err := os.ReadFile(file)
			if err != nil {
				return nil, err
			}
			database, _, _ := strings.Cut(filepath.ToSlash(name), "/")
			srv, err := readServer(database, getenv)
			if err != nil {
				return nil, err
			}
			q := query{name: filepath.ToSlash(name), statement: strings.TrimSpace(strings.TrimPrefix(string(text), "\ufeff")), server: srv}
			if q.readings, err = readReadings(q.statement); err != nil {
				return nil, fmt.Errorf("%s: %w", q.name, err)
			}
			set = append(set, q)
		}
	}
	if set == nil {
		return nil, fmt.Errorf("%s holds no query: a query is a .dax or .mdx file in a directory named for its database, or with -timed in the directory timed of that one", dir)
	}
	slices.SortFunc(set, func(a, b query) int { return strings.Compare(a.name, b.name) })
	return set, nil
}

// readServer reads the address of the database a directory is named for:
// SSAS_HOST and the account serve every directory, and SSAS_<DIRECTORY>_PORT
// and _DATABASE are its own.
func readServer(dir string, getenv func(string) string) (server, error) {
	own := "SSAS_" + notInAVariable.ReplaceAllString(strings.ToUpper(dir), "_")
	var missing []string
	get := func(name string) string {
		v := getenv(name)
		if v == "" {
			missing = append(missing, name)
		}
		return v
	}
	s := server{
		host: get("SSAS_HOST"), user: get("SSAS_USER"), password: get("SSAS_PASSWORD"),
		database: get(own + "_DATABASE"),
	}
	port := get(own + "_PORT")
	if missing != nil {
		return server{}, fmt.Errorf("not set: %s", strings.Join(missing, ", "))
	}
	var err error
	if s.port, err = strconv.Atoi(port); err != nil {
		return server{}, fmt.Errorf("%s_PORT is not a number", own)
	}
	return s, nil
}

// readingLine is a comment in a query that says how scoot reads a column that
// declares no type: "-- read [Measures].[Size] as text".
var (
	readingLine    = regexp.MustCompile(`(?m)^--\s*read\s+(.+?)\s+as\s+(.+?)\s*$`)
	decimalReading = regexp.MustCompile(`^decimal\((\d+),\s*(\d+)\)$`)
)

func readReadings(statement string) (map[string]ssas.Reading, error) {
	readings := map[string]ssas.Reading{}
	for _, m := range readingLine.FindAllStringSubmatch(statement, -1) {
		var r ssas.Reading
		switch d := decimalReading.FindStringSubmatch(m[2]); {
		case m[2] == "text":
			r.As = ssas.AsText
		case m[2] == "date":
			r.As = ssas.AsTime
		case d != nil:
			r.As = ssas.AsDecimal
			r.Precision, _ = strconv.Atoi(d[1])
			r.Scale, _ = strconv.Atoi(d[2])
		default:
			return nil, fmt.Errorf("a column is read as text, date or decimal(p,s), not as %s", m[2])
		}
		readings[m[1]] = r
	}
	return readings, nil
}
