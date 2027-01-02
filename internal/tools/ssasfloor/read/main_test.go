package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

const sales = "SELECT the grid"

var (
	customer = xmlatest.Field{Name: "[Customer].[Customer].[MEMBER_CAPTION]", Type: "xsd:string"}
	amount   = xmlatest.Field{Name: "[Measures].[Amount]"}
)

// sold is one row of the grid: a customer, and an amount where there is one.
func sold(name, typed, value string) string {
	row := "<" + xmlatest.ElementName(customer.Name) + ">" + name + "</" + xmlatest.ElementName(customer.Name) + ">"
	if typed != "" {
		e := xmlatest.ElementName(amount.Name)
		row += "<" + e + ` xsi:type="` + typed + `">` + value + "</" + e + ">"
	}
	return row
}

// landed reads the grid of these rows once, as the program does.
func landed(t *testing.T, rows ...string) (result, error) {
	t.Helper()
	srv := xmlatest.Start(t, xmlatest.Options{})
	// The clock on Windows is coarse: the reply takes long enough to be timed.
	srv.ReplyAfter(sales, xmlatest.Rowset([]xmlatest.Field{customer, amount}, rows...), 40*time.Millisecond)
	return read(context.Background(), request{
		host: srv.Host(), port: srv.Port(), database: "bench",
		user: xmlatest.Domain + `\` + xmlatest.User, password: xmlatest.Password,
		statement: sales, language: "mdx", digest: true,
	})
}

func TestAReadLandsTheStatementAndSaysWhatLanded(t *testing.T) {
	got, err := landed(t, sold("1", "xsd:double", "1.5"), sold("2", "", ""), sold("3", "xsd:double", "2.5"))
	if err != nil {
		t.Fatal(err)
	}
	if got.Rows != 3 || got.Columns != 2 {
		t.Errorf("landed %d rows of %d columns, want 3 of 2", got.Rows, got.Columns)
	}
	if got.Seconds <= 0 || got.DuckDB == "" {
		t.Errorf("the time is %v s and DuckDB %q", got.Seconds, got.DuckDB)
	}
}

// The process's peak, DuckDB's table in it, in bytes: the test's own process
// holds DuckDB, so less than 16 MiB is another unit or no reading.
func TestAReadSaysItsPeakMemory(t *testing.T) {
	got, err := landed(t, sold("1", "xsd:double", "1.5"))
	if err != nil {
		t.Fatal(err)
	}
	if got.PeakMemory < 16<<20 || got.PeakMemory > 64<<30 {
		t.Errorf("the peak memory is %d bytes", got.PeakMemory)
	}
}

// The digest is what the two builds' extract tables are held to: it is the
// same for the same rows in any order, and for nothing else.
func TestTheDigestIsOfTheRowsWhateverTheirOrder(t *testing.T) {
	one, two, empty := sold("1", "xsd:double", "1.5"), sold("2", "xsd:double", "2.5"), sold("3", "", "")
	digest := func(rows ...string) string {
		t.Helper()
		got, err := landed(t, rows...)
		if err != nil {
			t.Fatal(err)
		}
		if got.Digest == "" {
			t.Fatal("no digest")
		}
		return got.Digest
	}
	want := digest(one, two, empty)
	if got := digest(empty, two, one); got != want {
		t.Errorf("the same rows in another order: %s, want %s", got, want)
	}
	for what, rows := range map[string][]string{
		"a value changed":         {one, sold("2", "xsd:double", "2.25"), empty},
		"an amount under another": {sold("1", "xsd:double", "2.5"), sold("2", "xsd:double", "1.5"), empty},
		"a null that became a 0":  {one, two, sold("3", "xsd:double", "0")},
		"a row twice":             {one, two, empty, empty},
		"a row lost":              {one, two},
	} {
		if digest(rows...) == want {
			t.Errorf("%s: the digest is the same", what)
		}
	}
}

func TestANullAndTheWordNULLDigestApart(t *testing.T) {
	one := sold("1", "xsd:double", "1")
	null, err := landed(t, one, strings.TrimPrefix(sold("", "xsd:double", "2"), sold("", "", "")))
	if err != nil {
		t.Fatal(err)
	}
	word, err := landed(t, one, sold("NULL", "xsd:double", "2"))
	if err != nil {
		t.Fatal(err)
	}
	if null.Digest == word.Digest {
		t.Error("a null and the text NULL give one digest")
	}
}

// A read that was tried again took the time of two.
func TestAReadThatWasTriedAgainIsNoRead(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{})
	whole := xmlatest.Rowset([]xmlatest.Field{customer, amount}, sold("1", "xsd:double", "1.5"))
	lost := xmlatest.Exception(xmlatest.Error{Code: 0xC11C0009, Description: "The operation was cancelled because of locking conflicts."})
	srv.InTurn(sales, xmlatest.Turn{Document: xmlatest.AfterRows(xmlatest.Rowset([]xmlatest.Field{customer, amount}), lost)}, xmlatest.Turn{Document: whole})
	_, err := read(context.Background(), request{
		host: srv.Host(), port: srv.Port(), database: "bench",
		user: xmlatest.Domain + `\` + xmlatest.User, password: xmlatest.Password, statement: sales, language: "mdx",
	})
	if err == nil || !strings.Contains(err.Error(), "tried again") {
		t.Errorf("a read of two attempts gave %v", err)
	}
}

func TestAReadThatFailsSaysWhy(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{})
	_, err := read(context.Background(), request{
		host: srv.Host(), port: srv.Port(), database: "bench",
		user: xmlatest.Domain + `\` + xmlatest.User, password: "not it", statement: sales, language: "mdx",
	})
	if err == nil || !strings.Contains(err.Error(), "closed the connection during login") {
		t.Errorf("a refused login gave %v", err)
	}
}
