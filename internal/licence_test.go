package internal_test

// Scoot's own code is Apache 2.0 (#235): LICENSE at the root is the licence's
// text as the Apache Software Foundation publishes it, and NOTICE names the
// holder, says what the root licence does not cover, and carries the SSAS
// client port's attribution in step with internal/xmla/ATTRIBUTION.md. The
// tutorial's data file, an extract of Microsoft's Adventure Works, is among
// what the root licence does not cover (spec #458, the owner's ruling 26).

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

// The SHA-256 of https://www.apache.org/licenses/LICENSE-2.0.txt, fetched on
// 23 December 2026.
const apacheLicence = "cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30"

func TestTheRootLicenceIsTheApacheLicenceUnmodified(t *testing.T) {
	sum := sha256.Sum256([]byte(readDoc(t, "LICENSE")))
	if got := hex.EncodeToString(sum[:]); got != apacheLicence {
		t.Errorf("LICENSE has SHA-256 %s, want the Apache License 2.0's %s", got, apacheLicence)
	}
}

func TestTheNoticeNamesTheHolderAndWhatTheLicenceDoesNotCover(t *testing.T) {
	notice := readDoc(t, "NOTICE")
	for _, want := range []string{
		"Copyright 2026 Dru Arnfield",
		"Apache License, Version 2.0",
		"third_party/", "MIT", "BSD-3-Clause", "THIRD_PARTY_LICENCES.txt",
		"contributed under that upstream's licence",
		"internal/xmla/LICENSE", "internal/xmla/ATTRIBUTION.md",
		"Adventure Works", "Copyright (c) Microsoft Corporation",
		"docs/tutorials/first-csv-file/data/sales-orders.csv",
		"docs/tutorials/first-csv-file/ADVENTURE-WORKS-LICENSE.txt",
	} {
		if !strings.Contains(notice, want) {
			t.Errorf("NOTICE lacks %q", want)
		}
	}
}

// The README's licence section names what NOTICE says the root licence does
// not cover, the tutorial's data file among it.
func TestTheReadmesLicenceSectionNamesTheTutorialsDataFile(t *testing.T) {
	_, section, found := strings.Cut(readDoc(t, "README.md"), "\n## Licence\n")
	if !found {
		t.Fatal("README.md has no section headed Licence")
	}
	for _, want := range []string{
		"third_party/", "internal/xmla/",
		"Adventure Works", "(docs/tutorials/first-csv-file/ADVENTURE-WORKS-LICENSE.txt)",
	} {
		if !strings.Contains(section, want) {
			t.Errorf("the README's licence section lacks %q", want)
		}
	}
}

// What NOTICE says of the port is what its attribution says.
func TestTheNoticeCarriesThePortsAttribution(t *testing.T) {
	notice, attribution := readDoc(t, "NOTICE"), readDoc(t, "internal/xmla/ATTRIBUTION.md")
	for _, want := range []string{
		"XMLA extension for DuckDB",
		"druarnfield/xmla-extension", "hugr-lab/xmla-extention",
		"Copyright 2026 the xmla extension authors",
		"Apache License, Version 2.0",
	} {
		if !strings.Contains(attribution, want) {
			t.Errorf("ATTRIBUTION.md lacks %q: change this test with it", want)
		}
		if !strings.Contains(notice, want) {
			t.Errorf("NOTICE lacks %q, which ATTRIBUTION.md says", want)
		}
	}
}
