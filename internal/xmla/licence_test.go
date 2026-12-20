package xmla_test

// Spec #123, section 14, "Licence": the package directory carries its own
// Apache-2.0 LICENSE and an attribution file naming the fork and its
// upstream, and each ported file says where it came from.

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestThePackageCarriesItsOwnApacheLicence(t *testing.T) {
	licence := read(t, "LICENSE")
	for _, want := range []string{"Apache License", "Version 2.0, January 2004", "END OF TERMS AND CONDITIONS"} {
		if !strings.Contains(licence, want) {
			t.Errorf("LICENSE lacks %q", want)
		}
	}
}

func TestTheAttributionNamesTheForkAndItsUpstream(t *testing.T) {
	attribution := read(t, "ATTRIBUTION.md")
	for _, want := range []string{"druarnfield/xmla-extension", "hugr-lab/xmla-extention", "Apache License, Version 2.0"} {
		if !strings.Contains(attribution, want) {
			t.Errorf("ATTRIBUTION.md lacks %q", want)
		}
	}
}

var portedComment = regexp.MustCompile(`// Ported from (\S+) of druarnfield/xmla-extension,\s*(?://\s*)?Apache-2\.0,\s*(?://\s*)?translated to Go`)

func TestEachPortedFileSaysWhereItCameFrom(t *testing.T) {
	// The files ATTRIBUTION.md lists as ported, and the fork file of each.
	rows := regexp.MustCompile("(?m)^\\| `([^`]+\\.go)` \\| `([^`]+)` \\|$").FindAllStringSubmatch(read(t, "ATTRIBUTION.md"), -1)
	if len(rows) == 0 {
		t.Fatal("ATTRIBUTION.md lists no ported file")
	}
	for _, row := range rows {
		file, from := row[1], row[2]
		m := portedComment.FindStringSubmatch(read(t, file))
		if m == nil {
			t.Errorf("%s carries no \"Ported from <fork file> of druarnfield/xmla-extension, Apache-2.0, translated to Go\" comment", file)
			continue
		}
		if m[1] != from {
			t.Errorf("%s says it was ported from %s; ATTRIBUTION.md says %s", file, m[1], from)
		}
	}
}
