package local_test

// The key response_encoding of an SSAS source, through the engine (the SSAS
// reader spec #581, sections 7, 8 and 10): what a run, plan and doctor ask
// for, and the two refusals a run under binary can meet.

import (
	"slices"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// binaryReplies fails unless the cube's fake answered this many statements
// in binary XML.
func (c *cube) binaryReplies(t *testing.T, want int) {
	t.Helper()
	if got := c.srv.Stats(); got.BinaryReplies != want {
		t.Errorf("the server answered %d of %d statements in binary XML, want %d", got.BinaryReplies, got.Statements, want)
	}
}

// A run's statement asks for what the key says, and lands the same target
// either way. plan's read of the statement's columns asks for text whatever
// the key.
func TestARunAsksForWhatTheKeySaysAndPlanForText(t *testing.T) {
	t.Parallel()
	for written, want := range map[string]int{"": 0, "response_encoding: text\n": 0, "response_encoding: binary\n": 1} {
		t.Run(strings.TrimSpace(written), func(t *testing.T) {
			t.Parallel()
			c := newCube(t, "strategy: full\n")
			c.source(t, written)
			c.serve(cubeMonths, []string{"1", "north", "10.5"}, []string{"2", "", "-0.0001"})

			planned(t, c.plan(t), "sales")
			c.srv.AwaitDisconnect(t)
			c.binaryReplies(t, 0)

			result, err := c.run(t)
			counts(t, succeeded(t, result, err), 2, 2, 0)
			c.binaryReplies(t, want)
			if got, want := c.landed("Month", "Region", "Amount"), []string{"1|north|10.5000", "2|NULL|-0.0001"}; !slices.Equal(got, want) {
				t.Errorf("the target's rows: got %q, want %q", got, want)
			}
		})
	}
}

// doctor's fixed statement follows the key.
func TestDoctorsFixedStatementFollowsTheKey(t *testing.T) {
	t.Parallel()
	for written, want := range map[string]int{"": 0, "response_encoding: text\n": 0, "response_encoding: binary\n": 1} {
		t.Run(strings.TrimSpace(written), func(t *testing.T) {
			t.Parallel()
			c := newCube(t, "strategy: full\n")
			c.source(t, written)
			c.serveFixed()
			if got := c.connects(t); !got.OK {
				t.Errorf("source_connects: %+v", got)
			}
			c.srv.AwaitDisconnect(t)
			c.binaryReplies(t, want)
		})
	}
}

// A values statement asks for text under binary, and each chunk's statement
// for binary.
func TestAValuesStatementAsksForTextUnderBinary(t *testing.T) {
	t.Parallel()
	c := newCube(t, "")
	c.source(t, "response_encoding: binary\n")
	const values = "EVALUATE VALUES(Sales[Month])"
	c.pipeline(t, "sales", monthStatement, "chunks: {query: \""+values+"\"}\nstrategy: full\n")
	month := []xmlatest.Field{{Name: "Sales[Month]", Type: "xsd:long"}}
	c.srv.Reply(values, cubeRowset(month, []string{"1"}, []string{"2"}))
	c.month("1", cubeMonths, []string{"1", "north", "10.5"})
	c.month("2", cubeMonths, []string{"2", "south", "20"})

	result, err := c.run(t)
	counts(t, succeeded(t, result, err), 2, 2, 0)
	if got := c.srv.Stats(); got.Statements != 3 || got.BinaryReplies != 2 {
		t.Errorf("of %d statements %d were answered in binary XML; want the two chunks' of three", got.Statements, got.BinaryReplies)
	}
}

// The fixed words of the refusal of a type pair (section 10), which are a
// contract once released (ADR 0007).
const refusedPair = "column Month is declared `xsd:long` and a cell of it was sent as `SQL-INT`, " +
	"which scoot does not read from binary XML: set `response_encoding: text` on the source to read it as text"

// With binary, a cell of a type pair the reader has no entry for fails the
// run as extract_failed, in the fixed words, and never as a lost
// connection. With text the same server is read.
func TestACellOfATypePairWithNoEntryFailsTheRunByName(t *testing.T) {
	t.Parallel()
	opts := xmlatest.Options{BinaryReplies: xmlatest.BinaryOptions{
		SendAs: func(column string, row int) xmlatest.BinaryType {
			if column == "Month" {
				return xmlatest.SQLInt
			}
			return 0
		},
	}}
	c := newCubeOn(t, opts, "", "strategy: full\n")
	c.serve(cubeMonths, []string{"777", "north", "10.5"})

	result, err := c.run(t)
	counts(t, succeeded(t, result, err), 1, 1, 0)

	c.source(t, "response_encoding: binary\n")
	result, err = c.run(t)
	message := failedPipeline(t, result, err, engine.FailExtractFailed).Error.Message
	t.Logf("the run says: %s", message)
	says(t, message, refusedPair)
	for _, not := range []string{"777", "lost", `"Month"`, "row 1"} {
		if strings.Contains(message, not) {
			t.Errorf("the error holds %q: %s", not, message)
		}
	}
	if got, want := c.landed("Month", "Region", "Amount"), []string{"777|north|10.5000"}; !slices.Equal(got, want) {
		t.Errorf("the target's rows: got %q, want %q", got, want)
	}
}

// With binary, a pipeline whose undeclared MDX column is overridden to a
// type that reads each cell as the server printed it is refused by name
// before a row is read: binary XML does not carry that text. With text it
// lands each cell as printed.
func TestAnOverrideToTextUnderBinaryFailsTheRunByName(t *testing.T) {
	t.Parallel()
	c := newCube(t, "")
	c.mdx(t, "strategy: full\ncolumns: {amount: {type: nvarchar(30)}}\n")
	c.srv.Reply(mdxStatement, measuredRowset(captionAndAmount, []string{"Bikes", "double 1.E-1"}, []string{"Clothing", "short 007"}))

	c.source(t, "response_encoding: binary\n")
	result, err := c.run(t)
	p := failedPipeline(t, result, err, engine.FailExtractFailed)
	t.Logf("the run says: %s", p.Error.Message)
	says(t, p.Error.Message, "column Amount declares no type and its column override, nvarchar(30), reads each cell as the server printed it, "+
		"which binary XML does not carry: set `response_encoding: text` on the source to read it as text")
	if p.RowsExtracted != nil && *p.RowsExtracted != 0 {
		t.Errorf("%d rows were extracted before the refusal", *p.RowsExtracted)
	}
	if exists(t, c.f, "sales") {
		t.Error("the target was created")
	}
}

// The same pipeline under text, which is the way out the refusal names.
func TestAnOverrideToTextUnderTextLandsEachCellAsPrinted(t *testing.T) {
	t.Parallel()
	c := newCube(t, "")
	c.mdx(t, "strategy: full\ncolumns: {amount: {type: nvarchar(30)}}\n")
	c.srv.Reply(mdxStatement, measuredRowset(captionAndAmount, []string{"Bikes", "double 1.E-1"}, []string{"Clothing", "short 007"}))
	c.source(t, "response_encoding: text\n")

	result, err := c.run(t)
	counts(t, succeeded(t, result, err), 2, 2, 0)
	if got, want := c.landed(bracketed(captionName), bracketed(amountName)), []string{"Bikes|1.E-1", "Clothing|007"}; !slices.Equal(got, want) {
		t.Errorf("the target's rows: got %q, want %q", got, want)
	}
}
