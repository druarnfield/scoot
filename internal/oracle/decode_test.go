package oracle_test

import (
	"errors"
	"strings"
	"testing"
	"unicode/utf16"

	go_ora "github.com/sijms/go-ora/v3"

	"github.com/druarnfield/scoot/internal/oracle"
)

func utf16Units(s string) []uint16 { return utf16.Encode([]rune(s)) }

// These tests need no database: the bytes are Oracle's, written by hand.

func TestANumberOfAtMost18DigitsIsDecodedAsAnInteger(t *testing.T) {
	t.Parallel()
	l, err := land(t, []go_ora.RawColumn{
		{Name: "N", DataType: tNumber, TypeName: "NUMBER", Precision: 18, Scale: 0, Raw: true},
	}, noCoders{}, rows(
		[]any{hexBytes("c102")},                 // 1
		[]any{hexBytes("80")},                   // 0
		[]any{hexBytes("3e6466")},               // -1
		[]any{hexBytes("c20203")},               // 102
		[]any{hexBytes("c9646464646464646464")}, // 999999999999999999
		[]any{hexBytes("36020202020202020202")}, // -999999999999999999
		[]any{nil},
	))
	if err != nil {
		t.Fatal(err)
	}
	same(t, "types", l.types(), []string{"N BIGINT"})
	same(t, "values", l.text("SELECT N FROM decoded ORDER BY rowid"),
		[]string{"1", "0", "-1", "102", "999999999999999999", "-999999999999999999", "NULL"})
}

func TestANumberWithAScaleIsDecodedAsADecimalOfItsSize(t *testing.T) {
	t.Parallel()
	l, err := land(t, []go_ora.RawColumn{
		{Name: "MONEY", DataType: tNumber, TypeName: "NUMBER", Precision: 9, Scale: 2, Raw: true},
		{Name: "SMALL", DataType: tNumber, TypeName: "NUMBER", Precision: 3, Scale: 5, Raw: true},
	}, noCoders{}, rows(
		[]any{hexBytes("c102"), hexBytes("bf0b")},       // 1 and 0.001
		[]any{hexBytes("c2020333"), hexBytes("bf031f")}, // 102.5 and 0.00023
		[]any{hexBytes("3e653366"), nil},                // -0.5
	))
	if err != nil {
		t.Fatal(err)
	}
	same(t, "types", l.types(), []string{"MONEY DECIMAL(9,2)", "SMALL DECIMAL(5,5)"})
	same(t, "values", l.text("SELECT * FROM decoded ORDER BY rowid"),
		[]string{"1.00 | .00100", "102.50 | .00023", "-0.50 | NULL"}) // as DuckDB prints a decimal(5,5)
}

// The text decoder: a NUMBER of more than 18 digits or of no declared size,
// and a FLOAT, are exact text.
func TestAnyOtherNumberIsDecodedAsExactText(t *testing.T) {
	t.Parallel()
	number := func(name, typ string, precision, scale int) go_ora.RawColumn {
		return go_ora.RawColumn{Name: name, DataType: tNumber, TypeName: typ, Precision: precision, Scale: scale, Raw: true}
	}
	l, err := land(t, []go_ora.RawColumn{
		number("ANY", "NUMBER", 38, -1), number("F", "FLOAT", 38, -1), number("N19", "NUMBER", 19, 0), number("N38_3", "NUMBER", 38, 3),
	}, noCoders{}, rows(
		[]any{hexBytes("c102"), hexBytes("c10233"), hexBytes("c20203"), hexBytes("80")},
		[]any{hexBytes("c02222222222222222222222222222222222222222"), hexBytes("3e653366"), hexBytes("3e6466"), hexBytes("c00b")},
		[]any{hexBytes("cf0d23394f5b0d23394f5b0d23394f5b"), hexBytes("8002"), nil, hexBytes("c30b")},
	))
	if err != nil {
		t.Fatal(err)
	}
	same(t, "types", l.types(), []string{"ANY VARCHAR", "F VARCHAR", "N19 VARCHAR", "N38_3 VARCHAR"})
	same(t, "values", l.text("SELECT * FROM decoded ORDER BY rowid"), []string{
		"1 | 1.5 | 102 | 0",
		"0.3333333333333333333333333333333333333333 | -0.5 | -1 | 0.1",
		"123456789012345678901234567890 | 0." + strings.Repeat("0", 129) + "1 | NULL | 100000",
	})
}

// What a decoder refuses names the column and the row and never the bytes.
func TestAValueADecoderRefusesNamesItsColumnAndRowAndNeverItsBytes(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		column go_ora.RawColumn
		good   string
		bad    string
		is     error
	}{
		{"infinity", go_ora.RawColumn{Name: "AMOUNT", DataType: tNumber, TypeName: "NUMBER", Precision: 38, Scale: -1, Raw: true}, "c102", "ff65", oracle.ErrInfinity},
		{"minus infinity", go_ora.RawColumn{Name: "AMOUNT", DataType: tNumber, TypeName: "NUMBER", Precision: 9, Scale: 0, Raw: true}, "c102", "00", oracle.ErrInfinity},
		{"a CLOB ending on half a surrogate pair", go_ora.RawColumn{Name: "AMOUNT", DataType: tLongVarChar, TypeName: "NCLOB", CharsetID: 2000, CharsetForm: 2, Raw: true}, "0061", "0061d83d", oracle.ErrSurrogate},
		{"a region name", go_ora.RawColumn{Name: "AMOUNT", DataType: tTimestampTZ, TypeName: "TIMESTAMP WITH TIME ZONE", Raw: true}, "78780102040506075bca00593c", "787807020405060000000085c7", oracle.ErrRegion},
	}
	for _, c := range cases {
		_, err := land(t, []go_ora.RawColumn{c.column}, noCoders{}, rows([]any{hexBytes(c.good)}, []any{nil}, []any{hexBytes(c.bad)}, []any{hexBytes(c.good)}))
		var refused *oracle.DecodeError
		if !errors.As(err, &refused) {
			t.Errorf("%s: got %v, want a value refused", c.name, err)
			continue
		}
		if refused.Column != "AMOUNT" || refused.Row != 3 || !errors.Is(err, c.is) {
			t.Errorf("%s: refused column %q row %d as %v, want AMOUNT, 3, %v", c.name, refused.Column, refused.Row, refused.Err, c.is)
		}
		text := strings.ToLower(err.Error())
		if !strings.Contains(text, "column amount, row 3") {
			t.Errorf("%s: the error does not name the column and row: %v", c.name, err)
		}
		if strings.Contains(text, c.bad) {
			t.Errorf("%s: the error shows the bytes: %v", c.name, err)
		}
	}
}

// A date the target cannot hold as Oracle prints it goes to the companion
// column, as the check before writing shows one, and its value is NULL.
func TestADateIsThePrintedFieldsAndOneTheTargetCannotHoldIsCompanionText(t *testing.T) {
	t.Parallel()
	l, err := land(t, []go_ora.RawColumn{
		{Name: "D", DataType: tDate, TypeName: "DATE", Raw: true},
		{Name: "TS", DataType: tTimestamp, TypeName: "TIMESTAMP", Scale: 9, Raw: true},
		{Name: "TL", DataType: tTimestampLTZ, TypeName: "TIMESTAMP WITH LOCAL TIME ZONE", Scale: 6, Raw: true},
	}, noCoders{}, rows(
		// 2020-01-02; 2020-01-02 03:04:05.123456789; 2020-01-02 03:04:05
		[]any{hexBytes("78780102010101"), hexBytes("78780102040506075bcd15"), hexBytes("78780102040506")},
		// 1500-02-29, a leap day of the Julian calendar alone, in each
		[]any{hexBytes("7364021d010101"), hexBytes("7364021d0d01010756b5b3"), hexBytes("7364021d0d0101")},
		// 15 March 44 BC, and 0001-01-01, the first day the target holds
		[]any{hexBytes("6438030f0d0101"), hexBytes("64650101010101"), hexBytes("6438030f0d0101")},
		// 1582-10-04, which Oracle prints the day before 1582-10-15; 1600-02-29, a leap day of both calendars
		[]any{hexBytes("73b60a04010101"), hexBytes("7464021d010101"), nil},
		[]any{nil, nil, nil},
	))
	if err != nil {
		t.Fatal(err)
	}
	same(t, "types", l.types(), []string{"D TIMESTAMP", "D__PRINTED VARCHAR", "TS TIMESTAMP", "TS__PRINTED VARCHAR", "TL TIMESTAMP", "TL__PRINTED VARCHAR"})
	same(t, "values", l.text("SELECT * FROM decoded ORDER BY rowid"), []string{
		"2020-01-02 00:00:00 | NULL | 2020-01-02 03:04:05.123456 | NULL | 2020-01-02 03:04:05 | NULL",
		"NULL | 1500-02-29 00:00:00 | NULL | 1500-02-29 12:00:00.123123 | NULL | 1500-02-29 12:00:00 +00:00",
		"NULL | -0044-03-15 12:00:00 | 0001-01-01 00:00:00 | NULL | NULL | -0044-03-15 12:00:00 +00:00",
		"1582-10-04 00:00:00 | NULL | 1600-02-29 00:00:00 | NULL | NULL | NULL",
		"NULL | NULL | NULL | NULL | NULL | NULL",
	})
	for col, want := range []int{1, 3, 5} {
		if at, has := l.dec.Companion(col); !has || at != want || l.dec.Value(col) != want-1 {
			t.Errorf("column %d: value at %d, companion at %d (%v), want %d and %d", col, l.dec.Value(col), at, has, want-1, want)
		}
	}
}

func TestACompanionColumnTakesANameNoResultColumnHas(t *testing.T) {
	t.Parallel()
	l, err := land(t, []go_ora.RawColumn{
		{Name: "D", DataType: tDate, TypeName: "DATE", Raw: true},
		{Name: "D__PRINTED", DataType: tDate, TypeName: "DATE", Raw: true},
		{Name: "D__PRINTED_", DataType: tNumber, TypeName: "NUMBER", Precision: 4, Raw: true},
	}, noCoders{}, rows([]any{nil, nil, nil}))
	if err != nil {
		t.Fatal(err)
	}
	same(t, "types", l.types(), []string{"D TIMESTAMP", "D__PRINTED__ VARCHAR", "D__PRINTED TIMESTAMP", "D__PRINTED__PRINTED VARCHAR", "D__PRINTED_ BIGINT"})
	if at, has := l.dec.Companion(2); has {
		t.Errorf("a NUMBER has a companion at %d", at)
	}
}

// The server does not send a value again that the row before had: the
// decoder is told so, and gives the column the value it had, a NULL and a
// date for the companion included, and across the end of a batch.
func TestAValueTheServerDoesNotResendIsThePreviousRows(t *testing.T) {
	t.Parallel()
	feed := [][]any{
		{hexBytes("c102"), hexBytes("0061d83dde00"), hexBytes("7364021d010101"), hexBytes("0102"), nil},
		{repeat, repeat, repeat, repeat, repeat},
		{hexBytes("c103"), repeat, hexBytes("78780102010101"), repeat, hexBytes("c10233")},
	}
	for i := 0; i < 5000; i++ {
		feed = append(feed, []any{repeat, repeat, repeat, repeat, repeat})
	}
	l, err := land(t, []go_ora.RawColumn{
		{Name: "N", DataType: tNumber, TypeName: "NUMBER", Precision: 4, Raw: true},
		{Name: "C", DataType: tLongVarChar, TypeName: "NCLOB", CharsetID: 2000, CharsetForm: 2, Raw: true},
		{Name: "D", DataType: tDate, TypeName: "DATE", Raw: true},
		{Name: "R", DataType: tRaw, TypeName: "RAW", Raw: true},
		{Name: "F", DataType: tNumber, TypeName: "FLOAT", Precision: 38, Scale: -1, Raw: true},
	}, noCoders{}, rows(feed...))
	if err != nil {
		t.Fatal(err)
	}
	same(t, "values", l.text(`SELECT N, C, D, D__PRINTED, hex(R), F, count(*) FROM decoded GROUP BY ALL ORDER BY min(rowid)`), []string{
		"1 | a😀 | NULL | 1500-02-29 00:00:00 | 0102 | NULL | 2",
		"2 | a😀 | 2020-01-02 00:00:00 | NULL | 0102 | 1.5 | 5001",
	})
}

func TestTheOtherTypesAreDecoded(t *testing.T) {
	t.Parallel()
	// A character and then pairs, so that a pair lies across the end of the
	// first piece the UTF-16 decoder takes.
	long := "a" + strings.Repeat("😀", 3000)
	var utf16 []byte
	for _, u := range utf16Units(long) {
		utf16 = append(utf16, byte(u>>8), byte(u))
	}
	l, err := land(t, []go_ora.RawColumn{
		{Name: "BF", DataType: tBinaryFloat, TypeName: "BINARY_FLOAT", Raw: true},
		{Name: "BD", DataType: tBinaryDouble, TypeName: "BINARY_DOUBLE", Raw: true},
		{Name: "TZ", DataType: tTimestampTZ, TypeName: "TIMESTAMP WITH TIME ZONE", Scale: 9, Raw: true},
		{Name: "V", DataType: tVarchar, TypeName: "VARCHAR2", CharsetID: 873, CharsetForm: 1, Raw: true},
		{Name: "NC", DataType: tChar, TypeName: "NCHAR", CharsetID: 2000, CharsetForm: 2, Raw: true},
		{Name: "B", DataType: tLongRaw, TypeName: "BLOB", Raw: true},
		{Name: "OK", DataType: tBoolean, TypeName: "BOOLEAN", Raw: true},
	}, noCoders{}, rows(
		[]any{hexBytes("bf800000"), hexBytes("bff0000000000000"), hexBytes("78780102040506075bca00593c"), []byte("naïve "), utf16, hexBytes("00ff"), hexBytes("01")},
		// -1.5 in each; UTC fields and an offset to add; false
		[]any{hexBytes("403fffff"), hexBytes("4007ffffffffffff"), hexBytes("78780102040506000000000f1e"), []byte("x"), hexBytes("00610020"), hexBytes("01"), hexBytes("00")},
		[]any{nil, nil, nil, nil, nil, nil, nil},
	))
	if err != nil {
		t.Fatal(err)
	}
	same(t, "types", l.types(), []string{"BF DOUBLE", "BD DOUBLE", "TZ VARCHAR", "V VARCHAR", "NC VARCHAR", "B BLOB", "OK BOOLEAN"})
	same(t, "values", l.text("SELECT BF, BD, TZ, V, CASE WHEN NC = ? THEN 'long' ELSE NC END, hex(B), OK FROM decoded ORDER BY rowid", long), []string{
		"1.0 | 1.0 | 2020-01-02 03:04:05.123456000+05:00 | naïve  | long | 00FF | true",
		"-1.5 | -1.5 | 2020-01-01 21:34:05-05:30 | x | a  | 01 | false",
		"NULL | NULL | NULL | NULL | NULL | NULL | NULL",
	})
}

// A type with no decoder is refused before any row, by its column and type.
func TestAColumnOfATypeWithNoDecoderIsRefusedBeforeAnyRow(t *testing.T) {
	t.Parallel()
	for _, c := range []go_ora.RawColumn{
		{Name: "SPAN", DataType: 182, TypeName: "INTERVAL YEAR TO MONTH", Raw: true},
		{Name: "SPAN", DataType: 11, TypeName: "ROWID"},
	} {
		_, err := oracle.NewDecoder([]go_ora.RawColumn{{Name: "N", DataType: tNumber, TypeName: "NUMBER", Precision: 4, Raw: true}, c}, noCoders{})
		if err == nil || !strings.Contains(err.Error(), "SPAN") || !strings.Contains(err.Error(), c.TypeName) {
			t.Errorf("%s: got %v, want the column and its type refused", c.TypeName, err)
		}
	}
}
