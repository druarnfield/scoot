package xmla_test

// The recorded fixtures against a server of another release than the one they
// were recorded from (ticket #617).

import (
	"context"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/xmla"
)

// recordedRelease starts the version of the release the fixtures were
// recorded from, SSAS 2022.
const recordedRelease = "16."

// versionOf asks a server for its version, such as 16.0.42.209.
func versionOf(t *testing.T, cfg xmla.Config) string {
	t.Helper()
	rows, err := openConfig(t, cfg).Query(context.Background(), "SELECT [PropertyName], [Value] FROM $SYSTEM.DISCOVER_PROPERTIES")
	if err != nil {
		t.Fatalf("the server's version: %v", err)
	}
	for _, row := range readAll(t, rows) {
		if row[0].Str == "DBMSVersion" && row[1].Str != "" {
			return row[1].Str
		}
	}
	t.Fatal("the server gives no version")
	return ""
}

var (
	// A "<" in a text or a value is written &lt;, so this finds tags alone.
	startTag    = regexp.MustCompile(`<[^/<>][^<>]*>`)
	declaration = regexp.MustCompile(` xmlns:([^\s="]+)="[^"]*"`)
)

// asCompared is a reply, or its fixture, as the two are compared on a server
// of a version: as it is on SSAS 2022, and without the namespaces it declares
// and does not use on any other. A prefix is used where it stands with its
// colon anywhere in the document, a text included, so one in doubt is kept.
func asCompared(version, reply string) string {
	if strings.HasPrefix(version, recordedRelease) {
		return reply
	}
	return startTag.ReplaceAllStringFunc(reply, func(tag string) string {
		return declaration.ReplaceAllStringFunc(tag, func(d string) string {
			if strings.Contains(reply, declaration.FindStringSubmatch(d)[1]+":") {
				return d
			}
			return ""
		})
	})
}

// The declarations that SSAS 2022 makes in the reply to a failed DAX
// statement and SSAS 2019 does not, as Actions run 53279465768 showed.
var notDeclaredBy2019 = []string{
	` xmlns:ddl800="http://schemas.microsoft.com/analysisservices/2018/engine/800"`,
	` xmlns:ddl800_800="http://schemas.microsoft.com/analysisservices/2018/engine/800/800"`,
	` xmlns:ddl900="http://schemas.microsoft.com/analysisservices/2019/engine/900"`,
	` xmlns:ddl900_900="http://schemas.microsoft.com/analysisservices/2019/engine/900/900"`,
	` xmlns:ddl910="http://schemas.microsoft.com/analysisservices/2020/engine/910"`,
	` xmlns:ddl910_910="http://schemas.microsoft.com/analysisservices/2020/engine/910/910"`,
	` xmlns:ddl920="http://schemas.microsoft.com/analysisservices/2020/engine/920"`,
	` xmlns:ddl920_920="http://schemas.microsoft.com/analysisservices/2020/engine/920/920"`,
	` xmlns:ddl921="http://schemas.microsoft.com/analysisservices/2021/engine/921"`,
	` xmlns:ddl921_921="http://schemas.microsoft.com/analysisservices/2021/engine/921/921"`,
}

// The builds seen on the runner, SSAS 2019's and SSAS 2022's.
const version2019, version2022 = "15.0.32.50", "16.0.42.209"

// sentBy2019 is what SSAS 2019 sends where a fixture was recorded from 2022.
func sentBy2019(t *testing.T, file string) string {
	t.Helper()
	reply := fixture(t, file)
	if !strings.Contains(file, "-dax-bad-syntax") && !strings.Contains(file, "-dax-late-error") {
		return reply
	}
	for _, declaration := range notDeclaredBy2019 {
		if strings.Count(reply, declaration) != 1 {
			t.Fatalf("%s does not declare%s once", file, declaration)
		}
		reply = strings.Replace(reply, declaration, "", 1)
	}
	return reply
}

// A namespace that is declared and not used is no difference on a server of
// another release, and is one on SSAS 2022.
func TestAnUnusedNamespaceIsADifferenceOnTheRecordedReleaseAlone(t *testing.T) {
	for _, file := range slices.Sorted(maps.Keys(recordings)) {
		sent, recorded := sentBy2019(t, file), fixture(t, file)
		if got, want := asCompared(version2019, sent), asCompared(version2019, recorded); got != want {
			t.Errorf("%s on SSAS 2019:\n got %s\nwant %s", file, differ(got, want), differ(want, got))
		}
		if same := asCompared(version2022, sent) == asCompared(version2022, recorded); same != (sent == recorded) {
			t.Errorf("%s on SSAS 2022 is not compared byte for byte", file)
		}
	}
}

// Any other difference still fails the comparison on a server of another
// release: in an element, a value, an attribute, or a namespace that is used.
func TestAnyOtherDifferenceFailsOnAnotherReleaseToo(t *testing.T) {
	for file, changes := range map[string]map[string][2]string{
		"tabular-dax-bad-syntax.xml": {
			"a value":                   {"<Column>22</Column></Start>", "<Column>23</Column></Start>"},
			"an element's name":         {"<TextLength>1</TextLength>", "<Length>1</Length>"},
			"an element left out":       {"<LineOffset>0</LineOffset>", ""},
			"an element more":           {"<LineOffset>0</LineOffset>", "<LineOffset>0</LineOffset><CallStack></CallStack>"},
			"an attribute's value":      {`ErrorCode="3238920194"`, `ErrorCode="3238920195"`},
			"an attribute left out":     {` HelpFile=""`, ""},
			"the error's words":         {"is incorrect. (EVALUATE", "is wrong. (EVALUATE"},
			"a default namespace":       {`xmlns="http://schemas.microsoft.com/analysisservices/2003/engine"`, `xmlns="http://schemas.microsoft.com/analysisservices/2019/engine"`},
			"a used namespace":          {`xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"`, `xmlns:soap="http://www.w3.org/2003/05/soap-envelope"`},
			"a new namespace, now used": {"<Start><Line>1</Line>", `<Start xmlns:ddl950="urn:x"><ddl950:Line>1</ddl950:Line>`},
		},
		"tabular-dax-late-error.xml": {
			"a cell":                     {">2</_x005B_Value_x005D_>", ">4</_x005B_Value_x005D_>"},
			"a column's type":            {`type="xsd:long" minOccurs="0"`, `type="xsd:double" minOccurs="0"`},
			"a prefix used by attribute": {`xmlns:sql="urn:schemas-microsoft-com:xml-sql"`, `xmlns:sql="urn:other"`},
		},
		"md-dax-typed-row.xml": {
			"a declaration written in a cell": {"héllo ", `héllo xmlns:ddl800="urn:x" `},
		},
	} {
		recorded := fixture(t, file)
		for what, change := range changes {
			sent := strings.Replace(sentBy2019(t, file), change[0], change[1], 1)
			if sent == sentBy2019(t, file) {
				t.Errorf("%s does not hold %s", file, change[0])
			}
			if asCompared(version2019, sent) == asCompared(version2019, recorded) {
				t.Errorf("%s: %s is another and passes", file, what)
			}
		}
	}
}
