package conv

import (
	"fmt"
	"testing"

	"scoot-prototype/workbookreader/cell"
)

// batch is how many rows a column takes between two Resets.
const batch = 2048

func bench(b *testing.B, s Spec, value func(i int) cell.Value) {
	c := column(b, s, book)
	values := make([]cell.Value, batch)
	for i := range values {
		values[i] = value(i)
	}
	for _, v := range values { // the storage grows once
		c.Add(v, 1)
	}
	if c.Failed > 0 {
		b.Fatal(c.Failures)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if i%batch == 0 {
			c.Reset()
		}
		c.Add(values[i%batch], int32(i))
	}
	b.StopTimer()
	if c.Failed > 0 {
		b.Fatal(c.Failures)
	}
}

func price(i int) cell.Value  { return number(fmt.Sprintf("%d.%02d999999999998", 100+i, i%100)) } // 17 digits, as Excel writes most
func short(i int) cell.Value  { return number(fmt.Sprintf("%d.%02d", 100+i, i%100)) }
func whole(i int) cell.Value  { return number(fmt.Sprint(100000 + i)) }
func serial(i int) cell.Value { return formatted(fmt.Sprint(44000+i), "dd/mm/yyyy") }
func stamp(i int) cell.Value {
	return formatted(fmt.Sprintf("%d.%011d", 44000+i, i*48828125), "dd/mm/yyyy hh:mm")
}
func name(i int) cell.Value { return text(fmt.Sprintf("Bramble Hardware %d", i)) }

func BenchmarkStoredToDecimal(b *testing.B)     { bench(b, of("decimal(18,2)"), short) }
func BenchmarkStored17ToDecimal(b *testing.B)   { bench(b, of("decimal(18,2)"), price) }
func BenchmarkStored17ToDecimal38(b *testing.B) { bench(b, of("decimal(38,10)"), price) }
func BenchmarkStoredToInt(b *testing.B)         { bench(b, of("int"), whole) }
func BenchmarkStoredToFloat(b *testing.B)       { bench(b, of("float"), short) }
func BenchmarkStored17ToFloat(b *testing.B)     { bench(b, of("float"), price) }
func BenchmarkSerialToDate(b *testing.B)        { bench(b, of("date"), serial) }
func BenchmarkSerialToDatetime2(b *testing.B)   { bench(b, of("datetime2(3)"), stamp) }
func BenchmarkSerialToDateWithTwoFormats(b *testing.B) {
	bench(b, Spec{Type: "date", Formats: []string{"d/M/yyyy", "yyyyMMdd"}}, serial)
}
func BenchmarkTextToNvarchar(b *testing.B) { bench(b, of("nvarchar(50)"), name) }
func BenchmarkTextWithThousandsToDecimal(b *testing.B) {
	bench(b, Spec{Type: "decimal(18,2)", ThousandsMark: ","}, func(i int) cell.Value { return text(fmt.Sprintf("%d,%03d.50", 1+i%9, i%1000)) })
}
func BenchmarkTextDateThroughAFormat(b *testing.B) {
	bench(b, Spec{Type: "date", Formats: []string{"d/M/yyyy"}}, func(i int) cell.Value { return text(fmt.Sprintf("%02d/%02d/2026", 1+i%28, 1+i%12)) })
}
func BenchmarkTextISODate(b *testing.B) {
	bench(b, of("date"), func(i int) cell.Value { return text(fmt.Sprintf("2026-%02d-%02d", 1+i%12, 1+i%28)) })
}
func BenchmarkBoolToBit(b *testing.B) {
	bench(b, of("bit"), func(i int) cell.Value { return []cell.Value{yesCell, noCell}[i%2] })
}
func BenchmarkTextToBit(b *testing.B) {
	bench(b, of("bit"), func(i int) cell.Value { return []cell.Value{text("Yes"), text("No")}[i%2] })
}
func BenchmarkBlank(b *testing.B) { bench(b, of("int"), func(int) cell.Value { return blank }) }

// Null words: a number under a format that always shows a digit is not
// rendered; one that may show none is.
func BenchmarkStoredToDecimalWithNullWords(b *testing.B) {
	bench(b, Spec{Type: "decimal(18,2)", NullWords: []string{"-", "n/a", "tbc"}}, func(i int) cell.Value { v := short(i); v.Format = "#,##0.00"; return v })
}
func BenchmarkTextToNvarcharWithNullWords(b *testing.B) {
	bench(b, Spec{Type: "nvarchar(50)", NullWords: []string{"-", "n/a", "tbc"}}, name)
}
