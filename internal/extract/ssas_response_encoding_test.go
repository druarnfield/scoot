package extract_test

// The key response_encoding of an SSAS source, where a source's settings
// reach the reader (the SSAS reader spec #581, sections 7 and 8).

import (
	"context"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/extract"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// cubeAsking is the fake as a source with the key as written; "" leaves it
// out.
func cubeAsking(srv *xmlatest.Server, encoding string) *project.Source {
	src := cube(srv, xmlatest.Password)
	src.SSAS.ResponseEncoding = encoding
	return src
}

func connectAsking(t *testing.T, srv *xmlatest.Server, encoding string) *extract.Connection {
	t.Helper()
	conn, err := extract.Connect(context.Background(), duckDB(t), cubeAsking(srv, encoding), noVariables, extract.ConnectOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(conn.Close)
	return conn
}

// answeredInBinary fails unless the fake answered this many statements in
// binary XML.
func answeredInBinary(t *testing.T, srv *xmlatest.Server, want int) {
	t.Helper()
	if got := srv.Stats(); got.BinaryReplies != want {
		t.Errorf("the server answered %d of %d statements in binary XML, want %d", got.BinaryReplies, got.Statements, want)
	}
}

func TestAPipelinesStatementAsksForWhatTheKeySays(t *testing.T) {
	for encoding, want := range map[string]int{"": 0, project.ResponseText: 0, project.ResponseBinary: 1} {
		t.Run("response_encoding "+encoding, func(t *testing.T) {
			srv := xmlatest.Start(t, xmlatest.Options{})
			srv.Reply(statement, rowset(1, 2, 3))
			query, err := connectAsking(t, srv, encoding).Open(context.Background(), extract.Query{Statement: statement}, extract.Options{})
			if err != nil {
				t.Fatal(err)
			}
			if rows, err := query.Extract(context.Background(), "extract"); err != nil || rows != 3 {
				t.Fatalf("extracted %d rows, %v, want 3", rows, err)
			}
			answeredInBinary(t, srv, want)
		})
	}
}

func TestDoctorsFixedStatementAsksForWhatTheKeySays(t *testing.T) {
	for encoding, want := range map[string]int{"": 0, project.ResponseText: 0, project.ResponseBinary: 1} {
		t.Run("response_encoding "+encoding, func(t *testing.T) {
			srv := xmlatest.Start(t, xmlatest.Options{})
			srv.Reply(`EVALUATE ROW("ok", 1)`, rowset(1))
			if _, err := extract.Check(context.Background(), duckDB(t), cubeAsking(srv, encoding), noVariables); err != nil {
				t.Fatal(err)
			}
			answeredInBinary(t, srv, want)
		})
	}
}

// plan's read of a statement's columns hands on no cell, and asks for text
// whatever the key.
func TestAReadOfColumnsAsksForTextWhateverTheKey(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{})
	srv.Reply(statement, rowset(1))
	query, err := connectAsking(t, srv, project.ResponseBinary).Open(context.Background(), extract.Query{Statement: statement},
		extract.Options{Once: true, ColumnsOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	if got := query.Columns(); len(got) != 1 || got[0].Name != "Id" {
		t.Errorf("columns = %+v", got)
	}
	query.Close()
	answeredInBinary(t, srv, 0)
}

// A values statement asks for text whatever the key, and each chunk's
// statement for what the key says.
func TestAValuesStatementAsksForTextAndEachChunkForWhatTheKeySays(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{})
	const values = "EVALUATE VALUES(Sales[Id])"
	srv.Reply(values, rowset(1, 2))
	srv.Reply("EVALUATE FILTER(Sales, Sales[Id] = 1)", rowset(1))
	srv.Reply("EVALUATE FILTER(Sales, Sales[Id] = 2)", rowset(2))
	query, err := connectAsking(t, srv, project.ResponseBinary).Open(context.Background(), extract.Query{
		Statement: "EVALUATE FILTER(Sales, Sales[Id] = <<chunk>>)", Language: project.LanguageDAX,
		Chunks: &extract.Chunks{Statement: values},
	}, extract.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if rows, err := query.Extract(context.Background(), "extract"); err != nil || rows != 2 {
		t.Fatalf("extracted %d rows, %v, want 2", rows, err)
	}
	if got := srv.Stats(); got.Statements != 3 || got.BinaryReplies != 2 {
		t.Errorf("of %d statements %d were answered in binary XML; want the two chunks' of three", got.Statements, got.BinaryReplies)
	}
}

const (
	mdx     = "SELECT [Measures].MEMBERS ON 0, [Product].[Category].MEMBERS ON 1 FROM [Sales]"
	caption = "[Product].[Category].[Category].[MEMBER_CAPTION]"
	amount  = "[Measures].[Amount]"
)

// measures is an MDX result of a declared caption and a measure that
// declares no type, with one row whose measure is a double.
func measures() string {
	fields := []xmlatest.Field{{Name: caption, Type: "xsd:string"}, {Name: amount}}
	c, a := xmlatest.ElementName(caption), xmlatest.ElementName(amount)
	return xmlatest.Rowset(fields, "<"+c+">Bikes</"+c+"><"+a+` xsi:type="xsd:double">1.E-1</`+a+">")
}

// Binary XML does not carry the text the server printed. Until such a
// statement is sent to the text reader (#599), a pipeline that overrides an
// undeclared MDX column to a type that reads each cell as printed is
// refused by name under binary, before a row is read.
func TestAnOverrideToTextOfAnUndeclaredColumnIsRefusedUnderBinary(t *testing.T) {
	override := func(column, typ string) []definition.Override {
		return []definition.Override{{Column: column, Type: typ}}
	}
	extracted := func(t *testing.T, encoding string, overrides []definition.Override) (string, *xmlatest.Server, error) {
		t.Helper()
		srv := xmlatest.Start(t, xmlatest.Options{})
		srv.Reply(mdx, measures())
		db := duckDB(t)
		conn, err := extract.Connect(context.Background(), db, cubeAsking(srv, encoding), noVariables, extract.ConnectOptions{})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(conn.Close)
		query, err := conn.Open(context.Background(), extract.Query{Statement: mdx, Language: project.LanguageMDX, Overrides: overrides}, extract.Options{})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := query.Extract(context.Background(), "extract"); err != nil {
			return "", srv, err
		}
		var got string
		row := db.QueryRowContext(context.Background(), `SELECT CAST("Category" AS VARCHAR) || ' ' || CAST("Amount" AS VARCHAR) FROM extract`)
		if err := row.Scan(&got); err != nil {
			t.Fatal(err)
		}
		return got, srv, nil
	}

	t.Run("refused by name", func(t *testing.T) {
		_, _, err := extracted(t, project.ResponseBinary, override("amount", "nvarchar(30)"))
		const want = "column Amount declares no type and its column override, nvarchar(30), reads each cell as the server printed it, " +
			"which binary XML does not carry: set `response_encoding: text` on the source to read it as text"
		if err == nil || err.Error() != want {
			t.Fatalf("the extract ended with\n     %v\nwant %s", err, want)
		}
	})
	t.Run("any type outside the table of overrides", func(t *testing.T) {
		for _, typ := range []string{"varchar(10)", "nchar(5)", "bit", "time(3)", "uniqueidentifier"} {
			_, _, err := extracted(t, project.ResponseBinary, override("Amount", typ))
			if err == nil || !strings.Contains(err.Error(), "column Amount declares no type and its column override, "+typ+", reads each cell as the server printed it") {
				t.Errorf("under %s the extract ended with %v", typ, err)
			}
		}
	})
	t.Run("not under text", func(t *testing.T) {
		for _, encoding := range []string{"", project.ResponseText} {
			got, srv, err := extracted(t, encoding, override("Amount", "nvarchar(30)"))
			if err != nil || got != "Bikes 1.E-1" {
				t.Errorf("with response_encoding %q the extract table holds %q, %v; want the cell as printed", encoding, got, err)
			}
			answeredInBinary(t, srv, 0)
		}
	})
	t.Run("not an override to a number", func(t *testing.T) {
		for typ, want := range map[string]string{"float": "Bikes 0.1", "decimal(19,4)": ""} {
			got, srv, err := extracted(t, project.ResponseBinary, override("Amount", typ))
			if strings.Contains(fmtErr(err), "reads each cell as the server printed it") || want != "" && (err != nil || got != want) {
				t.Errorf("under %s the extract table holds %q, %v", typ, got, err)
			}
			answeredInBinary(t, srv, 1)
		}
	})
	t.Run("not a column that declares a type", func(t *testing.T) {
		got, srv, err := extracted(t, project.ResponseBinary, override("Category", "nvarchar(30)"))
		if err != nil || got != "Bikes 0.1" {
			t.Errorf("the extract table holds %q, %v", got, err)
		}
		answeredInBinary(t, srv, 1)
	})
}

func fmtErr(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
