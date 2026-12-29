package mssql_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// Which texts are one value is the server's to say, by the collation and the
// type of the column they stand in.
func TestSameTextTellsOneValueAsTheColumnsCollationDoes(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	ctx := context.Background()
	for name, tc := range map[string]struct {
		collation, typ string
		texts          []string
		// want has one letter for each text: texts with one letter are one value.
		want string
	}{
		"case and trailing spaces":        {"Latin1_General_CI_AS", "nvarchar(450)", []string{"North", "north", "NORTH ", "south", "Nörth"}, "aaabc"},
		"accents":                         {"Latin1_General_CI_AI", "nvarchar(450)", []string{"North", "nörth", "south"}, "aab"},
		"a binary collation":              {"Latin1_General_100_BIN2", "nvarchar(450)", []string{"North", "north", "North"}, "aba"},
		"case that counts":                {"Latin1_General_CS_AS", "varchar(20)", []string{"North", "north"}, "ab"},
		"a quote, a bracket and an emoji": {"Latin1_General_100_CI_AS_SC", "nvarchar(50)", []string{"it's]", "IT'S]", "a😀", "a😁"}, "aabc"},
		"one text":                        {"Latin1_General_CI_AS", "nvarchar(450)", []string{"x", "x"}, "aa"},
		"none":                            {"Latin1_General_CI_AS", "nvarchar(450)", nil, ""},
	} {
		same, err := mssql.SameText(ctx, f.Server(), tc.collation, tc.typ, tc.texts)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		letters, got := map[int64]byte{}, ""
		for _, text := range tc.texts {
			n := same[text]
			if letters[n] == 0 {
				letters[n] = byte('a' + len(letters))
			}
			got += string(letters[n])
		}
		if got != tc.want {
			t.Errorf("%s: %q are told apart as %s, want %s", name, tc.texts, got, tc.want)
		}
	}
	if _, err := mssql.SameText(ctx, f.Server(), "x; DROP TABLE y", "nvarchar(450)", []string{"a", "b"}); err == nil {
		t.Error("a name that is not a collation's gave no error")
	}
}

// More texts than one INSERT takes are still compared with each other.
func TestSameTextComparesMoreTextsThanOneStatementHolds(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	var texts []string
	for i := range 2_500 {
		texts = append(texts, fmt.Sprintf("a/file-%05d.csv", i))
	}
	texts = append(texts, "A/FILE-00000.CSV", "A/FILE-02499.CSV")
	same, err := mssql.SameText(context.Background(), f.Server(), "Latin1_General_CI_AS", "nvarchar(450)", texts)
	if err != nil {
		t.Fatal(err)
	}
	distinct := map[int64]bool{}
	for _, n := range same {
		distinct[n] = true
	}
	if len(distinct) != 2_500 || same[texts[0]] != same[texts[2_500]] || same[texts[2_499]] != same[texts[2_501]] {
		t.Errorf("%d values among %d texts, want 2,500, with the first and the last of them in both cases", len(distinct), len(texts))
	}
}
