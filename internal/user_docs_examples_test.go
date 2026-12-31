package internal_test

// Every YAML example of the user documentation passes scoot validate (spec
// #458, "Testing Decisions"). An example is one of two things, and says which
// in its first line:
//
//	# sources/oracle_prod.yaml     a whole file, by its path in the project
//	# part of a pipeline file      a fragment, by what it is a part of
//
// The whole files of a page make one project. A fragment is spliced into a
// known-good file of its kind. An example that is neither fails.

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"go.yaml.in/yaml/v4"
)

// docBlock is a fenced block of a page: its language, the line of the page
// its fence is on, and its lines.
type docBlock struct {
	lang  string
	line  int
	lines []string
}

func (b docBlock) text() string { return strings.Join(b.lines, "\n") + "\n" }

func docBlocks(text string) []docBlock {
	var blocks []docBlock
	var open *docBlock
	for n, line := range strings.Split(text, "\n") {
		fence := strings.HasPrefix(strings.TrimSpace(line), "```")
		switch {
		case fence && open == nil:
			open = &docBlock{lang: strings.TrimPrefix(strings.TrimSpace(line), "```"), line: n + 1}
		case fence:
			blocks = append(blocks, *open)
			open = nil
		case open != nil:
			open.lines = append(open.lines, line)
		}
	}
	return blocks
}

var (
	// A whole file starts with a comment that gives its path in the project,
	// in the comment of its language. A note may follow a colon.
	wholeFileMark = regexp.MustCompile(`^(?:#|--|//) (scoot_project\.yaml|(?:sources|pipelines|queries)/[A-Za-z0-9_./-]+)(?:: .*)?$`)
	// A fragment starts with a comment that says what it is a part of.
	fragmentMark = regexp.MustCompile(`^# part of (a pipeline file|a source file|an environment)(?:: .*)?$`)
	topLevelKey  = regexp.MustCompile(`^([a-z_]+):`)
	sourceOf     = regexp.MustCompile(`(?m)^source: *([a-z][a-z0-9_]*)`)
	queryFileOf  = regexp.MustCompile(`(?m)^\s*query_file: *([A-Za-z0-9_./-]+)`)
)

// The known-good files. A fragment is tried in each file of its kind, and
// passes when one of them takes it: the mark names the kind of file, not the
// kind of source or the strategy.
const (
	goodProjectHead = "name: finance_dw\nengine: 0.0.0\ndefault_environment: dev\nenvironments:\n  dev:\n"
	goodEnvironment = "host: {env: SCOOT_DEV_HOST}\ndatabase: analytics_dev\nuser: {env: SCOOT_DEV_USER}\npassword: {env: SCOOT_DEV_PASSWORD}\n"
)

// goodSources has a known-good source file of each source kind.
var goodSources = []struct{ kind, text string }{
	{"sqlserver", "type: sqlserver\nhost: {env: SRC_HOST}\ndatabase: sales\nuser: {env: SRC_USER}\npassword: {env: SRC_PASSWORD}\n"},
	{"oracle", "type: oracle\nhost: {env: SRC_HOST}\nservice_name: PRODPDB\nuser: {env: SRC_USER}\npassword: {env: SRC_PASSWORD}\n"},
	{"ssas", "type: ssas\nhost: {env: SRC_HOST}\ndatabase: Sales\nuser: {env: SRC_USER}\npassword: {env: SRC_PASSWORD}\n"},
	{"local", "type: local\nroot: /data/in\n"},
	{"sftp", "type: sftp\nhost: {env: SRC_HOST}\nuser: {env: SRC_USER}\nroot: /out\npassword: {env: SRC_PASSWORD}\nhost_key: ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIMadeUpForTheTestsAndNoServersKeyAtAll00000\n"},
	{"ftp", "type: ftp\nhost: {env: SRC_HOST}\nuser: {env: SRC_USER}\npassword: {env: SRC_PASSWORD}\nroot: /out\n"},
	{"s3", "type: s3\nbucket: archive\nregion: eu-west-1\naccess_key_id: {env: SRC_KEY_ID}\nsecret_access_key: {env: SRC_SECRET}\n"},
}

const goodFileColumns = "columns:\n  order_id: bigint\n  line: int\n  region: nvarchar(10)\n  changed_at: datetime2(6)\n  amount: \"decimal(18,2)\"\n"

// goodReads has what a known-good pipeline file reads, with the kind of its
// source, and goodStrategies how it loads.
var (
	goodReads = []struct{ source, text string }{
		{"sqlserver", "table: sales.orders\n"},
		{"oracle", "table: SALES.ORDERS\n"},
		{"local", "files: in/orders-*.csv\nformat: csv\n" + goodFileColumns},
		{"local", "files: in/orders-*.parquet\nformat: parquet\n"},
		{"local", "files: in/orders-*.xlsx\nformat: excel\nexcel:\n  sheet: Orders\n  every_row_has: [order_id]\n" + goodFileColumns},
		{"ssas", "query_file: orders.dax\n"},
		{"ssas", "query_file: orders.dax\nchunks:\n  type: text\n  values: [north, south]\n"},
	}
	goodStrategies = []string{
		"strategy: full\n",
		"strategy: append\n",
		"strategy: group_replace\ngroup_by: [region]\n",
		"strategy: merge\nkey: [order_id]\n",
		"strategy: merge\nkey: [order_id]\nwatermark: changed_at\n",
	}
	// readKeys are the keys of which a pipeline file has exactly one.
	pipelineReadKeys = []string{"table", "query", "query_file", "files"}
)

// splice is a known-good file with a fragment in it: each top-level key of the
// fragment takes the place of the file's own. also names keys of the file
// that go when the fragment has one of them.
func splice(good, fragment string, also ...string) string {
	given := map[string]bool{}
	for _, line := range strings.Split(fragment, "\n") {
		if m := topLevelKey.FindStringSubmatch(line); m != nil {
			given[m[1]] = true
		}
	}
	if slices.ContainsFunc(also, func(key string) bool { return given[key] }) {
		for _, key := range also {
			given[key] = true
		}
	}
	var kept []string
	dropping := false
	for _, line := range strings.Split(strings.TrimRight(good, "\n"), "\n") {
		if m := topLevelKey.FindStringSubmatch(line); m != nil {
			dropping = given[m[1]]
		}
		if !dropping {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "\n") + "\n" + fragment
}

// loginKeys are the keys that go from a known-good file with a fragment that
// says how to log in: `authentication` decides whether a user and a password
// are required or refused (issue #506), so a fragment that gives it gives
// the login whole.
func loginKeys(fragment string) []string {
	for _, line := range strings.Split(fragment, "\n") {
		if m := topLevelKey.FindStringSubmatch(line); m != nil && m[1] == "authentication" {
			return []string{"authentication", "user", "password"}
		}
	}
	return nil
}

func indented(text string) string {
	var out []string
	for _, line := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		out = append(out, "    "+line)
	}
	return strings.Join(out, "\n") + "\n"
}

// validateProblems are the problems scoot validate finds in a project of
// these files, each named by its path in the project.
func validateProblems(t *testing.T, files map[string]string) []string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		full := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var eng engine.Engine = local.New(engine.Options{})
	result, err := eng.Validate(context.Background(), engine.ValidateRequest{ProjectDir: dir})
	if err != nil {
		return []string{err.Error()}
	}
	var problems []string
	for _, p := range result.Problems {
		problems = append(problems, fmt.Sprintf("%s:%d: %s", p.Path, p.Line, p.Message))
	}
	return problems
}

// withStandIns adds a stand-in for each query file the pipelines name that
// the files do not hold: an example shows the key, not the statement.
func withStandIns(files map[string]string) map[string]string {
	out := map[string]string{}
	for name, content := range files {
		out[name] = content
	}
	for name, content := range files {
		if !strings.HasPrefix(name, "pipelines/") {
			continue
		}
		chunked := strings.Contains(content, "\nchunks:")
		for _, m := range queryFileOf.FindAllStringSubmatch(content, -1) {
			path := "queries/" + m[1]
			if _, held := out[path]; held {
				continue
			}
			switch {
			case strings.HasSuffix(path, ".sql"):
				out[path] = "SELECT order_id, line, region, changed_at FROM sales.orders\n"
			case chunked && !strings.HasPrefix(m[0], " "):
				out[path] = "EVALUATE FILTER(Orders, Orders[region] = <<chunk>>)\n"
			default:
				out[path] = "EVALUATE Orders\n"
			}
		}
	}
	return out
}

// fewest is the shortest list of problems that is not empty, or none when one
// of the tries had none.
func fewest(tries [][]string) []string {
	var best []string
	for _, problems := range tries {
		if len(problems) == 0 {
			return nil
		}
		if best == nil || len(problems) < len(best) {
			best = problems
		}
	}
	return best
}

// wholeFileProblems validates the project that a page's whole files make. A
// project file the page does not show is a known-good one. So is a source
// that a pipeline names and the page does not show: the project is tried with
// a known-good source of each kind under that name.
func wholeFileProblems(t *testing.T, files map[string]string) []string {
	t.Helper()
	files = withStandIns(files)
	if _, shown := files["scoot_project.yaml"]; !shown {
		files["scoot_project.yaml"] = goodProjectHead + indented(goodEnvironment)
	}
	var missing []string
	for name, content := range files {
		if !strings.HasPrefix(name, "pipelines/") {
			continue
		}
		if m := sourceOf.FindStringSubmatch(content); m != nil {
			if _, shown := files["sources/"+m[1]+".yaml"]; !shown && !slices.Contains(missing, m[1]) {
				missing = append(missing, m[1])
			}
		}
	}
	if len(missing) == 0 {
		return validateProblems(t, files)
	}
	var tries [][]string
	for _, good := range goodSources {
		for _, name := range missing {
			files["sources/"+name+".yaml"] = good.text
		}
		tries = append(tries, validateProblems(t, files))
	}
	return fewest(tries)
}

// fragmentProblems splices a fragment into each known-good file of its kind
// and validates the project: none when one of them takes it, and otherwise
// the problems of the file that came nearest.
func fragmentProblems(t *testing.T, kind, fragment string) []string {
	t.Helper()
	return fewest(fragmentTries(t, kind, fragment))
}

// fragmentTries are the problems of a fragment in each known-good file of its
// kind.
func fragmentTries(t *testing.T, kind, fragment string) [][]string {
	t.Helper()
	sourceName := "src"
	if m := sourceOf.FindStringSubmatch(fragment); m != nil && kind == "a pipeline file" {
		sourceName = m[1]
	}
	project := goodProjectHead + indented(goodEnvironment)
	var tries [][]string
	switch kind {
	case "an environment":
		tries = append(tries, validateProblems(t, map[string]string{
			"scoot_project.yaml": goodProjectHead + indented(splice(goodEnvironment, fragment, loginKeys(fragment)...)),
		}))
	case "a source file":
		for _, good := range goodSources {
			tries = append(tries, validateProblems(t, map[string]string{
				"scoot_project.yaml": project,
				"sources/src.yaml":   splice(good.text, fragment, loginKeys(fragment)...),
			}))
		}
	case "a pipeline file":
		for _, reads := range goodReads {
			for _, strategy := range goodStrategies {
				if reads.source == "ssas" && strings.Contains(strategy, "watermark") {
					continue // an ssas source takes no watermark
				}
				good := "source: " + sourceName + "\ntarget: staging.orders\n" + reads.text + strategy
				source := goodSources[slices.IndexFunc(goodSources, func(s struct{ kind, text string }) bool { return s.kind == reads.source })]
				tries = append(tries, validateProblems(t, withStandIns(map[string]string{
					"scoot_project.yaml":              project,
					"sources/" + sourceName + ".yaml": source.text,
					"pipelines/example.yaml":          splice(good, fragment, pipelineReadKeys...),
				})))
			}
		}
	}
	return tries
}

// keyAndColon is a first line that sets a key, as YAML does.
var keyAndColon = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*:(\s|$)`)

// isYAMLMapping says whether a block's text reads as YAML that sets keys. A
// line that a run prints, as "sweep: compared 150 rows: 1 missing", starts
// like one and does not.
func isYAMLMapping(text string) bool {
	var mapping map[string]any
	return yaml.Unmarshal([]byte(text), &mapping) == nil && len(mapping) > 0
}

// docExampleProblems is what is wrong with the examples of a page: a YAML
// example that says neither which file it is nor what it is a part of, and
// what scoot validate finds in those that do.
func docExampleProblems(t *testing.T, page, text string) []string {
	t.Helper()
	var problems []string
	whole := map[string]string{}
	lineOf := map[string]int{}
	for _, block := range docBlocks(text) {
		first := ""
		if len(block.lines) > 0 {
			first = block.lines[0]
		}
		where := fmt.Sprintf("%s:%d", page, block.line)
		if m := wholeFileMark.FindStringSubmatch(first); m != nil {
			if _, twice := whole[m[1]]; twice {
				problems = append(problems, where+": the page shows "+m[1]+" twice: a page's whole files make one project")
			}
			whole[m[1]], lineOf[m[1]] = block.text(), block.line
			continue
		}
		if block.lang != "yaml" {
			if (keyAndColon.MatchString(first) && isYAMLMapping(block.text())) || fragmentMark.MatchString(first) {
				problems = append(problems, where+": a block that is not fenced as yaml starts as YAML does, with "+strconv.Quote(first)+
					": fence an example as yaml, so that it is validated. What a command prints is shown under the line that ran it, as \"$ scoot suggest book.xlsx\"")
			}
			continue
		}
		m := fragmentMark.FindStringSubmatch(first)
		if m == nil {
			problems = append(problems, where+": a YAML example starts with a comment that gives its path in the project, as \"# sources/oracle_prod.yaml\", "+
				"or says what it is a part of: \"# part of a pipeline file\", \"# part of a source file\" or \"# part of an environment\"")
			continue
		}
		for _, problem := range fragmentProblems(t, m[1], block.text()) {
			problems = append(problems, where+": spliced into a known-good file as part of "+m[1]+": "+problem)
		}
	}
	if len(whole) > 0 {
		for _, problem := range wholeFileProblems(t, whole) {
			at := page
			for name, line := range lineOf {
				if strings.HasPrefix(problem, name+":") {
					at = fmt.Sprintf("%s:%d", page, line)
				}
			}
			problems = append(problems, at+": "+problem)
		}
	}
	return problems
}

// A fragment that fails must fail for what it holds, so each file it is spliced
// into is valid as it stands.
func TestDocsKnownGoodFilesAreValid(t *testing.T) {
	for kind, files := range map[string]int{"an environment": 1, "a source file": len(goodSources), "a pipeline file": len(goodReads)*len(goodStrategies) - 2} {
		tries := fragmentTries(t, kind, "")
		if len(tries) != files {
			t.Errorf("%s: %d known-good files, want %d", kind, len(tries), files)
		}
		for n, problems := range tries {
			if len(problems) > 0 {
				t.Errorf("%s, known-good file %d: %v", kind, n+1, problems)
			}
		}
	}
}

func docPage(blocks ...string) string {
	return "# A page\n\nFor a reader.\n\n" + strings.Join(blocks, "\nBetween two examples.\n\n")
}

func fenced(lang string, lines ...string) string {
	return "```" + lang + "\n" + strings.Join(lines, "\n") + "\n```\n"
}

func TestDocsExampleRuleHoldsAnExampleToScootValidate(t *testing.T) {
	source := fenced("yaml", "# sources/oracle_prod.yaml", "type: oracle", "host: {env: ORACLE_PROD_HOST}", "service_name: PRODPDB",
		"user: {env: ORACLE_PROD_USER}", "password: {env: ORACLE_PROD_PASSWORD}")
	pipeline := fenced("yaml", "# pipelines/finance/orders.yaml", "source: oracle_prod", "table: SALES.ORDERS", "target: staging.orders", "strategy: full")
	for _, c := range []struct {
		name, text string
		problem    string // a part of the one problem, or none
	}{
		{"a page with no example", docPage(), ""},
		{"a block that is not YAML", docPage(fenced("", "scoot validate"), fenced("sql", "SELECT 1")), ""},
		{"an example in a block of no language", docPage(fenced("", "strategy: merge", "key: [order_id, line]")), "not fenced as yaml"},
		{"an example fenced as yml", docPage(fenced("yml", "tcps: true")), "not fenced as yaml"},
		{"an example in a block of another language, with a key and nothing after it", docPage(fenced("text", "csv:", "  delimiter: ';'")), "not fenced as yaml"},
		{"part of a file in a block of no language", docPage(fenced("", "# part of a pipeline file", "strategy: merge")), "not fenced as yaml"},
		{"a draft that a command prints, under the line that ran it", docPage(fenced("", "$ scoot suggest book.xlsx", "source:", "files: book.xlsx")), ""},
		{"a line that a run prints, which starts with a word and a colon", docPage(fenced("", "sweep: compared 150,000 rows in 476 ms: 1 missing, 1 different", "rows the source no longer has: 2")), ""},
		{"what a command prints, with a colon further on", docPage(fenced("", "orders  full  loaded: 3 rows"), fenced("json", "{\"name\": \"orders\"}")), ""},
		{"a whole project", docPage(source, pipeline), ""},
		{"a whole project file",
			docPage(fenced("yaml", "# scoot_project.yaml", "name: finance_dw", "engine: 0.3.0", "default_environment: dev", "environments:", "  dev:",
				"    host: h", "    database: d", "    user: u", "    password: {env: P}")), ""},
		{"a project file with an unknown key",
			docPage(fenced("yaml", "# scoot_project.yaml", "name: finance_dw", "engine: 0.3.0", "default_environment: dev", "environments:", "  dev:",
				"    host: h", "    database: d", "    user: u", "    password: {env: P}", "    retention: 90")), "retention"},
		{"a whole source file with a literal password",
			docPage(strings.Replace(source, "{env: ORACLE_PROD_PASSWORD}", "tiger", 1)), "password"},
		{"a whole pipeline file whose source the page does not show", docPage(pipeline), ""},
		{"a whole pipeline file that reads files, whose source the page does not show",
			docPage(fenced("yaml", "# pipelines/sales/events.yaml", "source: sales_share", "files: events/*.parquet", "format: parquet",
				"target: staging.events", "strategy: append")), ""},
		{"a whole pipeline file with no strategy",
			docPage(source, strings.Replace(pipeline, "strategy: full\n", "", 1)), "strategy"},
		{"a pipeline file and its query file",
			docPage(source, fenced("yaml", "# pipelines/orders.yaml: reads a query", "source: oracle_prod", "query_file: orders.sql", "target: staging.orders", "strategy: full"),
				fenced("sql", "-- queries/orders.sql", "SELECT * FROM sales.orders")), ""},
		{"a pipeline file whose query file the page does not show",
			docPage(source, fenced("yaml", "# pipelines/orders.yaml", "source: oracle_prod", "query_file: orders.sql", "target: staging.orders", "strategy: full")), ""},
		{"one file shown twice", docPage(source, source), "twice"},
		{"an example that is neither", docPage(fenced("yaml", "strategy: merge", "key: [order_id, line]")), "starts with a comment"},
		{"an example with another comment first", docPage(fenced("yaml", "# over TCPS", "tcps: true")), "starts with a comment"},
		{"part of a pipeline file", docPage(fenced("yaml", "# part of a pipeline file", "strategy: merge", "key: [order_id, line]", "watermark: changed_at", "overlap: 2 hours")), ""},
		{"part of a pipeline file, with a note", docPage(fenced("yaml", "# part of a pipeline file: a merge", "strategy: merge", "key: [order_id, line]")), ""},
		{"part of a pipeline file that reads files", docPage(fenced("yaml", "# part of a pipeline file", "files: in/orders-*.csv", "format: csv", "settled_for: 15m")), ""},
		{"part of a pipeline file of a workbook", docPage(fenced("yaml", "# part of a pipeline file", "excel:", "  sheet: Sales", "  every_row_has: [units]", "columns:", "  units: int")), ""},
		{"part of a pipeline file of an SSAS source",
			docPage(fenced("yaml", "# part of a pipeline file", "source: sales_cube", "query_file: finance/fact_sales.dax", "chunks:", "  type: date",
				"  values: [2026-01-01, 2026-02-01]", "strategy: group_replace", "group_by: [Month]")), ""},
		{"part of a pipeline file, with a key that is not one", docPage(fenced("yaml", "# part of a pipeline file", "strategy: merge", "keys: [order_id]")), "keys"},
		{"part of a pipeline file, with a watermark and no merge", docPage(fenced("yaml", "# part of a pipeline file", "strategy: append", "watermark: changed_at")), "watermark"},
		{"part of a source file", docPage(fenced("yaml", "# part of a source file", "# over TCPS, trusting the CA in a wallet", "port: 2484", "tcps: true", "wallet: /certs/oracle-wallet")), ""},
		{"part of a source file, with keys of two kinds", docPage(fenced("yaml", "# part of a source file", "tcps: true", "bucket: archive")), "bucket"},
		{"part of an environment", docPage(fenced("yaml", "# part of an environment", "host: 10.0.4.17", "certificate: /certs/corp-ca.pem", "host_name_in_certificate: sql01.example.internal")), ""},
		{"part of an environment, with a key of a source", docPage(fenced("yaml", "# part of an environment", "tcps: true")), "tcps"},
		{"part of something else", docPage(fenced("yaml", "# part of a query", "tcps: true")), "starts with a comment"},
	} {
		got := docExampleProblems(t, "docs/reference/page.md", c.text)
		switch {
		case c.problem == "" && len(got) > 0:
			t.Errorf("%s: %v", c.name, got)
		case c.problem != "" && (len(got) == 0 || !strings.Contains(strings.Join(got, "\n"), c.problem)):
			t.Errorf("%s: no problem names %q: %v", c.name, c.problem, got)
		}
	}
}

// Every YAML example on a page of the four folders passes scoot validate.
func TestDocsExamplesPassValidate(t *testing.T) {
	examples := 0
	for _, page := range modePages(t) {
		text := readDoc(t, page)
		for _, block := range docBlocks(text) {
			if block.lang == "yaml" {
				examples++
			}
		}
		for _, problem := range docExampleProblems(t, page, text) {
			t.Error(problem)
		}
	}
	if examples == 0 {
		t.Error("no page has a YAML example: nothing was validated")
	}
}
