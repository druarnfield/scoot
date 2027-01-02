package binxml

// The decoder over replies that real SSAS 2022 sent. Each statement was
// answered once as binary XML and once as text, and the tree the decoder
// reads from the one is held to the other. What the fake server writes for
// the same text is held to the same bytes in ../xmlatest/binary_test.go.

import (
	"bytes"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const realRepliesDir = "../testdata/binary"

// realReply is a reply in binary XML, <name>.binxml, and its text twin,
// <name>.xml, as the server sent them. They are from Actions run 53116915566
// (#572, the branch research/ssas-binxml), whose artifacts are not kept.
type realReply struct {
	statement string
	// text and binary are the one value the two replies do not agree on, in
	// the form two trees are compared in. They are empty where there is none.
	text, binary string
}

// realReplies are the files of the folder. A name begins with the server's
// mode. The Tabular model and the databases' names are the run's own, and
// Adventure Works is Microsoft's sample.
var realReplies = map[string]realReply{
	"tabular-dax-types": {statement: `EVALUATE ROW("i_zero", 0,
  "i_one", 1,
  "i_minus", -1,
  "i_max", 9223372036854775807,
  "i_min", -9223372036854775807 - 1,
  "i_2p53", 9007199254740993,
  "i_2p31", 2147483648,
  "d_tenth", 0.1,
  "d_sum", 0.1 + 0.2,
  "d_third", DIVIDE(1, 3),
  "d_huge", 1.5e300,
  "d_max", 1.7976931348623157e308,
  "d_16m", 16777217 * 1.0,
  "d_eps", 1 + 1 / 4503599627370496,
  "c_four", CURRENCY(1234.5678),
  "c_small", CURRENCY(0.0001),
  "c_neg", CURRENCY(-1234.5678),
  "c_big", CURRENCY(900000000000000) + CURRENCY(0.5807),
  "c_eight", CURRENCY(1.23456789),
  "c_third", CURRENCY(1) / 3,
  "t_date", DATE(2024, 2, 29),
  "t_time", DATE(2024, 2, 29) + TIME(13, 14, 15),
  "t_ms1", DATE(2024, 1, 1) + 1 / 86400000,
  "t_ms2", DATE(2024, 1, 1) + 2 / 86400000,
  "t_ms5", DATE(2024, 1, 1) + 5 / 86400000,
  "t_ms789", DATE(2024, 1, 1) + 45296789 / 86400000,
  "t_ms999", DATE(2024, 1, 1) + 86399999 / 86400000,
  "t_1899", DATE(1899, 12, 31),
  "t_1900", DATE(1900, 3, 1),
  "t_9999", DATE(9999, 12, 31),
  "b_true", TRUE(),
  "b_false", FALSE(),
  "s_empty", "",
  "s_space", " ",
  "s_pad", "  a  ",
  "s_xml", "<&>""'",
  "s_white", "a" & UNICHAR(9) & "b" & UNICHAR(10) & "c" & UNICHAR(13) & "d",
  "s_latin", "héllo wörld",
  "s_cjk", "日本語",
  "s_astral", "😀",
  "s_comb", "e" & UNICHAR(769),
  "s_127", REPT("a", 127),
  "s_128", REPT("a", 128),
  "blank", BLANK())`},
	"tabular-dax-nulls": {statement: `EVALUATE UNION(
  ROW("i", 1, "d", 0.5, "c", CURRENCY(1.5), "s", "a", "t", DATE(2020, 1, 2), "b", TRUE()),
  ROW("i", BLANK(), "d", BLANK(), "c", BLANK(), "s", BLANK(), "t", BLANK(), "b", BLANK()),
  ROW("i", 2, "d", BLANK(), "c", CURRENCY(2), "s", "", "t", BLANK(), "b", FALSE()))`},
	"tabular-dax-names":         {statement: `EVALUATE ROW("a b", 1, "é col", 2, "x.y", 3, "1st", 4, "a<b", 5)`},
	"tabular-dax-empty":         {statement: `EVALUATE FILTER(ROW("n", 1, "s", "x", "c", CURRENCY(1)), FALSE())`},
	"tabular-dax-negative-zero": {statement: `EVALUATE ROW("d_negzero", -0.0)`, text: `{"type": "SQL-FLOAT", "value": "0"}`, binary: `{"type": "SQL-FLOAT", "value": "-0"}`},
	"tabular-dax-nan":           {statement: `EVALUATE ROW("d_nan", 0 / 0)`},
	"tabular-mdx-fault":         {statement: `SELECT {[Measures].[nothing]} ON COLUMNS FROM`},
	"tabular-discover-cubes":    {statement: `SELECT * FROM $SYSTEM.MDSCHEMA_CUBES`},
	"md-dax-negative-zero":      {statement: `EVALUATE ROW("d_negzero", -0.0)`, text: `{"type": "SQL-FLOAT", "value": "0"}`, binary: `{"type": "SQL-FLOAT", "value": "-0"}`},
	"md-dax-fault":              {statement: `EVALUATE ROW("x", 1 +)`},
	"md-mdx-types": {statement: `WITH MEMBER [Measures].[p_int] AS 42
  MEMBER [Measures].[p_big] AS 9007199254740993
  MEMBER [Measures].[p_dbl] AS 0.1
  MEMBER [Measures].[p_third] AS 1 / 3
  MEMBER [Measures].[p_huge] AS 1.5e300
  MEMBER [Measures].[p_16m] AS 16777217.5
  MEMBER [Measures].[p_str] AS "héllo <&> 日本 😀"
  MEMBER [Measures].[p_empty] AS ""
  MEMBER [Measures].[p_date] AS CDate("2024-02-29 13:14:15")
  MEMBER [Measures].[p_bool] AS (1 = 1)
  MEMBER [Measures].[p_false] AS (1 = 2)
  MEMBER [Measures].[p_null] AS NULL
SELECT {[Measures].[p_int], [Measures].[p_big], [Measures].[p_dbl], [Measures].[p_third], [Measures].[p_huge], [Measures].[p_16m], [Measures].[p_str], [Measures].[p_empty], [Measures].[p_date], [Measures].[p_bool], [Measures].[p_false], [Measures].[p_null]} ON COLUMNS FROM [Adventure Works]`},
	"md-mdx-mixed": {statement: `WITH MEMBER [Measures].[mix] AS
  CASE WHEN IsEmpty([Measures].[Internet Order Quantity]) THEN NULL
       WHEN [Measures].[Internet Order Quantity] > 20000 THEN "many"
       WHEN [Measures].[Internet Order Quantity] > 3000 THEN [Measures].[Internet Sales Amount]
       ELSE [Measures].[Internet Order Quantity] / 7 END
SELECT {[Measures].[mix], [Measures].[Internet Order Quantity]} ON COLUMNS,
  [Date].[Calendar Year].[Calendar Year].MEMBERS ON ROWS
FROM [Adventure Works]`},
	"md-mdx-real": {statement: `WITH MEMBER [Measures].[p_csng] AS CSng(0.1)
SELECT {[Measures].[p_csng]} ON COLUMNS FROM [Adventure Works]`},
	"md-mdx-byte": {statement: `WITH MEMBER [Measures].[p_cbyte] AS CByte(200)
SELECT {[Measures].[p_cbyte]} ON COLUMNS FROM [Adventure Works]`},
}

func realFile(t *testing.T, file string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(realRepliesDir, file))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestARealReplyIsReadAsItsTextTwin(t *testing.T) {
	for _, name := range slices.Sorted(maps.Keys(realReplies)) {
		t.Run(name, func(t *testing.T) {
			reply := realReplies[name]
			want := written(t, twinTree(t, string(realFile(t, name+".xml"))))
			if reply.text != "" {
				if n := strings.Count(want, reply.text); n != 1 {
					t.Fatalf("the text holds %s %d times, want once", reply.text, n)
				}
				want = strings.Replace(want, reply.text, reply.binary, 1)
			}
			readsAs(t, realFile(t, name+".binxml"), want)
		})
	}
}

// ofALogin is wider than notAFixture in ../fixtures_test.go: a name of binary
// XML has no "<" before it.
var ofALogin = regexp.MustCompile(`(?i)sspi|session`)

// Every file of the folder has its statement here, and none holds anything of
// a login or a session. A name that is defined and not used is in no tree, so
// a binary reply is searched as bytes, without the zeros of its UTF-16.
func TestEveryRealReplyIsListedAndHoldsNothingOfALogin(t *testing.T) {
	var want, got []string
	for name := range realReplies {
		want = append(want, name+".binxml", name+".xml")
	}
	entries, err := os.ReadDir(realRepliesDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() != ".gitattributes" {
			got = append(got, e.Name())
		}
	}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("the folder holds %q; the listed replies are %q", got, want)
	}
	for _, file := range got {
		if found := ofALogin.Find(bytes.ReplaceAll(realFile(t, file), []byte{0}, nil)); found != nil {
			t.Errorf("%s holds %q", file, found)
		}
	}
}
