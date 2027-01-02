package xmla_test

// The recorded fixtures: which statement each one answers, the test that
// holds them to what a server sends, and the recorder itself.

import (
	"flag"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

var update = flag.Bool("update", false, "record the fixtures in testdata again, from Adventure Works on the live servers")

// recording is a reply recorded through the trace hook from Adventure Works,
// the Tabular or the Multidimensional sample database. Nothing is edited or
// cut: a statement that gives too many rows asks for fewer.
type recording struct {
	mode xmlatest.ServerKind
	// statement is sent with {cube} replaced by the name of the model's cube.
	statement string
	// sampleOnly marks a statement that reads the sample database's own
	// data. Any other is answered alike by every database of its mode.
	sampleOnly bool
}

// The cubes of the two sample databases.
const (
	tabularCube          = "Adventure Works Internet Sales Model"
	multidimensionalCube = "Adventure Works"
)

// The statements of the shared cases. They read nothing of a database, so a
// live server answers them whatever it holds.
const (
	// typedRow has a value of every type DAX has.
	typedRow = `EVALUATE ROW(
  "i", 42,
  "big", 9007199254740993,
  "neg", -7,
  "dbl", 0.1,
  "third", DIVIDE(1, 3),
  "huge", 1.5e300,
  "cur", CURRENCY(1234.5678),
  "s", "héllo <&> ""wörld"" 日本",
  "empty", "",
  "dt", DATE(2024, 2, 29) + TIME(13, 14, 15),
  "d", DATE(1899, 12, 31),
  "b", TRUE(),
  "blank", BLANK()
)`
	untypedRow = `WITH
  MEMBER [Measures].[p_int] AS 42
  MEMBER [Measures].[p_dbl] AS 0.1
  MEMBER [Measures].[p_str] AS "héllo <&> 日本"
  MEMBER [Measures].[p_empty] AS ""
  MEMBER [Measures].[p_date] AS CDate("2024-02-29 13:14:15")
  MEMBER [Measures].[p_bool] AS (1 = 1)
  MEMBER [Measures].[p_null] AS NULL
SELECT {[Measures].[p_int], [Measures].[p_dbl], [Measures].[p_str], [Measures].[p_empty],
        [Measures].[p_date], [Measures].[p_bool], [Measures].[p_null]} ON COLUMNS
FROM [{cube}]`
	emptyDAX  = `EVALUATE FILTER(ROW("n", 1, "s", "x", "c", CURRENCY(1)), FALSE())`
	emptyMDX  = `WITH MEMBER [Measures].[one] AS 1 SELECT {[Measures].[one]} ON COLUMNS, {} ON ROWS FROM [{cube}]`
	badSyntax = `EVALUATE ROW("x", 1 +)`
	lateError = `EVALUATE ADDCOLUMNS(GENERATESERIES(1, 3), "x", IF([Value] = 3, ERROR("boom at the end"), 1))`
	pingRow   = `EVALUATE ROW("ok", 1)`
)

const adventureWorks = ` FROM [Adventure Works]`

// recordings are the files of testdata, apart from those in by-hand.
var recordings = map[string]recording{
	"tabular-dax-typed-row.xml":  {mode: xmlatest.Tabular, statement: typedRow},
	"tabular-dax-empty.xml":      {mode: xmlatest.Tabular, statement: emptyDAX},
	"tabular-dax-bad-syntax.xml": {mode: xmlatest.Tabular, statement: badSyntax},
	"tabular-dax-late-error.xml": {mode: xmlatest.Tabular, statement: lateError},
	"tabular-dax-ping.xml":       {mode: xmlatest.Tabular, statement: pingRow},
	"tabular-mdx-typed-row.xml":  {mode: xmlatest.Tabular, statement: untypedRow},
	"tabular-mdx-empty.xml":      {mode: xmlatest.Tabular, statement: emptyMDX},

	"tabular-dax-table.xml": {mode: xmlatest.Tabular, sampleOnly: true, statement: `EVALUATE SUMMARIZE(
  FILTER('Product', 'Product'[Product Id] IN {1, 210, 603}),
  'Product'[Product Id], 'Product'[Product Name], 'Product'[Standard Cost],
  'Product'[Weight], 'Product'[Product Start Date], 'Product'[Is Finished Product]
) ORDER BY 'Product'[Product Id]`},
	"tabular-mdx-cell-error.xml": {mode: xmlatest.Tabular, sampleOnly: true, statement: `WITH
  MEMBER [Measures].[one] AS 1
  MEMBER [Measures].[boom] AS IIF([Product Category].[Product Category Name].CURRENTMEMBER IS
    [Product Category].[Product Category Name].[Product Category Name].MEMBERS.ITEM(1), Error("boom"), 1)
SELECT {[Measures].[one], [Measures].[boom]} ON COLUMNS,
  [Product Category].[Product Category Name].[Product Category Name].MEMBERS ON ROWS
FROM [{cube}]`},

	"md-dax-typed-row.xml":  {mode: xmlatest.Multidimensional, statement: typedRow},
	"md-dax-empty.xml":      {mode: xmlatest.Multidimensional, statement: emptyDAX},
	"md-dax-bad-syntax.xml": {mode: xmlatest.Multidimensional, statement: badSyntax},
	"md-dax-late-error.xml": {mode: xmlatest.Multidimensional, statement: lateError},
	"md-dax-ping.xml":       {mode: xmlatest.Multidimensional, statement: pingRow},
	"md-mdx-typed-row.xml":  {mode: xmlatest.Multidimensional, statement: untypedRow},
	"md-mdx-empty.xml":      {mode: xmlatest.Multidimensional, statement: emptyMDX},

	"md-dax-row.xml": {mode: xmlatest.Multidimensional,
		statement: `EVALUATE ROW("i", 42, "dbl", 0.1, "s", "x", "dt", DATE(2024, 2, 29), "b", TRUE(), "blank", BLANK())`},
	"md-mdx-typed.xml": {mode: xmlatest.Multidimensional, sampleOnly: true, statement: `WITH
  MEMBER [Measures].[p_int] AS 42
  MEMBER [Measures].[p_big] AS 9007199254740993
  MEMBER [Measures].[p_dbl] AS 0.1
  MEMBER [Measures].[p_third] AS 1 / 3
  MEMBER [Measures].[p_inf] AS 1 / 0
  MEMBER [Measures].[p_str] AS "héllo <&> 日本"
  MEMBER [Measures].[p_empty] AS ""
  MEMBER [Measures].[p_date] AS CDate("2024-02-29 13:14:15")
  MEMBER [Measures].[p_bool] AS (1 = 1)
  MEMBER [Measures].[p_null] AS NULL
SELECT {[Measures].[p_int], [Measures].[p_big], [Measures].[p_dbl], [Measures].[p_third], [Measures].[p_inf],
        [Measures].[p_str], [Measures].[p_empty], [Measures].[p_date], [Measures].[p_bool], [Measures].[p_null],
        [Measures].[Internet Sales Amount], [Measures].[Internet Order Quantity],
        [Measures].[Internet Gross Profit Margin], [Measures].[Reseller Sales Amount]} ON COLUMNS,
  [Product].[Category].MEMBERS ON ROWS` + adventureWorks},
	"md-mdx-mixed.xml": {mode: xmlatest.Multidimensional, sampleOnly: true, statement: `WITH MEMBER [Measures].[mixed] AS
  IIF([Product].[Category].CURRENTMEMBER IS [Product].[Category].[Category].MEMBERS.ITEM(0), "text",
  IIF([Product].[Category].CURRENTMEMBER IS [Product].[Category].[Category].MEMBERS.ITEM(1), 1.5,
  IIF([Product].[Category].CURRENTMEMBER IS [Product].[Category].[Category].MEMBERS.ITEM(2), 7, CDate("2024-01-02"))))
SELECT {[Measures].[mixed]} ON COLUMNS,
  [Product].[Category].[Category].MEMBERS ON ROWS` + adventureWorks},
	"md-mdx-hierarchy.xml": {mode: xmlatest.Multidimensional, sampleOnly: true, statement: `SELECT {[Measures].[Internet Sales Amount]} ON COLUMNS,
  HEAD([Product].[Product Categories].MEMBERS, 4) ON ROWS` + adventureWorks},
	"md-mdx-no-row-axis.xml": {mode: xmlatest.Multidimensional, sampleOnly: true,
		statement: `SELECT {[Measures].[Internet Sales Amount], [Measures].[Internet Order Quantity]} ON COLUMNS` + adventureWorks},
	"md-mdx-props.xml": {mode: xmlatest.Multidimensional, sampleOnly: true, statement: `SELECT {[Measures].[Internet Sales Amount]} ON COLUMNS,
  HEAD([Date].[Date].[Date].MEMBERS, 5)
    DIMENSION PROPERTIES MEMBER_KEY, MEMBER_VALUE, MEMBER_UNIQUE_NAME, [Date].[Date].[Day Name] ON ROWS` + adventureWorks},
	"md-mdx-cell-error.xml": {mode: xmlatest.Multidimensional, sampleOnly: true, statement: `WITH MEMBER [Measures].[boom] AS
  IIF([Product].[Category].CURRENTMEMBER IS [Product].[Category].[Category].MEMBERS.ITEM(2), Error("boom"), 1)
SELECT {[Measures].[Internet Order Quantity], [Measures].[boom]} ON COLUMNS,
  [Product].[Category].[Category].MEMBERS ON ROWS` + adventureWorks},
}

// inCube is the statement against a cube.
func inCube(statement, cube string) string { return strings.ReplaceAll(statement, "{cube}", cube) }

// isSample says whether a live server's database is the sample database the
// mode's fixtures are recorded from.
func isSample(mode xmlatest.ServerKind, cube string) bool {
	return cube == map[xmlatest.ServerKind]string{
		xmlatest.Tabular: tabularCube, xmlatest.Multidimensional: multidimensionalCube,
	}[mode]
}

// A server's reply to each statement is the fixture, byte for byte; on a
// release other than SSAS 2022, which they are recorded from, but for the
// namespaces that one side declares and does not use (asCompared). With
// -update the fixtures are written from the replies instead.
func TestLiveTheFixturesAreWhatAServerSends(t *testing.T) {
	for _, mode := range xmlatest.ServerKinds {
		t.Run(string(mode), func(t *testing.T) {
			at := liveTarget(t, mode)
			version := versionOf(t, at.cfg)
			t.Logf("the server is version %s", version)
			var rec xmlatest.Recorder
			record(&at.cfg, &rec)
			for _, file := range slices.Sorted(maps.Keys(recordings)) {
				r := recordings[file]
				sample := isSample(mode, at.cube)
				if r.mode != mode || !sample && (r.sampleOnly || *update) {
					continue
				}
				before := len(rec.Replies())
				// A failed statement can leave its connection broken, so
				// each has one of its own.
				conn := openConfig(t, at.cfg)
				_, _, _ = failure(conn, inCube(r.statement, at.cube))
				_ = conn.Close()
				replies := rec.Replies()[before:]
				if len(replies) != 1 || replies[0] == "" {
					t.Fatalf("%s: recorded %d replies, want 1", file, len(replies))
				}
				if keepFixture(t, file, replies[0], at.cfg) {
					continue
				}
				if got, want := asCompared(version, replies[0]), asCompared(version, fixture(t, file)); got != want {
					t.Errorf("%s is not what the server sends:\n got %s\nwant %s", file, differ(got, want), differ(want, got))
				}
			}
		})
	}
}

// differ is the part of a where it first differs from b.
func differ(a, b string) string {
	i := 0
	for i < len(a) && i < len(b) && a[i] == b[i] {
		i++
	}
	return a[max(0, i-60):min(len(a), i+200)]
}

// keepFixture is the one way a reply becomes a fixture. It fails the test for
// a reply that may not be committed, whether or not it is being recorded.
// With -update it writes the reply to testdata and reports true. The caller
// has already checked that the server holds the sample database.
func keepFixture(t *testing.T, file, reply string, cfg xmla.Config) (written bool) {
	t.Helper()
	if why := notAFixture(reply, cfg); why != "" {
		t.Fatalf("%s: the reply holds %s and cannot be a fixture", file, why)
	}
	if !*update {
		return false
	}
	if err := os.WriteFile(filepath.Join("testdata", file), []byte(reply), 0o644); err != nil {
		t.Fatal(err)
	}
	return true
}

var sessionOrToken = regexp.MustCompile(`SspiHandshake|SessionId|<(\w+:)?Session\b`)

// notAFixture names what a reply holds that may not be committed: anything
// of a login, a session, the server's address or its account.
func notAFixture(reply string, cfg xmla.Config) string {
	if sessionOrToken.MatchString(reply) {
		return "a handshake token or a session"
	}
	for what, secret := range map[string]string{
		"the host": cfg.Host, "the account": cfg.User, "the account's domain": cfg.Domain, "the password": cfg.Password,
	} {
		if secret != "" && strings.Contains(strings.ToLower(reply), strings.ToLower(secret)) {
			return what
		}
	}
	return ""
}

// Every file beside by-hand is a recording, and holds nothing of a login. The
// benchmark workloads' fixtures are recorded by
// TestLiveAWorkloadsStatementIsAnsweredInItsForm, under the same -update.
func TestEveryFixtureIsRecordedOrMarkedAsWrittenByHand(t *testing.T) {
	files, err := filepath.Glob("testdata/*.xml")
	if err != nil {
		t.Fatal(err)
	}
	for i := range files {
		files[i] = filepath.Base(files[i])
	}
	want := slices.Collect(maps.Keys(recordings))
	for _, w := range xmlatest.Workloads {
		want = append(want, w.Fixture)
	}
	slices.Sort(want)
	if !slices.Equal(files, want) {
		t.Errorf("testdata holds %q; the recordings are %q", files, want)
	}
	for _, file := range files {
		if why := notAFixture(fixture(t, file), xmla.Config{}); why != "" {
			t.Errorf("%s holds %s", file, why)
		}
	}
}

func TestAReplyThatHoldsSomethingOfALoginIsNotAFixture(t *testing.T) {
	cfg := xmla.Config{Host: "cube.invalid", User: "reader", Domain: "CORPDOM", Password: "made-up"}
	good := threeRows()
	if why := notAFixture(good, cfg); why != "" {
		t.Fatalf("a plain rowset holds %s", why)
	}
	for want, reply := range map[string]string{
		"the host":                       strings.Replace(good, "<row>", "<row><!-- CUBE.invalid -->", 1),
		"the account":                    strings.Replace(good, "<row>", "<row><!-- Reader -->", 1),
		"the account's domain":           strings.Replace(good, "<row>", "<row><!-- corpdom -->", 1),
		"the password":                   strings.Replace(good, "<row>", "<row><!-- made-up -->", 1),
		"a handshake token or a session": strings.Replace(good, "<row>", `<Session SessionId="1"/><row>`, 1),
	} {
		if got := notAFixture(reply, cfg); got != want {
			t.Errorf("a reply that holds %s: notAFixture says %q", want, got)
		}
	}
}
