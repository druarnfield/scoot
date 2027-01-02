package internal_test

// What the pages say of the key response_encoding of an SSAS source (the
// SSAS reader spec #581, section 8, ticket #594), each sentence held to the
// product where the product can say it.

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/extract"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

const ssasSourcePage = "docs/reference/ssas-source.md"

// problemsOf are validate's problems with a source file of these lines, in a
// project that is otherwise valid.
func problemsOf(t *testing.T, source string) []string {
	t.Helper()
	loaded, err := project.LoadWith(t.TempDir(), map[string]string{
		project.ProjectFileName: "name: p\nengine: 0.3.0\ndefault_environment: dev\nenvironments:\n" +
			"  dev: {host: h, database: d, user: u, password: {env: P}}\n",
		"sources/s.yaml": source,
	})
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, p := range loaded.Problems {
		out = append(out, p.Message)
	}
	return out
}

// mentions are the problems that name the key.
func mentions(problems []string) []string {
	var out []string
	for _, p := range problems {
		if strings.Contains(p, "response_encoding") {
			out = append(out, p)
		}
	}
	return out
}

// The page's lines on the key: its values and default as the schema has
// them, and what validate refuses, offline.
func TestTheSourcePageHasTheKeyAsValidateAndTheSchemaHaveIt(t *testing.T) {
	t.Parallel()
	const heading = "## The response encoding"
	pageHas(t, ssasSourcePage, "",
		"| `response_encoding` | What scoot asks a statement's reply to come as: `binary` or `text`. Default `text`. A plain value, not `{env: NAME}` |",
		"response_encoding: text      # optional; binary or text, default text")
	pageHas(t, ssasSourcePage, heading,
		"`binary` for binary XML, `text` for text XML. It is optional, and `text` when it is left out",
		"It is a plain value and does not take `{env: NAME}`",
		"`validate` refuses any value but `binary` or `text`, and refuses the key on a source of another type as an unknown key")

	schema, err := project.Schema("source")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		OneOf []struct {
			Properties map[string]struct {
				Type    string
				Enum    []string
				Default any
			}
		}
	}
	if err := json.Unmarshal(schema, &doc); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, kind := range doc.OneOf {
		key, ok := kind.Properties["response_encoding"]
		if !ok {
			continue
		}
		found = true
		if key.Type != "string" || strings.Join(key.Enum, " ") != "binary text" || key.Default != "text" {
			t.Errorf("the schema has the key as %+v; the page says a plain value, binary or text, default text", key)
		}
	}
	if !found {
		t.Error("the schema of a source file has no response_encoding")
	}

	const cube = "type: ssas\nhost: h\ndatabase: d\nuser: u\npassword: {env: P}\n"
	for written, refused := range map[string]bool{
		"": false, "response_encoding: text\n": false, "response_encoding: binary\n": false,
		"response_encoding: fast\n": true, "response_encoding: {env: E}\n": true,
	} {
		if got := mentions(problemsOf(t, cube+written)); (len(got) != 0) != refused {
			t.Errorf("with %q validate says %q; refused should be %v", written, got, refused)
		}
	}
	other := mentions(problemsOf(t, "type: sqlserver\nhost: h\ndatabase: d\nuser: u\npassword: {env: P}\nresponse_encoding: text\n"))
	if len(other) != 1 || other[0] != `unknown key "response_encoding"` {
		t.Errorf("on a source of another type validate says %q, want an unknown key", other)
	}
}

// The page says what each statement asks for, and quotes the refusal of an
// override to text under binary as the engine words it.
func TestTheSourcePageHasWhatEachStatementAsksAndTheRefusalUnderBinary(t *testing.T) {
	t.Parallel()
	const heading = "## The response encoding"
	pageHas(t, ssasSourcePage, heading,
		"It sets what is asked, not what is read",
		"a server with binary XML switched off answers in text, and is read all the same",
		"It is not a setting for compression. A reply in text is compressed too, and compression has no key",
		"Every statement of a pipeline on the source asks for what the key says, each chunk's statement among them, and so does the statement `doctor` sends",
		"Two statements ask for text whatever the key says: `plan`'s read of a statement's columns, and a values statement",
		"fails with `extract_failed`, before a row is read",
		"[the types of an SSAS source](ssas-types.md)",
		"[operating an SSAS source](operating-an-ssas-source.md)")

	const (
		mdx     = "SELECT [Measures].MEMBERS ON 0 FROM [Sales]"
		amount  = "[Measures].[Amount]"
		fixed   = `EVALUATE ROW("ok", 1)`
		values  = "EVALUATE VALUES(Sales[Id])"
		chunked = "EVALUATE FILTER(Sales, Sales[Id] = <<chunk>>)"
	)
	literal := func(s string) project.Value[string] {
		return project.Value[string]{Literal: s, Pos: project.Pos{Line: 1}}
	}
	cube := func(srv *xmlatest.Server) *project.Source {
		return &project.Source{Name: "cube", Type: project.SourceSSAS, SSAS: &project.SSASSource{
			Host: literal(srv.Host()), Port: project.Value[int]{Literal: srv.Port(), Pos: project.Pos{Line: 1}}, Database: literal("Sales"),
			User: literal(xmlatest.Domain + `\` + xmlatest.User), Password: literal(xmlatest.Password),
			ResponseEncoding: project.ResponseBinary,
		}}
	}
	none := func(string) (string, bool) { return "", false }
	db, err := duck.Open(context.Background(), duck.Options{TempDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ids := []xmlatest.Field{{Name: "Id", Type: "xsd:long"}}
	open := func(srv *xmlatest.Server, q extract.Query, o extract.Options) *extract.SourceQuery {
		t.Helper()
		conn, err := extract.Connect(context.Background(), db, cube(srv), none, extract.ConnectOptions{})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(conn.Close)
		query, err := conn.Open(context.Background(), q, o)
		if err != nil {
			t.Fatal(err)
		}
		return query
	}

	// What each statement asks, under binary: the chunks' and doctor's
	// binary, the values statement and plan's read text.
	srv := xmlatest.Start(t, xmlatest.Options{})
	srv.Reply(values, xmlatest.Rowset(ids, "<Id>1</Id>", "<Id>2</Id>"))
	srv.Reply("EVALUATE FILTER(Sales, Sales[Id] = 1)", xmlatest.Rowset(ids, "<Id>1</Id>"))
	srv.Reply("EVALUATE FILTER(Sales, Sales[Id] = 2)", xmlatest.Rowset(ids, "<Id>2</Id>"))
	srv.Reply(fixed, xmlatest.Rowset(ids, "<Id>1</Id>"))
	chunks := extract.Query{Statement: chunked, Language: project.LanguageDAX, Chunks: &extract.Chunks{Statement: values}}
	if _, err := open(srv, chunks, extract.Options{}).Extract(context.Background(), "chunks"); err != nil {
		t.Fatal(err)
	}
	if got := srv.Stats(); got.Statements != 3 || got.BinaryReplies != 2 {
		t.Errorf("a values statement and two chunks: %d statements, %d answered in binary XML; want 3 and 2", got.Statements, got.BinaryReplies)
	}
	if _, err := extract.Check(context.Background(), db, cube(srv), none); err != nil {
		t.Fatal(err)
	}
	if got := srv.Stats(); got.BinaryReplies != 3 {
		t.Errorf("after doctor's statement %d were answered in binary XML, want 3", got.BinaryReplies)
	}
	open(srv, extract.Query{Statement: "EVALUATE FILTER(Sales, Sales[Id] = 1)"}, extract.Options{Once: true, ColumnsOnly: true}).Close()
	if got := srv.Stats(); got.Statements != 5 || got.BinaryReplies != 3 {
		t.Errorf("after a read of columns: %d statements, %d answered in binary XML; want 5 and 3", got.Statements, got.BinaryReplies)
	}

	// The refusal, word for word.
	element := xmlatest.ElementName(amount)
	srv.Reply(mdx, xmlatest.Rowset([]xmlatest.Field{{Name: amount}}, "<"+element+` xsi:type="xsd:double">1.E-1</`+element+">"))
	query := open(srv, extract.Query{Statement: mdx, Language: project.LanguageMDX,
		Overrides: []definition.Override{{Column: "Amount", Type: "nvarchar(30)"}}}, extract.Options{})
	_, err = query.Extract(context.Background(), "refused")
	if err == nil {
		t.Fatal("the override to text was read under binary")
	}
	pageHas(t, ssasSourcePage, heading, "  - \""+err.Error()+"\"")
}

// The operating page, where it names the ways out of compressed replies
// that cannot be decompressed, says the key is not one of them.
func TestTheOperatingPageSaysTextDoesNotHelpWithCompression(t *testing.T) {
	t.Parallel()
	pageHas(t, operatingSSAS, "",
		"- No key gets round such a failure, and the next run can be expected to fail as this one did. "+
			"`response_encoding: text` does not help: a reply in text is compressed too. There are two ways out:")
	// The sentence is true of the client: a statement asked as text is
	// answered compressed.
	srv := xmlatest.Start(t, xmlatest.Options{})
	ids := []xmlatest.Field{{Name: "Id", Type: "xsd:long"}}
	srv.Reply(`EVALUATE ROW("ok", 1)`, xmlatest.Rowset(ids, "<Id>1</Id>"))
	literal := func(s string) project.Value[string] {
		return project.Value[string]{Literal: s, Pos: project.Pos{Line: 1}}
	}
	src := &project.Source{Name: "cube", Type: project.SourceSSAS, SSAS: &project.SSASSource{
		Host: literal(srv.Host()), Port: project.Value[int]{Literal: srv.Port(), Pos: project.Pos{Line: 1}}, Database: literal("Sales"),
		User: literal(xmlatest.Domain + `\` + xmlatest.User), Password: literal(xmlatest.Password),
		ResponseEncoding: project.ResponseText,
	}}
	db, err := duck.Open(context.Background(), duck.Options{TempDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	before := srv.Stats().CompressedReplies
	if _, err := extract.Check(context.Background(), db, src, func(string) (string, bool) { return "", false }); err != nil {
		t.Fatal(err)
	}
	if got := srv.Stats(); got.CompressedReplies == before || got.BinaryReplies != 0 {
		t.Errorf("with response_encoding: text the statement's reply was not compressed text: %+v", got)
	}
}
