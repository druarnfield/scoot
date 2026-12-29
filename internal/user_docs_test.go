package internal_test

// The user documentation (spec #458): the pages of docs/tutorials, docs/how-to,
// docs/reference and docs/explanation, and the index docs/README.md. These
// tests walk the folders, so a new page is held by them the day it is added
// and no line here names it. Each rule is a function from a page's text to
// what is wrong with it, tried here on pages made up for the purpose and then
// put to every page there is.

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// docsIndex is the index of the user documentation.
const docsIndex = "docs/README.md"

// modeFolders are the four folders of the user documentation, one for each
// mode of page. One that would be empty is not made.
var modeFolders = []string{"docs/tutorials", "docs/how-to", "docs/reference", "docs/explanation"}

// modePages are the pages of the four folders, as paths from the root of the
// repository, sorted.
func modePages(t *testing.T) []string {
	t.Helper()
	var pages []string
	for _, folder := range modeFolders {
		err := filepath.WalkDir(filepath.Join("..", folder), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				if os.IsNotExist(err) {
					return fs.SkipAll
				}
				return err
			}
			if !d.IsDir() && strings.HasSuffix(path, ".md") {
				rel, _ := filepath.Rel("..", path)
				pages = append(pages, filepath.ToSlash(rel))
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	slices.Sort(pages)
	return pages
}

// The walk finds the pages: a walk that found none would pass every rule.
func TestDocsPagesAreFound(t *testing.T) {
	pages := modePages(t)
	if !slices.Contains(pages, "docs/reference/project-file.md") {
		t.Errorf("the walk of %v found %v, and not docs/reference/project-file.md", modeFolders, pages)
	}
	for _, page := range pages {
		if strings.Count(page, "/") != 2 {
			t.Errorf("%s: a page stands in its mode's folder, not in a folder below it", page)
		}
	}
}

// proseOf is a page's text with its code taken out, blocks and spans alike:
// what stands in code is no link and no heading.
func proseOf(text string) string {
	var out []string
	code := false
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			code = !code
			out = append(out, "")
			continue
		}
		if code {
			line = ""
		}
		out = append(out, inlineCode.ReplaceAllString(line, "``"))
	}
	return strings.Join(out, "\n")
}

var (
	inlineCode    = regexp.MustCompile("`[^`]*`")
	docLink       = regexp.MustCompile(`\]\(([^)\s]+)\)`)
	docHeading    = regexp.MustCompile(`(?m)^#{1,6} +(.+?)\s*$`)
	linkInTitle   = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	notInAnAnchor = regexp.MustCompile(`[^\p{L}\p{N} _-]`)
)

// docAnchors are the anchors of a page's headings as GitHub makes them: lower
// case, punctuation dropped, each space a hyphen, and a number after the
// second heading of one name.
func docAnchors(text string) map[string]bool {
	anchors := map[string]bool{}
	seen := map[string]int{}
	code := false
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			code = !code
		}
		m := docHeading.FindStringSubmatch(line)
		if code || m == nil {
			continue
		}
		title := linkInTitle.ReplaceAllString(m[1], "$1")
		anchor := strings.ReplaceAll(notInAnAnchor.ReplaceAllString(strings.ToLower(title), ""), " ", "-")
		if n := seen[anchor]; n > 0 {
			anchors[anchor+"-"+strconv.Itoa(n)] = true
		} else {
			anchors[anchor] = true
		}
		seen[anchor]++
	}
	return anchors
}

// docLinkProblems are the links of a page that do not land: the file is not
// there, or it is a Markdown file with no heading of the anchor. root is the
// root of the repository and page the page's path from it. A link to another
// site is not followed.
func docLinkProblems(root, page, text string) []string {
	var problems []string
	for _, m := range docLink.FindAllStringSubmatch(proseOf(text), -1) {
		link := m[1]
		if strings.Contains(link, "://") || strings.HasPrefix(link, "mailto:") {
			continue
		}
		file, anchor, _ := strings.Cut(link, "#")
		target, targetText := page, text
		if file != "" {
			target = filepath.ToSlash(filepath.Join(filepath.Dir(page), file))
			data, err := os.ReadFile(filepath.Join(root, target))
			if err != nil {
				if info, statErr := os.Stat(filepath.Join(root, target)); statErr == nil && info.IsDir() {
					continue
				}
				problems = append(problems, page+" links "+link+": there is no "+target)
				continue
			}
			targetText = string(data)
		}
		if anchor != "" && strings.HasSuffix(target, ".md") && !docAnchors(targetText)[anchor] {
			problems = append(problems, page+" links "+link+": "+target+" has no heading with the anchor #"+anchor)
		}
	}
	return problems
}

func TestDocsLinkRuleFindsALinkThatDoesNotLand(t *testing.T) {
	root := t.TempDir()
	write := func(path, text string) {
		t.Helper()
		full := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("GLOSSARY.md", "# Glossary\n")
	write("schemas/project.schema.json", "{}")
	write("docs/reference/other.md", "# Other\n\n## How long runs are kept\n\n## `status`, and [its record](x.md)\n\n## Twice\n\n## Twice\n\n```\n## Not a heading\n```\n")
	for _, c := range []struct {
		name, text string
		problems   int
	}{
		{"a page that is there", "[other](other.md) and [the glossary](../../GLOSSARY.md)", 0},
		{"a file that is no page", "[the schema](../../schemas/project.schema.json) in [`schemas/`](../../schemas/)", 0},
		{"another site", "[site](https://example.com/nothing#none)", 0},
		{"a page that is not there", "[gone](gone.md)", 1},
		{"a heading of another page", "[kept](other.md#how-long-runs-are-kept)", 0},
		{"a heading with code and a link in it", "[status](other.md#status-and-its-record)", 0},
		{"the second heading of one name", "[first](other.md#twice) and [second](other.md#twice-1)", 0},
		{"a third heading of one name, where there are two", "[third](other.md#twice-2)", 1},
		{"a heading that is not there", "[kept](other.md#how-long-runs-were-kept)", 1},
		{"a heading that is in a block of code", "[no](other.md#not-a-heading)", 1},
		{"a heading of the page itself", "# Page\n\n## The keys\n\n[keys](#the-keys)", 0},
		{"a heading the page itself lacks", "# Page\n\n[keys](#the-keys)", 1},
		{"a link written in code", "`[gone](gone.md)`\n\n```\n[gone](gone.md)\n```", 0},
	} {
		if got := docLinkProblems(root, "docs/reference/page.md", c.text); len(got) != c.problems {
			t.Errorf("%s: %d problems, want %d: %v", c.name, len(got), c.problems, got)
		}
	}
}

// Every link lands, on every page of the four folders, the index and the
// README, and on the documents that stand directly in docs/: the guides send
// their readers to the pages made from them for as long as they stay.
func TestDocsLinksLand(t *testing.T) {
	pages := append(modePages(t), "README.md")
	loose, err := filepath.Glob(filepath.Join("..", "docs", "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range loose {
		pages = append(pages, "docs/"+filepath.Base(path))
	}
	if !slices.Contains(pages, docsIndex) {
		t.Errorf("there is no %s", docsIndex)
	}
	for _, page := range pages {
		for _, problem := range docLinkProblems("..", page, readDoc(t, page)) {
			t.Error(problem)
		}
	}
}

// longestPage is how long a page may be (spec #458, section 8).
const longestPage = 300

// lookupTables are the pages that are one table to look a thing up in, which
// may be longer: the page of codes.
var lookupTables = []string{"docs/reference/codes.md"}

// docLengthProblem says so when a page is longer than a page may be.
func docLengthProblem(page, text string) string {
	lines := strings.Count(strings.TrimRight(text, "\n"), "\n") + 1
	if lines <= longestPage || slices.Contains(lookupTables, page) {
		return ""
	}
	return page + " has " + strconv.Itoa(lines) + " lines: a page over " + strconv.Itoa(longestPage) + " is split"
}

func TestDocsLengthRuleFindsALongPage(t *testing.T) {
	long := strings.Repeat("a line\n", longestPage+1)
	for _, c := range []struct {
		name, page, text string
		long             bool
	}{
		{"a page of 300 lines", "docs/reference/a.md", strings.Repeat("a line\n", longestPage), false},
		{"a page of 301 lines", "docs/reference/a.md", long, true},
		{"the page of codes", "docs/reference/codes.md", long, false},
		{"a page of the same name in another folder", "docs/how-to/codes.md", long, true},
	} {
		if got := docLengthProblem(c.page, c.text); (got != "") != c.long {
			t.Errorf("%s: %q", c.name, got)
		}
	}
}

// No page is over 300 lines but a lookup table.
func TestDocsNoPageIsOver300Lines(t *testing.T) {
	for _, page := range append(modePages(t), docsIndex) {
		if problem := docLengthProblem(page, readDoc(t, page)); problem != "" {
			t.Error(problem)
		}
	}
}
