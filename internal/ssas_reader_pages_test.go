package internal_test

// What the pages say of compressed SSAS replies (the SSAS reader spec #581,
// stage 1), each sentence held to the code, the script or the workflow it
// speaks of where there is one.

import (
	"bytes"
	"context"
	"math/rand/v2"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

const (
	operatingSSAS  = "docs/reference/operating-an-ssas-source.md"
	departuresPage = "docs/maintainers/where-ssas-departs-from-its-documents.md"
	ssasReaderSpec = "docs/specs/ssas-reader.md"
	testingPage    = "docs/maintainers/testing.md"
)

// The trace is of plaintext, so a compression block is in it once it has been
// decompressed: one that cannot be, or that did not arrive whole, leaves
// nothing there, and the page tells the operator who looks for it.
func TestTheTraceHasNoBlockThatWasNotRead(t *testing.T) {
	t.Parallel()
	const block = 65_535 // what the server puts in one
	// Letters drawn by a fixed seed, which shrink by less than half: each
	// block is tens of KB on the wire.
	letters := rand.New(rand.NewPCG(581, 21))
	rows := make([]string, 400)
	for i := range rows {
		cell := make([]byte, 1000)
		for j := range cell {
			cell[j] = byte('a' + letters.IntN(26))
		}
		rows[i] = "<s>" + string(cell) + "</s>"
	}
	document := xmlatest.Rowset([]xmlatest.Field{{Name: "s", Type: "xsd:string"}}, rows...)

	for name, tc := range map[string]struct {
		badBlock int
		cutAfter int64
		names    string
		blocks   func(int) bool
	}{
		"a block that cannot be decompressed": {badBlock: 3, names: "compression block 3 (", blocks: func(n int) bool { return n == 2 }},
		"a block that did not arrive whole":   {cutAfter: 150_000, names: "connection", blocks: func(n int) bool { return n >= 1 && n <= 5 }},
	} {
		t.Run(name, func(t *testing.T) {
			srv := xmlatest.Start(t, xmlatest.Options{})
			srv.ReplyWithBadBlock("EVALUATE t", document, tc.badBlock)
			var traced bytes.Buffer
			sockets := &xmlatest.Sockets{CutAfter: tc.cutAfter}
			conn, err := xmla.Open(context.Background(), xmla.Config{
				Host: srv.Host(), Port: srv.Port(), Database: "Sales",
				User: xmlatest.User, Domain: xmlatest.Domain, Password: xmlatest.Password,
				Dial: sockets.Dial,
				Trace: func(ev xmla.TraceEvent) {
					if ev.Activity == xmla.ActivityStatement && !ev.Sent {
						traced.Write(ev.Bytes)
					}
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = conn.Close() }()
			got, err := conn.Query(context.Background(), "EVALUATE t")
			if err == nil {
				for got.Next() {
				}
				err = got.Err()
			}
			if err == nil || !strings.Contains(err.Error(), tc.names) {
				t.Fatalf("the read ended with %v, want an error with %q", err, tc.names)
			}
			if n := traced.Len(); n%block != 0 || !tc.blocks(n/block) || !strings.HasPrefix(document, traced.String()) {
				t.Errorf("the trace has %d bytes of the reply, want the blocks before the one that failed, whole, and nothing of it", n)
			}
		})
	}
	pageHas(t, operatingSSAS, "", "A compression block that did not arrive whole, or that cannot be decompressed, is not in the file")
}

// An operator whose server's replies cannot be decompressed has a stopped
// pipeline and no key to turn: the page names the two ways out, and what was
// tried of the first.
func TestTheOperatingPageHasTheWayOutOfARepliesCompression(t *testing.T) {
	t.Parallel()
	pageHas(t, operatingSSAS, "",
		"`Network\\Responses\\EnableCompression` to 0 in `msmdsrv.ini`", "restarts it",
		"a release up to 0.3, which does not ask for compression", "](state-schema.md#when-a-run-and-a-migration-meet)",
		"one row from SSAS 2022 in each server mode")
	if !strings.Contains(readDoc(t, "internal/xmla/decompress.go"), "blockMax = 16 << 20\n") {
		t.Error("the limit on a block is no longer 16 MiB: the page, the departures page and the spec give it")
	}
	pageHas(t, operatingSSAS, "", "more than 16 MiB")
}

// The replies that come before any statement are bounded, and the page has
// each refusal in the client's words.
func TestTheOperatingPageHasTheRefusalsOfALongReply(t *testing.T) {
	t.Parallel()
	client := readDoc(t, "internal/xmla/xmla.go")
	format := regexp.MustCompile(`responseError\("%s (is more than 1 MiB as text, and is not read)"`).FindStringSubmatch(client)
	if format == nil || !strings.Contains(client, "smallReplyMax = 1 << 20\n") {
		t.Fatal("the client's bound on a reply, or its words, are not where this test reads them")
	}
	found := 0
	for _, file := range []string{"login.go", "session.go", "lookup.go"} {
		for _, m := range regexp.MustCompile(`receiveSmall\("([^"]+)"\)`).FindAllStringSubmatch(readDoc(t, "internal/xmla/"+file), -1) {
			found++
			pageHas(t, operatingSSAS, "", "\""+m[1]+" "+format[1]+"\"")
		}
	}
	if found != 3 {
		t.Errorf("%d replies are bounded, want 3", found)
	}
	pageHas(t, operatingSSAS, "", "A statement's reply has no such limit")
}

// rulingTables are the tables of rulings on the documents' cases, each by
// its file and its declaration: the decompressor's and the binary XML
// decoder's.
var rulingTables = []struct{ file, declaration string }{
	{"internal/xmla/documents_test.go", "var decompressRulings = map[string]ruling{"},
	{"internal/xmla/binxml/documents_test.go", "var binxmlRulings = map[string]ruling{"},
}

// rulingsIn are the rulings of a table of a test file, each the case's name
// and its kind, and whether the table was found there at all.
func rulingsIn(source, declaration string) (rulings [][2]string, found bool) {
	_, table, found := strings.Cut(source, declaration)
	// The table ends at the first closing brace: an empty one is closed
	// on the line it opens on.
	table, _, _ = strings.Cut(table, "}")
	for _, m := range regexp.MustCompile(`(?m)^\t"([a-z0-9-]+)": +(serverDeparts|refusedByDesign),$`).FindAllStringSubmatch(table, -1) {
		rulings = append(rulings, [2]string{m[1], m[2]})
	}
	return rulings, found
}

// Each ruling of the documents' cases, the decompressor's and the decoder's,
// is an entry of the departures page, under the heading of its kind and by
// the case's name, and what scoot refuses by design is not said to be left
// alone elsewhere on the page.
func TestTheDeparturesPageHasEveryRuling(t *testing.T) {
	t.Parallel()
	heading := map[string]string{"serverDeparts": "## Departures", "refusedByDesign": "## Refused by design"}
	for _, table := range rulingTables {
		rulings, found := rulingsIn(readDoc(t, table.file), table.declaration)
		if !found {
			t.Fatalf("%s no longer has %q: this test does not read the table", table.file, table.declaration)
		}
		// The decompressor's table has three rulings; the decoder's may
		// have none.
		if table.file == "internal/xmla/documents_test.go" && len(rulings) < 3 {
			t.Fatalf("%d rulings were found in %s, want at least 3: this test does not read the table", len(rulings), table.file)
		}
		for _, r := range rulings {
			pageHas(t, departuresPage, heading[r[1]], "`"+r[0]+"`")
		}
	}
	pageHas(t, departuresPage, "## Refused by design",
		"[MS-SSAS] section 3.2.5", "exactly four bytes", "every flag of the last flag word read has been used",
		"[MS-SSAS] section 2.1.4", "more than 16 MiB of original data", "more than twice that compressed",
		"no size read from the wire is trusted", "65,535")
	// The two documents do not agree on one length, and a maintainer who
	// reads the other one must not "correct" scoot.
	pageHas(t, departuresPage, "## Where two documents disagree",
		"[MS-SSAS] section 3.2.5", "[MS-XCA] section 2.4.4", "below 22", "`klauspost/compress/xpress`",
		"`match-length-24-in-16-bits`", "`match-length-11-in-16-bits`", "`match-length-3-in-16-bits`")
	pageLacks(t, departuresPage, "None yet.\n", "does not look at what the algorithm left unread", "**The size of a block.**")
}

// The decoder's table of rulings is read in the form it is written in: one
// ruling, several that gofmt has lined up, and none, and nothing of a map
// that follows the table.
func TestARulingOfTheDecodersCasesIsRead(t *testing.T) {
	t.Parallel()
	const declaration = "var binxmlRulings = map[string]ruling{"
	for source, want := range map[string][][2]string{
		"// binxmlRulings are the ruled cases.\nvar binxmlRulings = map[string]ruling{}\n\nvar other = map[string]ruling{\n\t\"not-of-the-table\": serverDeparts,\n}\n": nil,
		"var binxmlRulings = map[string]ruling{\n\t\"nested-document\": refusedByDesign,\n}\n":                                                                          {{"nested-document", "refusedByDesign"}},
		"var binxmlRulings = map[string]ruling{\n\t\"a\":              serverDeparts,\n\t\"version-2-type\": refusedByDesign,\n}\n":                                     {{"a", "serverDeparts"}, {"version-2-type", "refusedByDesign"}},
	} {
		got, found := rulingsIn(source, declaration)
		if !found || !reflect.DeepEqual(got, want) {
			t.Errorf("the rulings of %q were read as %v (found %v), want %v", source, got, found, want)
		}
	}
	if _, found := rulingsIn("var rulings = map[string]ruling{}", declaration); found {
		t.Error("a file with no such table was read as having it")
	}
}

// What the second decoder read, and where: a block that came stored is held to
// its own bytes, and the long reply has another number of rows in each mode.
// The Multidimensional figure is the sample cube's, which the live test logs
// and does not hold.
func TestThePagesSayWhatTheSecondDecoderRead(t *testing.T) {
	t.Parallel()
	if !strings.Contains(readDoc(t, "internal/xmla/blocks_test.go"), "const wideRows = 150_000\n") {
		t.Error("the long Tabular reply no longer has 150,000 rows")
	}
	pageHas(t, whatIsTestedPage, "## An SSAS source",
		"every compressed block of them was read to the same bytes by a second decompressor", "150,000 rows on Tabular and 44,734 on Multidimensional", "is held to its own bytes")
	pageHas(t, testingPage, "### Compression: the recorded blocks and the documents' cases",
		"Every compressed block among the recorded ones", "knows no stored block", "150,000 rows on Tabular and 44,734 on Multidimensional")
	pageLacks(t, whatIsTestedPage, "and of text that does not compress are each read")
	pageLacks(t, testingPage, "Every recorded block, every block")
}

// A network was crossed by hand, and what was not tried stays declared.
func TestTheTestedPageSaysWhichNetworkWasCrossed(t *testing.T) {
	t.Parallel()
	pageHas(t, whatIsTestedPage, "## An SSAS source",
		"2 January 2027", "2,415,920 rows", "3.40 GB", "on Azure", "Neither test checks that the replies came compressed",
		"Not tested: a compression setting other than the installer's, your own network, and real data.")
	pageLacks(t, whatIsTestedPage, "a real network, and real data")
}

// The VM's targets: where the socket is cut, and how long each took with
// compressed replies.
func TestTheTestingPageHasTheVMsCutAndItsTimes(t *testing.T) {
	t.Parallel()
	if !strings.Contains(readDoc(t, "internal/engine/local/ssas_dropped_test.go"), "c.recovers(t, 1<<16, xmlatest.InternetSalesRows") {
		t.Error("the VM's socket is no longer cut after 64 KiB")
	}
	pageHas(t, testingPage, "### The SSAS test VM's targets",
		"cut after 64 KiB of compressed replies", "83 and 69 seconds on 2 January 2027", "152 and 179 seconds on 2 January 2027")
	pageLacks(t, testingPage, "cut after 1 MB")
}

// Each variable that the runner's scripts hand to the later steps of a job is
// in the table of them.
func TestTheTestingPageHasTheVariablesOfTheLineFromLinux(t *testing.T) {
	t.Parallel()
	set := regexp.MustCompile(`"(SCOOT_TEST_SSAS_\w+)=`).FindAllStringSubmatch(readDoc(t, "scripts/ssas-runner/wsl.ps1"), -1)
	if len(set) != 2 {
		t.Fatalf("wsl.ps1 sets %d variables, want 2", len(set))
	}
	for _, m := range set {
		if !regexp.MustCompile("(?m)^\\| .*`" + m[1] + "`.* \\|").MatchString(docSection(t, testingPage, "## The live SSAS suite")) {
			t.Errorf("%s: %s is not in the table of variables", testingPage, m[1])
		}
	}
}

// The harness is a module of its own, which no other command tests.
func TestTheHarnesssOwnTestsAreRun(t *testing.T) {
	t.Parallel()
	holds(t, "scripts/ssas-documents.sh", readDoc(t, "scripts/ssas-documents.sh"), "GOWORK=off GOPROXY=off go test ./...")
	holds(t, "the Checks job", readDoc(t, ".github/workflows/pull-request.yml"), "run: make test-xmla-documents")
	pageHas(t, testingPage, "### Compression: the recorded blocks and the documents' cases", "runs the module's own tests")
}

// The spec's section 4 has what the owner ruled of a block on 2 January 2027.
func TestTheSSASReaderSpecHasTheRulingsOnABlock(t *testing.T) {
	t.Parallel()
	pageHas(t, ssasReaderSpec, "### 4. Compression",
		"more than 16 MiB of original data, or of more than twice that compressed, is refused by its number", "**set in the build**",
		"one was never seen from a server",
		"data left after its original size is reached is refused by its number, but for exactly four bytes after a flag word that is used up")
	pageLacks(t, ssasReaderSpec, "a real server never sends one")
}

// The spec's section 11 has the floor's job as it is built, and the mark for
// the server's CPU that later slices build.
func TestTheSSASReaderSpecHasTheFloorsJobAsBuilt(t *testing.T) {
	t.Parallel()
	const floor = "### 11. The SSAS read floor"
	workflow := readDoc(t, ".github/workflows/ssas-read-floor.yml")
	holds(t, "the floor's workflow", workflow, "run: scripts/ssas-runner/floor-build.sh linux-binaries", "ANY_PROCESSOR: ${{ inputs.any_processor }}", "run: scripts/ssas-runner/floor-processor.sh")
	holds(t, "the floor's program", readDoc(t, "internal/tools/ssasfloor/main.go"), "const limit = 45 * time.Minute\n")
	pageHas(t, ssasReaderSpec, floor,
		"The Linux binaries of both sides are built in a job of their own",
		"`scripts/ssas-runner/floor-processor.sh`", "`any_processor`", "is started again",
		"stops itself after 45 minutes", "names the line and the read it was in", "GitHub keeps no log of a job that it forces to end inside a step",
		"**The server's CPU.**", "a mark of 0.75", "From slice 4", "From slice 6", "At slice 7")
	pageHas(t, ssasReaderSpec, "## Out of Scope", "**A floor for DAX or for memory.**")
	for slice, clause := range map[string]string{
		"4": "the server's CPU under `binary`", "6": "The server's CPU is held at 0.75", "7": "the mark for the server's CPU",
	} {
		if !regexp.MustCompile(`(?m)^\| ` + slice + ` \| .*` + regexp.QuoteMeta(clause)).MatchString(docSection(t, ssasReaderSpec, "### 2. The build order and its checkpoints")) {
			t.Errorf("%s: slice %s does not have %q", ssasReaderSpec, slice, clause)
		}
	}
	pageLacks(t, ssasReaderSpec, "A floor for DAX, for memory or for the server's CPU")
}
