package internal_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"unicode"
)

// ordinaryWords are aliases the glossary avoids for a domain concept that
// are also the plain name of something else scoot's code has to talk about.
// The test passes over them. Each needs its reason; keep the list short, and
// prefer renaming to adding a word here.
var ordinaryWords = map[string]string{
	// Avoided for Source and for Environment, which are named sets of
	// connection values.
	"connection": "an open session with a database server; the project file's load_connections counts them",
	// Avoided for Outcome, which is how a run or a pipeline run ended.
	"result": "what a command or a query returns: the contract's RunResult, PlanResult and the rest",
	"state":  "the state schema: the spec's name for _scoot and what it holds",
	// Avoided for Column override.
	"cast": "SQL's CAST, which scoot writes into the statements it generates",
	// Avoided for Group.
	"slice": "the spec's word for the rows of a staged extract one load connection sends (section 9)",
	// Avoided for Extract, Chunk and Run.
	"batch": "the spec's and ADR 0015's word for the rows the shared table function hands DuckDB at once, one DuckDB vector",
	// Avoided for Protected pipeline.
	// Avoided for Target.
	"sink": "the spec's word for what receives a run's events",
	// Avoided for Image.
	"build": "an unstamped build of the engine: dev_build is the code of doctor's warning for one",
	// Avoided for Full.
	"reload": "discard_and_reload is an action in plan's JSON contract",
	// Avoided for Run record.
	"history": "one pipeline's history, a view of status: the contract's history field and the --history flag, as issues 265 and 275 name them",
	// Avoided for Definition change.
	"migration": "a change of the state schema from one version to the next, as the spec and ADRs call it",
}

// TestNamesKeepToTheGlossary fails when a package-level or exported name in
// scoot's own code uses a word the glossary says to avoid (docs/agents/
// domain.md: "Don't drift to synonyms the glossary explicitly avoids").
//
// It reads the _Avoid_ line of every entry of GLOSSARY.md. An alias the
// glossary qualifies is not checked, because only a reader can tell which
// meaning a name has: one with a note in brackets ("Schema (a schema is the
// SQL Server namespace a target sits in)") or one in quotes with the use that
// is meant ("swap" for the last stage).
func TestNamesKeepToTheGlossary(t *testing.T) {
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	glossary, err := os.ReadFile(filepath.Join(root, "GLOSSARY.md"))
	if err != nil {
		t.Fatal(err)
	}
	avoided := avoidedAliases(string(glossary))
	if len(avoided) < 20 {
		t.Fatalf("read only %d avoided aliases from GLOSSARY.md; has the format of its _Avoid_ lines changed?", len(avoided))
	}
	for word := range ordinaryWords {
		found := false
		for _, a := range avoided {
			found = found || strings.Join(a.words, " ") == word
		}
		if !found {
			t.Errorf("ordinaryWords allows %q, which the glossary does not avoid: remove it", word)
		}
	}

	var problems []string
	for _, id := range declaredNames(t, root) {
		words := nameWords(id.name)
		for _, a := range avoided {
			if _, ordinary := ordinaryWords[strings.Join(a.words, " ")]; ordinary {
				continue
			}
			if containsRun(words, a.words) {
				problems = append(problems, id.pos+": "+id.name+" uses \""+a.text+"\"; the glossary says to avoid it for "+a.term)
			}
		}
	}
	sort.Strings(problems)
	for _, p := range problems {
		t.Error(p)
	}
}

// alias is one avoided alias: its words in lower case, as the glossary
// writes it, and the term to use in its place.
type alias struct {
	words []string
	text  string
	term  string
}

var (
	termLine  = regexp.MustCompile(`^\*\*(.+)\*\*:`)
	avoidLine = regexp.MustCompile(`^_Avoid_:\s*(.+)$`)
)

// avoidedAliases reads the aliases a glossary's _Avoid_ lines list that can
// be checked mechanically: the unqualified ones.
func avoidedAliases(glossary string) []alias {
	var out []alias
	term := ""
	for _, line := range strings.Split(glossary, "\n") {
		if m := termLine.FindStringSubmatch(line); m != nil {
			term = m[1]
			continue
		}
		m := avoidLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		for _, item := range splitOutsideBrackets(m[1]) {
			item = strings.TrimSpace(item)
			// A qualified alias: see TestNamesKeepToTheGlossary.
			if item == "" || strings.ContainsAny(item, `("`) || strings.Contains(item, " as a description of ") {
				continue
			}
			words := strings.FieldsFunc(strings.ToLower(item), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
			if len(words) == 0 {
				continue
			}
			// An alias two entries avoid is checked once, for both.
			if i := slices.IndexFunc(out, func(a alias) bool { return slices.Equal(a.words, words) }); i >= 0 {
				out[i].term += " and " + term
				continue
			}
			out = append(out, alias{words: words, text: item, term: term})
		}
	}
	return out
}

// splitOutsideBrackets splits a list at each comma or semicolon that is not
// inside round brackets.
func splitOutsideBrackets(list string) []string {
	var out []string
	depth, start := 0, 0
	for i, r := range list {
		switch {
		case r == '(':
			depth++
		case r == ')':
			depth--
		case (r == ',' || r == ';') && depth == 0:
			out = append(out, list[start:i])
			start = i + 1
		}
	}
	return append(out, list[start:])
}

// nameWords splits a Go name into its words, in lower case: at each
// underscore, before each capital that follows a small letter or a digit,
// and before the last capital of a run of them that a small letter follows
// (DDLFor is ddl, for).
func nameWords(name string) []string {
	var words []string
	runes := []rune(name)
	start := 0
	flush := func(end int) {
		if end > start {
			words = append(words, strings.ToLower(string(runes[start:end])))
		}
		start = end
	}
	for i, r := range runes {
		switch {
		case r == '_':
			flush(i)
			start = i + 1
		case i > 0 && unicode.IsUpper(r) && (unicode.IsLower(runes[i-1]) || unicode.IsDigit(runes[i-1])):
			flush(i)
		case i > 0 && unicode.IsUpper(r) && unicode.IsUpper(runes[i-1]) && i+1 < len(runes) && unicode.IsLower(runes[i+1]):
			flush(i)
		}
	}
	flush(len(runes))
	return words
}

func TestNameWords(t *testing.T) {
	for name, want := range map[string]string{
		"runKey": "run key", "DDLFor": "ddl for", "EnvMSSQL2017Host": "env mssql2017 host", "load_type": "load type",
		"Jobs": "jobs", "tempTable": "temp table", "X": "x", "parseTSQL": "parse tsql",
	} {
		if got := strings.Join(nameWords(name), " "); got != want {
			t.Errorf("nameWords(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestAvoidedAliases(t *testing.T) {
	got := avoidedAliases(`**Thing**:
What it is.
_Avoid_: Job, load type; "swap" for the last stage, Schema (a schema is a namespace, not this), truncate-and-load, replace-all as a description of full
`)
	var texts []string
	for _, a := range got {
		if a.term != "Thing" {
			t.Errorf("%q is avoided for %q, want Thing", a.text, a.term)
		}
		texts = append(texts, strings.Join(a.words, " "))
	}
	if want := "job|load type|truncate and load"; strings.Join(texts, "|") != want {
		t.Errorf("got %q, want %q", strings.Join(texts, "|"), want)
	}
}

// containsRun reports whether the words of an alias appear in a name, in
// order and next to each other. A plural counts: jobs is job.
func containsRun(name, run []string) bool {
	for i := 0; i+len(run) <= len(name); i++ {
		match := true
		for j, w := range run {
			got := name[i+j]
			if got != w && !(j == len(run)-1 && got == w+"s") {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}

type declared struct {
	name string
	// pos is file:line, relative to the root.
	pos string
}

// outsideTheModule says whether a directory below root holds none of the
// module's own code: a hidden or underscore directory, testdata, spikes, or a
// nested module (a changed driver in third_party).
func outsideTheModule(root, path string) bool {
	if path == root {
		return false
	}
	name := filepath.Base(path)
	if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") || name == "testdata" || name == "spikes" {
		return true
	}
	_, err := os.Stat(filepath.Join(path, "go.mod"))
	return err == nil
}

// declaredNames lists the names the test holds to the glossary, from every
// non-test Go file of the module: each package-level function, type,
// variable and constant, and each exported method, struct field and
// interface method. A local name is its function's own business.
func declaredNames(t *testing.T, root string) []declared {
	t.Helper()
	var out []declared
	fset := token.NewFileSet()
	add := func(id *ast.Ident) {
		if id == nil || id.Name == "_" {
			return
		}
		p := fset.Position(id.Pos())
		rel, _ := filepath.Rel(root, p.Filename)
		out = append(out, declared{name: id.Name, pos: filepath.ToSlash(rel) + ":" + strconv.Itoa(p.Line)})
	}
	members := func(n ast.Node) {
		ast.Inspect(n, func(n ast.Node) bool {
			var fields *ast.FieldList
			switch n := n.(type) {
			case *ast.StructType:
				fields = n.Fields
			case *ast.InterfaceType:
				fields = n.Methods
			}
			if fields != nil {
				for _, f := range fields.List {
					for _, id := range f.Names {
						if id.IsExported() {
							add(id)
						}
					}
				}
			}
			return true
		})
	}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if outsideTheModule(root, path) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		for _, decl := range file.Decls {
			switch decl := decl.(type) {
			case *ast.FuncDecl:
				if decl.Recv == nil || decl.Name.IsExported() {
					add(decl.Name)
				}
			case *ast.GenDecl:
				for _, spec := range decl.Specs {
					switch spec := spec.(type) {
					case *ast.TypeSpec:
						add(spec.Name)
						members(spec.Type)
					case *ast.ValueSpec:
						for _, id := range spec.Names {
							add(id)
						}
						if spec.Type != nil {
							members(spec.Type)
						}
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}
