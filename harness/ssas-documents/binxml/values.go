package binxml

import (
	"fmt"
	"math"
	"strings"

	"ssas-documents/bxml"
)

func integers(s *set) {
	s.group = "Integers, SQL-BIT and XSD-BOOLEAN"
	const sec = "2.3.1"

	type sv struct {
		name string
		n    int64
		note string
	}
	signed := []struct {
		t  bxml.Type
		vs []sv
	}{
		{bxml.SQLTinyInt, []sv{{"0", 0, ""}, {"127", 127, "the largest"}, {"minus-128", -128, "the least: the byte 80"}, {"minus-1", -1, "the byte FF. 2.3.1 has the type signed"}}},
		{bxml.SQLSmallInt, []sv{{"0", 0, ""}, {"32767", 32767, "the largest"}, {"minus-32768", -32768, "the least"}, {"minus-1", -1, ""}, {"258", 258, "the bytes 02 01: the low byte first"}}},
		{bxml.SQLInt, []sv{{"0", 0, ""}, {"2147483647", math.MaxInt32, "the largest"}, {"minus-2147483648", math.MinInt32, "the least"}, {"minus-1", -1, ""}, {"16909060", 0x01020304, "the bytes 04 03 02 01: the low byte first"}}},
		{bxml.SQLBigInt, []sv{{"0", 0, ""}, {"largest", math.MaxInt64, "the largest"}, {"least", math.MinInt64, "the least"}, {"minus-1", -1, ""}, {"2-to-the-53-and-1", 1<<53 + 1, "9007199254740993, which no 64-bit floating point number is"}, {"72623859790382856", 0x0102030405060708, "the bytes 08 07 06 05 04 03 02 01: the low byte first"}}},
	}
	for _, g := range signed {
		for _, v := range g.vs {
			g, v := g, v
			tries := fmt.Sprintf("An %v of %d.", g.t, v.n)
			if v.note != "" {
				tries = fmt.Sprintf("An %v of %d: %s.", g.t, v.n, v.note)
			}
			s.read(v1, lower(g.t)+"-"+v.name, tries, sec, nil, func(w *W) { in(w, func() { w.Int(g.t, v.n) }) })
		}
	}
	type uv struct {
		name string
		n    uint64
		note string
	}
	unsigned := []struct {
		t  bxml.Type
		vs []uv
	}{
		{bxml.XSDByte, []uv{{"0", 0, ""}, {"255", 255, "the largest. 2.3.1 has the type unsigned"}, {"128", 128, "the byte 80"}}},
		{bxml.XSDUnsignedShort, []uv{{"0", 0, ""}, {"65535", 65535, "the largest"}, {"32768", 32768, "the bytes 00 80"}, {"258", 258, "the bytes 02 01: the low byte first"}}},
		{bxml.XSDUnsignedInt, []uv{{"0", 0, ""}, {"4294967295", math.MaxUint32, "the largest"}, {"2147483648", 1 << 31, "the bytes 00 00 00 80"}, {"16909060", 0x01020304, "the bytes 04 03 02 01: the low byte first"}}},
		{bxml.XSDUnsignedLong, []uv{{"0", 0, ""}, {"largest", math.MaxUint64, "the largest"}, {"2-to-the-63", 1 << 63, "one past the largest SQL-BIGINT"}, {"2-to-the-53-and-1", 1<<53 + 1, "which no 64-bit floating point number is"}}},
	}
	for _, g := range unsigned {
		for _, v := range g.vs {
			g, v := g, v
			tries := fmt.Sprintf("An %v of %d.", g.t, v.n)
			if v.note != "" {
				tries = fmt.Sprintf("An %v of %d: %s.", g.t, v.n, v.note)
			}
			s.read(v1, lower(g.t)+"-"+v.name, tries, sec, nil, func(w *W) { in(w, func() { w.Uint(g.t, v.n) }) })
		}
	}

	for _, b := range []byte{0, 1} {
		b := b
		s.read(v1, fmt.Sprintf("sql-bit-%d", b), fmt.Sprintf("An SQL-BIT of %d.", b), "2.3.10", nil, func(w *W) { in(w, func() { w.Uint(bxml.SQLBit, uint64(b)) }) })
	}
	for _, b := range []byte{2, 128, 255} {
		b := b
		s.read(v1, fmt.Sprintf("sql-bit-%d", b), fmt.Sprintf("An SQL-BIT of %d: 2.3.10 says it SHOULD be 0 or 1, and the decoder reads every byte as its number.", b), "2.3.10", nil, func(w *W) { in(w, func() { w.Uint(bxml.SQLBit, uint64(b)) }) })
	}
	s.read(v1, "xsd-boolean-false", "An XSD-BOOLEAN of the byte 0: false.", "2.3.10", nil, func(w *W) { in(w, func() { w.Bool(0) }) })
	s.read(v1, "xsd-boolean-true", "An XSD-BOOLEAN of the byte 1: true.", "2.3.10", nil, func(w *W) { in(w, func() { w.Bool(1) }) })
	for _, b := range []byte{2, 128, 255} {
		b := b
		s.read(v1, fmt.Sprintf("xsd-boolean-%d", b), fmt.Sprintf("An XSD-BOOLEAN of the byte %d: every byte but 0 is true.", b), "2.3.10", nil, func(w *W) { in(w, func() { w.Bool(b) }) })
	}
	s.read(v1, "xsd-boolean-true-then-false", "Two XSD-BOOLEANs side by side, true and false.", "2.3.10", nil, func(w *W) { in(w, func() { w.Bool(1); w.Bool(0) }) })

	s.group = "SQL-MONEY and SQL-SMALLMONEY"
	for _, v := range []sv{{"0", 0, ""}, {"1", 1, "a ten-thousandth"}, {"minus-1", -1, ""}, {"largest", math.MaxInt64, ""}, {"least", math.MinInt64, ""}, {"10000", 10000, "the money 1"}, {"4294967296", 1 << 32, "the bytes 00 00 00 00 01 00 00 00: one 8-byte integer, its low byte first"}, {"2-to-the-53-and-1", 1<<53 + 1, "the stored integer is a string"}} {
		v := v
		tries := fmt.Sprintf("An SQL-MONEY whose stored integer is %d.", v.n)
		if v.note != "" {
			tries = fmt.Sprintf("An SQL-MONEY whose stored integer is %d: %s.", v.n, v.note)
		}
		s.read(v1, "sql-money-"+v.name, tries, "2.3.6", nil, func(w *W) { in(w, func() { w.Int(bxml.SQLMoney, v.n) }) })
	}
	for _, v := range []sv{{"0", 0, ""}, {"103001", 103001, "the money 10.3001"}, {"minus-1", -1, ""}, {"largest", math.MaxInt32, ""}, {"least", math.MinInt32, ""}} {
		v := v
		tries := fmt.Sprintf("An SQL-SMALLMONEY whose stored integer is %d.", v.n)
		if v.note != "" {
			tries = fmt.Sprintf("An SQL-SMALLMONEY whose stored integer is %d: %s.", v.n, v.note)
		}
		s.read(v1, "sql-smallmoney-"+v.name, tries, "2.3.7", nil, func(w *W) { in(w, func() { w.Int(bxml.SQLSmallMoney, v.n) }) })
	}
}

func floats(s *set) {
	s.group = "SQL-REAL and SQL-FLOAT"

	for _, v := range []struct {
		name  string
		bits  uint32
		tries string
	}{
		{"0", 0, "zero"},
		{"minus-0", 0x80000000, "negative zero, which is not zero"},
		{"1-5", 0x3FC00000, "1.5: the bytes 00 00 C0 3F"},
		{"minus-2-5", 0xC0200000, "-2.5"},
		{"tenth", 0x3DCCCCCD, "the 4-byte value nearest to 0.1, which is not the 8-byte value nearest to it"},
		{"largest", 0x7F7FFFFF, "the largest finite value, about 3.4028235e38"},
		{"least-normal", 0x00800000, "the least normal value, about 1.17549435e-38"},
		{"least-subnormal", 0x00000001, "the least value above zero, about 1e-45"},
		{"16777216", 0x4B800000, "16777216, above which not every integer is a value"},
		{"infinity", 0x7F800000, "positive infinity"},
		{"minus-infinity", 0xFF800000, "negative infinity"},
		{"nan", 0x7FC00000, "the quiet NaN 7FC00000"},
		{"nan-signalling", 0x7F800001, "the signalling NaN 7F800001"},
		{"nan-negative", 0xFFC12345, "a NaN with its sign bit set and a payload"},
	} {
		v := v
		s.read(v1, "sql-real-"+v.name, "An SQL-REAL of "+v.tries+".", "2.3.3", nil, func(w *W) { in(w, func() { w.Real(v.bits) }) })
	}
	for _, v := range []struct {
		name  string
		bits  uint64
		tries string
	}{
		{"0", 0, "zero"},
		{"minus-0", 0x8000000000000000, "negative zero, which is not zero"},
		{"1-5", 0x3FF8000000000000, "1.5: the bytes 00 00 00 00 00 00 F8 3F"},
		{"minus-2-5e-3", math.Float64bits(-2.5e-3), "-0.0025"},
		{"tenth", 0x3FB999999999999A, "the value nearest to 0.1"},
		{"tenth-of-4-bytes", 0x3FB99999A0000000, "the 4-byte value nearest to 0.1, held in 8 bytes: 0.10000000149011612, not 0.1"},
		{"largest", 0x7FEFFFFFFFFFFFFF, "the largest finite value, about 1.7976931348623157e308"},
		{"least-normal", 0x0010000000000000, "the least normal value, about 2.2250738585072014e-308"},
		{"least-subnormal", 1, "the least value above zero, about 5e-324"},
		{"2-to-the-53", 0x4340000000000000, "9007199254740992, above which not every integer is a value"},
		{"1e30", math.Float64bits(1e30), "1e30"},
		{"infinity", 0x7FF0000000000000, "positive infinity"},
		{"minus-infinity", 0xFFF0000000000000, "negative infinity"},
		{"nan", 0x7FF8000000000000, "the quiet NaN 7FF8000000000000"},
		{"nan-signalling", 0x7FF0000000000001, "the signalling NaN 7FF0000000000001"},
		{"nan-negative", 0xFFF8000000012345, "a NaN with its sign bit set and a payload"},
	} {
		v := v
		s.read(v1, "sql-float-"+v.name, "An SQL-FLOAT of "+v.tries+".", "2.3.4", nil, func(w *W) { in(w, func() { w.Float(v.bits) }) })
	}
}

func decimals(s *set) {
	s.group = "SQL-DECIMAL, SQL-NUMERIC and XSD-DECIMAL"
	const sec = "2.3.5"
	dec := bxml.Dec

	for _, t := range []bxml.Type{bxml.SQLDecimal, bxml.SQLNumeric, bxml.XSDDecimal} {
		t := t
		for _, size := range []int{4, 8, 12, 16} {
			size := size
			digits := map[int]string{4: "4294967295", 8: "18446744073709551615", 12: "79228162514264337593543950335", 16: "99999999999999999999999999999999999999"}[size]
			what := "the largest integer " + fmt.Sprint(size) + " bytes hold"
			if size == 16 {
				what = "the largest integer of 38 digits, in 16 bytes"
			}
			s.read(v1, fmt.Sprintf("%s-%d-bytes", lower(t), size), fmt.Sprintf("An %v whose length is %d: precision 38, scale 0, %s.", t, size+3, what), sec, nil, func(w *W) {
				in(w, func() { w.Decimal(t, dec(38, 0, false, digits), size) })
			})
		}
		s.read(v1, lower(t)+"-negative", fmt.Sprintf("An %v with the sign byte 0: -123.45, as precision 5, scale 2 and the integer 12345.", t), sec, nil, func(w *W) {
			in(w, func() { w.Decimal(t, dec(5, 2, true, "12345"), 4) })
		})
	}
	s.read(v1, "sql-decimal-zero", "An SQL-DECIMAL of 0: precision 1, scale 0, sign 1.", sec, nil, func(w *W) { in(w, func() { w.Decimal(bxml.SQLDecimal, dec(1, 0, false, "0"), 4) }) })
	s.read(v1, "sql-decimal-negative-zero", "An SQL-DECIMAL whose integer is 0 and whose sign byte is 0: negative is true, as stored.", sec, nil, func(w *W) { in(w, func() { w.Decimal(bxml.SQLDecimal, dec(1, 0, true, "0"), 4) }) })
	s.read(v1, "sql-decimal-scale-equals-precision", "An SQL-DECIMAL of precision 4 and scale 4: 0.1234. The scale may equal the precision.", sec, nil, func(w *W) { in(w, func() { w.Decimal(bxml.SQLDecimal, dec(4, 4, false, "1234"), 4) }) })
	s.read(v1, "sql-decimal-scale-38", "An SQL-DECIMAL of precision 38 and scale 38, negative, in 16 bytes.", sec, nil, func(w *W) {
		in(w, func() { w.Decimal(bxml.SQLDecimal, dec(38, 38, true, "12345678901234567890123456789012345678"), 16) })
	})
	s.read(v1, "sql-decimal-small-integer-in-16-bytes", "An SQL-DECIMAL of 7 in 16 bytes: a writer need not take the smallest size.", sec, nil, func(w *W) { in(w, func() { w.Decimal(bxml.SQLDecimal, dec(1, 0, false, "7"), 16) }) })
	s.read(v1, "sql-decimal-byte-order", "An SQL-DECIMAL in 12 bytes whose integer is 0x0102030405060708090A0B0C: the low byte is stored first.", sec, nil, func(w *W) {
		in(w, func() { w.Decimal(bxml.SQLDecimal, dec(30, 0, false, "311917102708983781990730508"), 12) })
	})
	s.read(v1, "sql-decimal-high-bit-set", "An SQL-DECIMAL in 4 bytes whose integer is 2147483648, the bytes 00 00 00 80: the integer has no sign of its own.", sec, nil, func(w *W) {
		in(w, func() { w.Decimal(bxml.SQLDecimal, dec(10, 0, false, "2147483648"), 4) })
	})
	s.read(v1, "sql-decimal-16-bytes-of-ff", "An SQL-DECIMAL whose 16 bytes are all FF: 2^128 - 1, which has 39 digits, under a precision of 38. The integer is held as stored.", sec, r(rDecimal), func(w *W) {
		in(w, func() { w.Decimal(bxml.SQLDecimal, dec(38, 0, false, "340282366920938463463374607431768211455"), 16) })
	})
	s.read(v1, "sql-decimal-more-digits-than-precision", "An SQL-DECIMAL of precision 3 whose integer, 200030, has six digits. No MUST holds the integer to the precision.", sec, r(rDecimal), func(w *W) {
		in(w, func() { w.Decimal(bxml.SQLDecimal, dec(3, 2, false, "200030"), 4) })
	})
	s.read(v1, "sql-decimal-precision-0", "An SQL-DECIMAL of precision 0 and scale 0, with the integer 0. 2.3.5 sets no least precision.", sec, r(rDecimal), func(w *W) {
		in(w, func() { w.Decimal(bxml.SQLDecimal, dec(0, 0, false, "0"), 4) })
	})

	raw := func(p ...byte) func(w *W) {
		return func(w *W) { in(w, func() { w.Raw(byte(bxml.SQLDecimal)); w.Raw(p...) }) }
	}
	s.refuse(v1, "sql-decimal-length-8", "An SQL-DECIMAL whose length is 8: a 5-byte integer.", sec, "a decimal's length is 8, and 2.3.5 has it 7, 11, 15 or 19", nil, raw(8, 6, 4, 1, 0x5E, 0x0D, 0x03, 0x00, 0x00))
	s.refuse(v1, "sql-decimal-length-3", "An SQL-DECIMAL whose length is 3: precision, scale and sign, and no integer.", sec, "a decimal's length is 3, and 2.3.5 has it 7, 11, 15 or 19", nil, raw(3, 6, 4, 1))
	s.refuse(v1, "sql-decimal-length-0", "An SQL-DECIMAL whose length is 0.", sec, "a decimal's length is 0, and 2.3.5 has it 7, 11, 15 or 19", nil, raw(0))
	s.refuse(v1, "sql-decimal-length-4", "An SQL-DECIMAL whose length is 4, as if it counted the integer alone, and then 7 bytes.", sec, "a decimal's length is 4, and 2.3.5 has it 7, 11, 15 or 19", nil, raw(4, 6, 4, 1, 0x5E, 0x0D, 0x03, 0x00))
	s.refuse(v1, "sql-decimal-length-23", "An SQL-DECIMAL whose length is 23: a 20-byte integer.", sec, "a decimal's length is 23, and 2.3.5 has it 7, 11, 15 or 19", nil, raw(append([]byte{23, 38, 0, 1}, make([]byte, 20)...)...))
	s.refuse(v1, "sql-decimal-sign-2", "An SQL-DECIMAL whose sign byte is 2.", sec, "a decimal's sign byte is 2, and 2.3.5 has it 0 or 1", nil, raw(7, 6, 4, 2, 0x5E, 0x0D, 0x03, 0x00))
	s.refuse(v1, "sql-decimal-sign-255", "An SQL-DECIMAL whose sign byte is 255.", sec, "a decimal's sign byte is 255, and 2.3.5 has it 0 or 1", nil, raw(7, 6, 4, 255, 0x5E, 0x0D, 0x03, 0x00))
	s.refuse(v1, "sql-decimal-scale-over-precision", "An SQL-DECIMAL of precision 4 and scale 5.", sec, "a decimal's scale is 5 and its precision 4, and 2.3.5 has the scale no more than the precision", nil, raw(7, 4, 5, 1, 0x5E, 0x0D, 0x03, 0x00))
	s.refuse(v1, "sql-decimal-precision-39", "An SQL-DECIMAL of precision 39.", sec, "a decimal's precision is 39, and 2.3.5 has it at most 38", r(rDecimal), raw(7, 39, 0, 1, 0x5E, 0x0D, 0x03, 0x00))
	s.refuse(v1, "sql-numeric-length-9", "An SQL-NUMERIC whose length is 9.", sec, "a decimal's length is 9, and 2.3.5 has it 7, 11, 15 or 19", nil, func(w *W) {
		in(w, func() { w.Raw(byte(bxml.SQLNumeric), 9, 6, 4, 1, 1, 2, 3, 4, 5, 6) })
	})
	s.refuse(v1, "xsd-decimal-sign-2", "An XSD-DECIMAL whose sign byte is 2.", sec, "a decimal's sign byte is 2, and 2.3.5 has it 0 or 1", nil, func(w *W) {
		in(w, func() { w.Raw(byte(bxml.XSDDecimal), 7, 6, 4, 2, 0x5E, 0x0D, 0x03, 0x00) })
	})
}

func texts(s *set) {
	s.group = "Unicode text: SQL-NVARCHAR, SQL-NCHAR and SQL-NTEXT"
	const sec = "2.3.8"
	three := []bxml.Type{bxml.SQLNVarChar, bxml.SQLNChar, bxml.SQLNText}

	for _, t := range three {
		t := t
		s.read(v1, lower(t)+"-empty", "An "+t.String()+" of no characters: a value, with the empty string.", sec, nil, func(w *W) { in(w, func() { w.String(t, "") }) })
		s.read(v1, lower(t)+"-ascii", "An "+t.String()+" of \"a b\".", sec, nil, func(w *W) { in(w, func() { w.String(t, "a b") }) })
		s.read(v1, lower(t)+"-past-u-ffff", "An "+t.String()+" of \"a\", U+1F600 and \"b\": its length is 4, since the middle character is two 16-bit units.", sec, r(rCodeUnits), func(w *W) { in(w, func() { w.String(t, "a\U0001F600b") }) })
		s.read(v1, lower(t)+"-128-characters", "An "+t.String()+" of 128 characters: its length takes two bytes.", "2.3.8, 2.3.2", nil, func(w *W) {
			in(w, func() { w.String(t, strings.Repeat("0123456789abcdef", 8)) })
		})
		s.refuse(v1, lower(t)+"-lone-high-surrogate", "An "+t.String()+" of \"a\", the high surrogate D83D and \"b\".", sec, "the text is not well-formed UTF-16: D83D without its pair. The decoder checks text (2.3.8)", nil, func(w *W) {
			in(w, func() { w.Raw(byte(t)); w.TextUnits('a', 0xD83D, 'b') })
		})
		s.refuse(v1, lower(t)+"-ends-inside-text", "An "+t.String()+" whose length is 3, and a document that ends after 5 bytes of it.", sec, "the document ends inside a text of 3 characters (2.3.8)", nil, func(w *W) {
			w.Element(w.QName("", "", "v"))
			w.Raw(byte(t), 3, 'a', 0, 'b', 0, 'c')
		})
	}
	s.read(v1, "sql-nvarchar-not-ascii", "An SQL-NVARCHAR of U+00E9, U+0416, U+4E2D and U+FFFD, each one 16-bit unit, low byte first.", sec, nil, func(w *W) { in(w, func() { w.String(nv, "\u00e9\u0416\u4e2d\ufffd") }) })
	s.read(v1, "sql-nvarchar-first-and-last-past-u-ffff", "An SQL-NVARCHAR of U+10000 and U+10FFFF: the pairs D800 DC00 and DBFF DFFF.", sec, r(rCodeUnits), func(w *W) { in(w, func() { w.String(nv, "\U00010000\U0010FFFF") }) })
	s.read(v1, "sql-nvarchar-around-the-surrogates", "An SQL-NVARCHAR of U+D7FF and U+E000, the characters on either side of the surrogates.", sec, nil, func(w *W) { in(w, func() { w.String(nv, "\ud7ff\ue000") }) })
	s.read(v1, "sql-nvarchar-u-0000", "An SQL-NVARCHAR of \"a\", U+0000 and \"b\": well-formed UTF-16, though no character of XML.", sec, r(rAnyCharacter), func(w *W) { in(w, func() { w.String(nv, "a\x00b") }) })
	s.read(v1, "sql-nvarchar-u-ffff", "An SQL-NVARCHAR of U+FFFE and U+FFFF: well-formed UTF-16, though no characters of XML.", sec, r(rAnyCharacter), func(w *W) { in(w, func() { w.String(nv, "\ufffe\uffff") }) })
	s.read(v1, "sql-nvarchar-starts-with-u-feff", "An SQL-NVARCHAR of U+FEFF and \"a\": the first character is text, not a byte order mark to drop.", sec, r(rAnyCharacter), func(w *W) { in(w, func() { w.String(nv, "\ufeffa") }) })
	s.read(v1, "sql-nvarchar-control-characters", "An SQL-NVARCHAR of U+0001, tab, line feed, carriage return and U+001F.", sec, r(rAnyCharacter), func(w *W) { in(w, func() { w.String(nv, "\x01\t\n\r\x1f") }) })
	s.read(v1, "sql-nvarchar-of-markup", "An SQL-NVARCHAR of \"<a b=\"c\">&amp;</a>\": text, and nothing more.", sec, nil, func(w *W) { in(w, func() { w.String(nv, "<a b=\"c\">&amp;</a>") }) })
	s.read(v1, "sql-nvarchar-quote-and-backslash", "An SQL-NVARCHAR of a quotation mark, a backslash and a solidus.", sec, nil, func(w *W) { in(w, func() { w.String(nv, "\"\\/") }) })
	s.read(v1, "sql-nvarchar-of-token-bytes", "An SQL-NVARCHAR of U+F7F8 and U+F0F5: its bytes are F8 F7 F5 F0, which are tokens elsewhere.", sec, nil, func(w *W) { in(w, func() { w.String(nv, "\uf7f8\uf0f5") }) })
	s.read(v1, "sql-nvarchar-16384-characters", "An SQL-NVARCHAR of 16,384 characters: its length takes three bytes.", "2.3.8, 2.3.2", nil, func(w *W) {
		in(w, func() { w.String(nv, strings.Repeat("0123456789abcdef", 1024)) })
	})
	s.read(v1, "sql-nchar-16384-characters", "An SQL-NCHAR of 16,384 characters: its length takes three bytes.", "2.3.8, 2.3.2", nil, func(w *W) {
		in(w, func() { w.String(bxml.SQLNChar, strings.Repeat("0123456789abcdef", 1024)) })
	})
	s.read(v1, "sql-nvarchar-127-characters", "An SQL-NVARCHAR of 127 characters: the longest whose length is one byte.", "2.3.8, 2.3.2", nil, func(w *W) {
		in(w, func() { w.String(nv, strings.Repeat("x", 127)) })
	})
	s.read(v1, "sql-nvarchar-128-characters-past-u-ffff", "An SQL-NVARCHAR of 64 characters past U+FFFF: 128 units, 256 bytes.", "2.3.8, 2.3.2", r(rCodeUnits), func(w *W) {
		in(w, func() { w.String(nv, strings.Repeat("\U0001F600", 64)) })
	})

	bad := func(name, tries, reason string, units ...uint16) {
		s.refuse(v1, "sql-nvarchar-"+name, "An SQL-NVARCHAR of "+tries+".", sec, "the text is not well-formed UTF-16: "+reason+". The decoder checks text (2.3.8)", nil, func(w *W) {
			in(w, func() { w.Raw(byte(nv)); w.TextUnits(units...) })
		})
	}
	bad("lone-low-surrogate", "\"a\", the low surrogate DE00 and \"b\"", "DE00 without its pair", 'a', 0xDE00, 'b')
	bad("ends-in-high-surrogate", "\"a\" and the high surrogate D83D, at the text's end", "D83D without its pair", 'a', 0xD83D)
	bad("starts-with-low-surrogate", "the low surrogate DC00 and \"a\"", "DC00 without its pair", 0xDC00, 'a')
	bad("surrogates-the-wrong-way-about", "DE00 and then D83D: a pair with the low surrogate first", "DE00 without its pair", 0xDE00, 0xD83D)
	bad("two-high-surrogates", "D83D, D83D and DE00: a high surrogate before a whole pair", "D83D without its pair", 0xD83D, 0xD83D, 0xDE00)
	bad("high-surrogate-alone", "the one unit D800", "D800 without its pair", 0xD800)
	bad("low-surrogate-alone", "the one unit DFFF", "DFFF without its pair", 0xDFFF)
	s.refuse(v1, "sql-nvarchar-pair-split-between-values", "Two SQL-NVARCHARs side by side: the first ends in the high surrogate D83D and the second begins with the low one DE00.", sec, "the first text is not well-formed UTF-16: D83D without its pair. Each textdata is checked (2.3.8)", nil, func(w *W) {
		in(w, func() {
			w.Raw(byte(nv))
			w.TextUnits('a', 0xD83D)
			w.Raw(byte(nv))
			w.TextUnits(0xDE00, 'b')
		})
	})
	s.refuse(v1, "sql-nvarchar-length-in-bytes", "An SQL-NVARCHAR of \"ab\" whose length is written as 4, its bytes, and not 2, its characters: the text then takes the ENDELEMENT-TOKEN and the document ends inside it.", sec, "the document ends inside a text of 4 characters: the length counts characters (2.3.8)", nil, func(w *W) {
		in(w, func() { w.Raw(byte(nv), 4, 'a', 0, 'b', 0) })
	})
	s.refuse(v1, "sql-nvarchar-ends-after-token", "The document ends after the token of an SQL-NVARCHAR.", sec, "the document ends before the text's length (2.3.8)", nil, func(w *W) {
		w.Element(w.QName("", "", "v"))
		w.Raw(byte(nv))
	})

	s.group = "Code page text: SQL-CHAR, SQL-VARCHAR and SQL-TEXT"
	const cp = "2.3.9"
	codes := []bxml.Type{bxml.SQLChar, bxml.SQLVarChar, bxml.SQLText}
	for _, t := range codes {
		t := t
		s.read(v1, lower(t)+"-empty", "An "+t.String()+" whose length is 4: a code page, 1252, and no bytes.", cp, nil, func(w *W) { in(w, func() { w.CodePage(t, 1252, nil) }) })
		s.read(v1, lower(t)+"-1252", "An "+t.String()+" in code page 1252 of the bytes 63 61 66 E9: the bytes are held as stored, not decoded.", cp, nil, func(w *W) { in(w, func() { w.CodePage(t, 1252, []byte{0x63, 0x61, 0x66, 0xE9}) }) })
		s.read(v1, lower(t)+"-200-bytes", "An "+t.String()+" of 200 bytes: its length, 204, takes two bytes.", "2.3.9, 2.3.2", nil, func(w *W) {
			p := make([]byte, 200)
			for i := range p {
				p[i] = byte(255 - i)
			}
			in(w, func() { w.CodePage(t, 437, p) })
		})
		for _, n := range []byte{0, 3} {
			n := n
			s.refuse(v1, fmt.Sprintf("%s-length-%d", lower(t), n), fmt.Sprintf("An %v whose length is %d, and then 4 bytes of code page.", t, n), cp, fmt.Sprintf("the length of a code page text is %d, and 2.3.9 has it count the 4 bytes of the code page", n), nil, func(w *W) {
				in(w, func() { w.Raw(byte(t), n, 0xE4, 0x04, 0, 0) })
			})
		}
		s.refuse(v1, lower(t)+"-ends-inside-bytes", "An "+t.String()+" whose length is 6, and a document that ends after the code page and one byte.", cp, "the document ends inside a code page text (2.3.9)", nil, func(w *W) {
			w.Element(w.QName("", "", "v"))
			w.Raw(byte(t), 6, 0xE4, 0x04, 0, 0, 'a')
		})
	}
	s.read(v1, "sql-varchar-code-page-1200", "An SQL-VARCHAR in code page 1200, UTF-16LE, of the bytes 61 00 62 00: still held as bytes.", cp, nil, func(w *W) { in(w, func() { w.CodePage(bxml.SQLVarChar, 1200, []byte{'a', 0, 'b', 0}) }) })
	s.read(v1, "sql-varchar-code-page-1200-odd", "An SQL-VARCHAR in code page 1200 of three bytes, which are no UTF-16 text: the bytes are not decoded, so not checked.", cp, nil, func(w *W) { in(w, func() { w.CodePage(bxml.SQLVarChar, 1200, []byte{'a', 0, 'b'}) }) })
	s.read(v1, "sql-varchar-code-page-1200-lone-surrogate", "An SQL-VARCHAR in code page 1200 whose bytes are the lone surrogate D83D: not a textdata, and not checked.", cp, nil, func(w *W) { in(w, func() { w.CodePage(bxml.SQLVarChar, 1200, []byte{0x3D, 0xD8}) }) })
	s.read(v1, "sql-varchar-code-page-65001", "An SQL-VARCHAR in code page 65001, UTF-8, of the bytes C3 A9.", cp, nil, func(w *W) { in(w, func() { w.CodePage(bxml.SQLVarChar, 65001, []byte{0xC3, 0xA9}) }) })
	s.read(v1, "sql-varchar-code-page-0", "An SQL-VARCHAR whose code page is 0.", cp, nil, func(w *W) { in(w, func() { w.CodePage(bxml.SQLVarChar, 0, []byte{'a'}) }) })
	s.read(v1, "sql-varchar-code-page-largest", "An SQL-VARCHAR whose code page is 4294967295: the number is unsigned, and the bytes are held whatever it is.", cp, nil, func(w *W) { in(w, func() { w.CodePage(bxml.SQLVarChar, math.MaxUint32, []byte{'a'}) }) })
	s.read(v1, "sql-char-code-page-byte-order", "An SQL-CHAR whose code page is written 04 03 02 01: 16909060, the low byte first.", cp, nil, func(w *W) { in(w, func() { w.CodePage(bxml.SQLChar, 0x01020304, []byte{'a'}) }) })
	s.read(v1, "sql-text-bytes-of-every-value", "An SQL-TEXT whose bytes are every value from 00 to FF.", cp, nil, func(w *W) {
		p := make([]byte, 256)
		for i := range p {
			p[i] = byte(i)
		}
		in(w, func() { w.CodePage(bxml.SQLText, 28591, p) })
	})
	s.refuse(v1, "sql-varchar-ends-inside-code-page", "An SQL-VARCHAR whose length is 4, and a document that ends after 2 bytes of the code page.", cp, "the document ends inside a code page (2.3.9)", nil, func(w *W) {
		w.Element(w.QName("", "", "v"))
		w.Raw(byte(bxml.SQLVarChar), 4, 0xE4, 0x04)
	})
	s.refuse(v1, "sql-varchar-length-without-code-page", "An SQL-VARCHAR of the byte 61 whose length is written as 1, the bytes after the code page, and not 5: the length is under 4.", cp, "the length of a code page text is 1, and 2.3.9 has it count the 4 bytes of the code page", nil, func(w *W) {
		in(w, func() { w.Raw(byte(bxml.SQLVarChar), 1, 0xE4, 0x04, 0, 0, 'a') })
	})
}

func binaries(s *set) {
	s.group = "Binary data and SQL-UUID"

	every := make([]byte, 256)
	for i := range every {
		every[i] = byte(i)
	}
	for _, t := range []bxml.Type{bxml.SQLVarBinary, bxml.SQLBinary, bxml.SQLImage, bxml.SQLUDT, bxml.XSDBinHex, bxml.XSDBase64} {
		t := t
		sec := "2.3.18"
		switch t {
		case bxml.XSDBinHex:
			sec = "2.3.17, 2.3.18"
		case bxml.XSDBase64:
			sec = "2.3.16, 2.3.18"
		}
		s.read(v1, lower(t)+"-empty", "An "+t.String()+" of no bytes.", sec, nil, func(w *W) { in(w, func() { w.Binary(t, nil) }) })
		s.read(v1, lower(t)+"-one-byte", "An "+t.String()+" of the one byte 00.", sec, nil, func(w *W) { in(w, func() { w.Binary(t, []byte{0}) }) })
		s.read(v1, lower(t)+"-bytes-of-every-value", "An "+t.String()+" of 256 bytes, every value from 00 to FF: its length takes two bytes, and the bytes are held as bytes, the tokens among them too.", sec+", 2.3.2", nil, func(w *W) { in(w, func() { w.Binary(t, every) }) })
		s.refuse(v1, lower(t)+"-ends-inside-bytes", "An "+t.String()+" whose length is 4, and a document that ends after 3 bytes of it.", sec, "the document ends inside binary data of 4 bytes (2.3.18)", nil, func(w *W) {
			w.Element(w.QName("", "", "v"))
			w.Raw(byte(t), 4, 1, 2, 3)
		})
	}
	s.read(v1, "xsd-base64-of-base64-text", "An XSD-BASE64 whose bytes are the ASCII of \"QqzvAA==\": the value is the binary data, so these eight bytes, and nothing is decoded from Base64.", "2.3.16", nil, func(w *W) { in(w, func() { w.Binary(bxml.XSDBase64, []byte("QqzvAA==")) }) })
	s.read(v1, "xsd-binhex-of-hex-text", "An XSD-BINHEX whose bytes are the ASCII of \"42ACEF\": the value is these six bytes, and nothing is decoded from BinHex.", "2.3.17", nil, func(w *W) { in(w, func() { w.Binary(bxml.XSDBinHex, []byte("42ACEF")) }) })
	s.read(v1, "sql-varbinary-16384-bytes", "An SQL-VARBINARY of 16,384 bytes: its length takes three bytes.", "2.3.18, 2.3.2", nil, func(w *W) {
		p := make([]byte, 16384)
		for i := range p {
			p[i] = byte(i * 7)
		}
		in(w, func() { w.Binary(bxml.SQLVarBinary, p) })
	})
	s.read(v1, "sql-binary-127-bytes", "An SQL-BINARY of 127 bytes: the longest whose length is one byte.", "2.3.18, 2.3.2", nil, func(w *W) {
		in(w, func() { w.Binary(bxml.SQLBinary, every[:127]) })
	})

	s.read(v1, "sql-uuid", "An SQL-UUID of the bytes 00 to 0F: held in the order stored, with no field turned about.", "2.3.15", nil, func(w *W) {
		in(w, func() { w.UUID([16]byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}) })
	})
	s.read(v1, "sql-uuid-zero", "An SQL-UUID of sixteen bytes of zero.", "2.3.15", nil, func(w *W) { in(w, func() { w.UUID([16]byte{}) }) })
	s.read(v1, "sql-uuid-of-ff", "An SQL-UUID of sixteen bytes of FF.", "2.3.15", nil, func(w *W) {
		var p [16]byte
		for i := range p {
			p[i] = 0xFF
		}
		in(w, func() { w.UUID(p) })
	})
	s.read(v1, "sql-uuid-of-token-bytes", "An SQL-UUID whose bytes are tokens elsewhere: F7 sixteen times, then the element's own ENDELEMENT-TOKEN.", "2.3.15", nil, func(w *W) {
		var p [16]byte
		for i := range p {
			p[i] = 0xF7
		}
		in(w, func() { w.UUID(p) })
	})
}

func oldDates(s *set) {
	s.group = "SQL-DATETIME and SQL-SMALLDATETIME"
	const sec = "2.3.14"
	dt := func(name, tries string, raised []string, d bxml.DateTime) {
		s.read(v1, "sql-datetime-"+name, "An SQL-DATETIME "+tries+".", sec, raised, func(w *W) { in(w, func() { w.DateTime(d) }) })
	}
	dt("zero", "of day 0 and 0 ticks: 1900-1-1 at midnight", nil, bxml.DateTime{})
	dt("sample", "of day 45000 and 12,960,000 ticks: noon", nil, bxml.DateTime{DayTicks: 45000, TimeTicks: 12960000})
	dt("negative-days", "of day -53690, which is 1753-1-1: DateTicks is signed", nil, bxml.DateTime{DayTicks: -53690})
	dt("minus-1-day", "of day -1: the bytes FF FF FF FF", nil, bxml.DateTime{DayTicks: -1, TimeTicks: 1})
	dt("least-days", "of day -2147483648: 2.3.14 sets DateTicks no range but its 4 bytes", nil, bxml.DateTime{DayTicks: math.MinInt32})
	dt("largest-days", "of day 2147483647", nil, bxml.DateTime{DayTicks: math.MaxInt32})
	dt("1079999-ticks", "of 1,079,999 ticks, one under the example of 2.3.14: the ticks are held as stored", nil, bxml.DateTime{TimeTicks: 1079999})
	dt("1-tick", "of 1 tick: a 300th of a second, which is no whole number of milliseconds", nil, bxml.DateTime{TimeTicks: 1})
	dt("last-tick-of-the-day", "of 25,919,999 ticks: one 300th of a second before midnight", nil, bxml.DateTime{DayTicks: 1, TimeTicks: 25919999})
	dt("25920000-ticks", "of 25,920,000 ticks: a whole day, which is what 23:59:59.999 gives by the formula's rounding", r(rTicks), bxml.DateTime{DayTicks: 1, TimeTicks: 25920000})
	dt("byte-order", "whose bytes are 04 03 02 01 08 07 06 00: day 16909060, then 460552 ticks, each low byte first and the days before the ticks", nil, bxml.DateTime{DayTicks: 0x01020304, TimeTicks: 0x00060708})
	s.refuse(v1, "sql-datetime-25920001-ticks", "An SQL-DATETIME of 25,920,001 ticks: one more than any time within the bounds of 2.3.14 gives.", sec, "TimeTicks is 25920001, and no Hours, Minutes, Seconds and Milliseconds within the bounds of 2.3.14 give more than 25920000", r(rTicks), func(w *W) {
		in(w, func() { w.DateTime(bxml.DateTime{TimeTicks: 25920001}) })
	})
	s.refuse(v1, "sql-datetime-largest-ticks", "An SQL-DATETIME whose TimeTicks are FF FF FF FF.", sec, "TimeTicks is 4294967295, and no Hours, Minutes, Seconds and Milliseconds within the bounds of 2.3.14 give more than 25920000", r(rTicks), func(w *W) {
		in(w, func() { w.DateTime(bxml.DateTime{TimeTicks: math.MaxUint32}) })
	})

	sd := func(name, tries string, d bxml.SmallDateTime) {
		s.read(v1, "sql-smalldatetime-"+name, "An SQL-SMALLDATETIME "+tries+".", sec, nil, func(w *W) { in(w, func() { w.SmallDateTime(d) }) })
	}
	sd("zero", "of day 0 and minute 0", bxml.SmallDateTime{})
	sd("sample", "of day 45000 and minute 60", bxml.SmallDateTime{DayTicks: 45000, TimeTicks: 60})
	sd("largest-days", "of day 65535: SmallDateTicks is unsigned", bxml.SmallDateTime{DayTicks: 65535, TimeTicks: 0})
	sd("32768-days", "of day 32768: the bytes 00 80", bxml.SmallDateTime{DayTicks: 32768, TimeTicks: 1})
	sd("last-minute", "of minute 1439: 23:59", bxml.SmallDateTime{DayTicks: 1, TimeTicks: 1439})
	sd("byte-order", "whose bytes are 02 01 04 03: day 258, then minute 772", bxml.SmallDateTime{DayTicks: 258, TimeTicks: 772})
	s.refuse(v1, "sql-smalldatetime-1440-minutes", "An SQL-SMALLDATETIME of minute 1440: 24:00.", sec, "SmallTimeTicks is 1440, and Hours to 23 and Minutes to 59 give 1439 at most (2.3.14)", r(rTicks), func(w *W) {
		in(w, func() { w.SmallDateTime(bxml.SmallDateTime{TimeTicks: 1440}) })
	})
	s.refuse(v1, "sql-smalldatetime-largest-minutes", "An SQL-SMALLDATETIME whose SmallTimeTicks are FF FF.", sec, "SmallTimeTicks is 65535, and Hours to 23 and Minutes to 59 give 1439 at most (2.3.14)", r(rTicks), func(w *W) {
		in(w, func() { w.SmallDateTime(bxml.SmallDateTime{TimeTicks: 65535}) })
	})

	s.group = "XSD-DATE, XSD-DATETIME and XSD-TIME"
	le8 := func(n int64) []byte {
		p := make([]byte, 8)
		for i := range p {
			p[i] = byte(uint64(n) >> (8 * i))
		}
		return p
	}
	date := func(name, tries string, raised []string, d bxml.DateParts) {
		s.read(v1, "xsd-date-"+name, "An XSD-DATE "+tries+".", "2.3.11", raised, func(w *W) { in(w, func() { w.Date(d) }) })
	}
	date("no-zone", "of 2003-11-9 with a TimeZoneAdj of 0", nil, bxml.DateParts{Year: 2003, Month: 11, Day: 9})
	date("first", "of the year -9999, month 1, day 1 and a TimeZoneAdj of -840: the stored integer is 1, the least", nil, bxml.DateParts{Year: -9999, Month: 1, Day: 1, TimeZoneAdj: -840})
	date("last", "of 9999-12-31 with a TimeZoneAdj of +840", nil, bxml.DateParts{Year: 9999, Month: 12, Day: 31, TimeZoneAdj: 840})
	date("year-0", "of the year 0, month 1, day 1", nil, bxml.DateParts{Year: 0, Month: 1, Day: 1})
	date("year-minus-1", "of the year -1, month 12, day 31", nil, bxml.DateParts{Year: -1, Month: 12, Day: 31})
	date("year-1", "of 0001-1-1", nil, bxml.DateParts{Year: 1, Month: 1, Day: 1})
	date("zone-plus-14-hours", "of 2003-11-9 with the time zone +14:00: a TimeZoneAdj of -840", nil, bxml.DateParts{Year: 2003, Month: 11, Day: 9, TimeZoneAdj: -840})
	date("zone-minus-14-hours", "of 2003-11-9 with the time zone -14:00: a TimeZoneAdj of +840", nil, bxml.DateParts{Year: 2003, Month: 11, Day: 9, TimeZoneAdj: 840})
	date("zone-1-minute", "of 2003-11-9 with a TimeZoneAdj of +1", nil, bxml.DateParts{Year: 2003, Month: 11, Day: 9, TimeZoneAdj: 1})
	date("zone-minus-1-minute", "of 2003-11-9 with a TimeZoneAdj of -1", nil, bxml.DateParts{Year: 2003, Month: 11, Day: 9, TimeZoneAdj: -1})
	date("31-february", "of 2003-2-31: a day its month does not have. 2.3.11 lets a parser report it, and the decoder does", nil, bxml.DateParts{Year: 2003, Month: 2, Day: 31})
	date("31-april", "of 2004-4-31", nil, bxml.DateParts{Year: 2004, Month: 4, Day: 31})
	date("29-february-of-1900", "of 1900-2-29, in a year that is no leap year", nil, bxml.DateParts{Year: 1900, Month: 2, Day: 29})
	date("month-12-day-1", "of 2003-12-1", nil, bxml.DateParts{Year: 2003, Month: 12, Day: 1})
	date("month-1-day-31", "of 2003-1-31", nil, bxml.DateParts{Year: 2003, Month: 1, Day: 31})
	date("timezoneadj-899", "whose zone digit is 1739, the most the formula's 29 hours hold: taken apart by plain division it is 2003-11-9 with a TimeZoneAdj of +899. (The formula gives the same integer for 2003-11-10 with -841.)", r(rDateZone), bxml.DateParts{Year: 2003, Month: 11, Day: 9, TimeZoneAdj: 899})
	date("timezoneadj-841", "of 2003-11-9 with a TimeZoneAdj of +841, one minute past 14 hours, which 2.3.11's Hour to 23 allows", r(rDateZone), bxml.DateParts{Year: 2003, Month: 11, Day: 9, TimeZoneAdj: 841})

	badDate := func(name, tries, reason string, raised []string, n int64) {
		s.refuse(v1, "xsd-date-"+name, "An XSD-DATE "+tries+".", "2.3.11", reason, raised, func(w *W) {
			in(w, func() { w.Raw(byte(bxml.XSDDate)); w.Raw(le8(n)...) })
		})
	}
	good := bxml.XSDDateValue(bxml.DateParts{Year: 2003, Month: 11, Day: 9})
	badDate("low-bits-0", "whose lower two bits are 0", "the lower two bits of an XSD-DATE are 0, and 2.3.11 has them 1", nil, good-1)
	badDate("low-bits-2", "whose lower two bits are 2, as an XSD-DATETIME's are", "the lower two bits of an XSD-DATE are 2, and 2.3.11 has them 1", nil, good+1)
	badDate("low-bits-3", "whose lower two bits are 3", "the lower two bits of an XSD-DATE are 3, and 2.3.11 has them 1", nil, good+2)
	badDate("year-10000", "of the year 10000, month 1, day 1", "the year of an XSD-DATE is 10000, and 2.3.11 has it at most 9999", nil, bxml.XSDDateValue(bxml.DateParts{Year: 10000, Month: 1, Day: 1}))
	badDate("year-minus-10000", "of the year -10000, month 12, day 31: a negative stored integer", "the year of an XSD-DATE is -10000, and 2.3.11 has it at least -9999", nil, bxml.XSDDateValue(bxml.DateParts{Year: -10000, Month: 12, Day: 31}))
	badDate("largest-integer", "whose stored integer is 7FFFFFFFFFFFFFFD, the largest with lower bits of 1", "the year of an XSD-DATE is far past 9999 (2.3.11)", nil, math.MaxInt64-2)
	badDate("zero", "whose 8 bytes are zero", "the lower two bits of an XSD-DATE are 0, and 2.3.11 has them 1", nil, 0)
	s.refuse(v1, "xsd-date-ends-inside", "The document ends after 7 bytes of an XSD-DATE.", "2.3.11", "the document ends inside an XSD-DATE (2.3.11)", nil, func(w *W) {
		w.Element(w.QName("", "", "v"))
		w.Raw(byte(bxml.XSDDate))
		w.Raw(le8(good)[:7]...)
	})

	dtx := func(name, tries string, d bxml.DateTimeParts) {
		s.read(v1, "xsd-datetime-"+name, "An XSD-DATETIME "+tries+".", "2.3.12", nil, func(w *W) { in(w, func() { w.DateTimeX(d) }) })
	}
	dtx("sample", "of 2003-11-9 at 23:59:58.999", bxml.DateTimeParts{Year: 2003, Month: 11, Day: 9, Hour: 23, Minutes: 59, Seconds: 58, Milliseconds: 999})
	dtx("first", "of the year -9999, month 1, day 1 at 00:00:00.000: the stored integer is 2, the least", bxml.DateTimeParts{Year: -9999, Month: 1, Day: 1})
	dtx("last", "of 9999-12-31 at 23:59:59.999", bxml.DateTimeParts{Year: 9999, Month: 12, Day: 31, Hour: 23, Minutes: 59, Seconds: 59, Milliseconds: 999})
	dtx("year-0", "of the year 0, month 1, day 1 at midnight", bxml.DateTimeParts{Year: 0, Month: 1, Day: 1})
	dtx("year-minus-1", "of the year -1, month 12, day 31 at 12:30:00.500", bxml.DateTimeParts{Year: -1, Month: 12, Day: 31, Hour: 12, Minutes: 30, Milliseconds: 500})
	dtx("1-millisecond", "of 2000-1-1 at 00:00:00.001", bxml.DateTimeParts{Year: 2000, Month: 1, Day: 1, Milliseconds: 1})
	dtx("1-second", "of 2000-1-1 at 00:00:01.000", bxml.DateTimeParts{Year: 2000, Month: 1, Day: 1, Seconds: 1})
	dtx("1-minute", "of 2000-1-1 at 00:01:00.000", bxml.DateTimeParts{Year: 2000, Month: 1, Day: 1, Minutes: 1})
	dtx("1-hour", "of 2000-1-1 at 01:00:00.000", bxml.DateTimeParts{Year: 2000, Month: 1, Day: 1, Hour: 1})
	dtx("31-february", "of 2003-2-31 at noon: a day its month does not have. 2.3.12 lets a parser report it, and the decoder does", bxml.DateTimeParts{Year: 2003, Month: 2, Day: 31, Hour: 12})
	dtx("31-june", "of 2004-6-31 at midnight", bxml.DateTimeParts{Year: 2004, Month: 6, Day: 31})
	dtx("month-12-day-1", "of 2003-12-1 at midnight", bxml.DateTimeParts{Year: 2003, Month: 12, Day: 1})

	badDT := func(name, tries, reason string, raised []string, n int64) {
		s.refuse(v1, "xsd-datetime-"+name, "An XSD-DATETIME "+tries+".", "2.3.12", reason, raised, func(w *W) {
			in(w, func() { w.Raw(byte(bxml.XSDDateTime)); w.Raw(le8(n)...) })
		})
	}
	goodDT := bxml.XSDDateTimeValue(bxml.DateTimeParts{Year: 2003, Month: 11, Day: 9, Hour: 1})
	badDT("low-bits-0", "whose lower two bits are 0, as an XSD-TIME's are", "the lower two bits of an XSD-DATETIME are 0, and 2.3.12 has them 2", nil, goodDT-2)
	badDT("low-bits-1", "whose lower two bits are 1, as an XSD-DATE's are", "the lower two bits of an XSD-DATETIME are 1, and 2.3.12 has them 2", nil, goodDT-1)
	badDT("low-bits-3", "whose lower two bits are 3", "the lower two bits of an XSD-DATETIME are 3, and 2.3.12 has them 2", nil, goodDT+1)
	badDT("year-10000", "of the year 10000, month 1, day 1 at midnight", "the year of an XSD-DATETIME is 10000, and 2.3.12 supports the years -9999 to 9999", r(rDateTimeYear), bxml.XSDDateTimeValue(bxml.DateTimeParts{Year: 10000, Month: 1, Day: 1}))
	badDT("year-minus-10000", "of the year -10000, month 12, day 31 at 23:59:59.999: the stored integer is -2", "the year of an XSD-DATETIME is -10000: 2.3.12 has the year -9999 the 0th", nil, -2)
	s.refuse(v1, "xsd-datetime-ends-inside", "The document ends after 7 bytes of an XSD-DATETIME.", "2.3.12", "the document ends inside an XSD-DATETIME (2.3.12)", nil, func(w *W) {
		w.Element(w.QName("", "", "v"))
		w.Raw(byte(bxml.XSDDateTime))
		w.Raw(le8(goodDT)[:7]...)
	})

	tm := func(name, tries string, d bxml.TimeParts) {
		s.read(v1, "xsd-time-"+name, "An XSD-TIME "+tries+".", "2.3.13", map[bool][]string{true: r(rTimeOrder)}[d != bxml.TimeParts{}], func(w *W) { in(w, func() { w.Time(d) }) })
	}
	tm("midnight", "of 00:00:00.000: 8 bytes of zero", bxml.TimeParts{})
	tm("sample", "of 23:59:58.999", bxml.TimeParts{Hour: 23, Minutes: 59, Seconds: 58, Milliseconds: 999})
	tm("last", "of 23:59:59.999, the last", bxml.TimeParts{Hour: 23, Minutes: 59, Seconds: 59, Milliseconds: 999})
	tm("1-millisecond", "of 00:00:00.001: the stored integer is 4", bxml.TimeParts{Milliseconds: 1})
	tm("1-second", "of 00:00:01.000", bxml.TimeParts{Seconds: 1})
	tm("1-minute", "of 00:01:00.000", bxml.TimeParts{Minutes: 1})
	tm("1-hour", "of 01:00:00.000", bxml.TimeParts{Hour: 1})
	tm("noon", "of 12:00:00.000", bxml.TimeParts{Hour: 12})
	badT := func(name, tries, reason string, n int64) {
		s.refuse(v1, "xsd-time-"+name, "An XSD-TIME "+tries+".", "2.3.13", reason, nil, func(w *W) {
			in(w, func() { w.Raw(byte(bxml.XSDTime)); w.Raw(le8(n)...) })
		})
	}
	noon := bxml.XSDTimeValue(bxml.TimeParts{Hour: 12})
	badT("low-bits-1", "whose lower two bits are 1", "the lower two bits of an XSD-TIME are 1, and 2.3.13 has them 0", noon+1)
	badT("low-bits-2", "whose lower two bits are 2", "the lower two bits of an XSD-TIME are 2, and 2.3.13 has them 0", noon+2)
	badT("low-bits-3", "whose lower two bits are 3", "the lower two bits of an XSD-TIME are 3, and 2.3.13 has them 0", noon+3)
	badT("24-hours", "of 24:00:00.000", "the hour of an XSD-TIME is 24, and 2.3.13 has it from 0 to 23", 4*86400000)
	badT("negative", "whose stored integer is -4", "an XSD-TIME below zero: 2.3.13 has every part at least 0", -4)
	badT("largest-integer", "whose stored integer is 7FFFFFFFFFFFFFFC", "the hour of an XSD-TIME is far past 23 (2.3.13)", math.MaxInt64-3)
	s.refuse(v1, "xsd-time-ends-inside", "The document ends after 7 bytes of an XSD-TIME.", "2.3.13", "the document ends inside an XSD-TIME (2.3.13)", nil, func(w *W) {
		w.Element(w.QName("", "", "v"))
		w.Raw(byte(bxml.XSDTime))
		w.Raw(le8(noon)[:7]...)
	})
}

func newDates(s *set) {
	s.group = "The dates and times of version 2"
	const lastDay = 3652058 // 9999-12-31
	const day1900 = 693595  // 1900-1-1

	for _, v := range []struct {
		name  string
		n     uint64
		tries string
	}{
		{"first", 0, "0: 0001-1-1"},
		{"last", lastDay, "3652058: 9999-12-31, the last day 2.4.1 allows"},
		{"sample", 730000, "730000"},
		{"byte-order", 0x030201, "197121, the bytes 01 02 03: the low byte first"},
	} {
		v := v
		s.read(v2, "xsd-date2-"+v.name, "An XSD-DATE2 of "+v.tries+".", "2.4.1", nil, func(w *W) { in(w, func() { w.Uint(bxml.XSDDate2, v.n) }) })
	}
	s.refuse(v2, "xsd-date2-past-last", "An XSD-DATE2 of 3652059: the day after 9999-12-31.", "2.4.1", "a SqlDate of 3652059 is past 9999-12-31, which is 3652058 (2.4.1)", nil, func(w *W) { in(w, func() { w.Uint(bxml.XSDDate2, lastDay+1) }) })
	s.refuse(v2, "xsd-date2-of-ff", "An XSD-DATE2 whose bytes are FF FF FF.", "2.4.1", "a SqlDate of 16777215 is past 9999-12-31, which is 3652058 (2.4.1)", nil, func(w *W) { in(w, func() { w.Uint(bxml.XSDDate2, 0xFFFFFF) }) })

	last := []uint64{86399, 863999, 8639999, 86399999, 863999999, 8639999999, 86399999999, 863999999999}
	for p := uint8(0); p <= 7; p++ {
		p := p
		size := len(bxml.SQLTime(p, 0)) - 1
		s.read(v2, fmt.Sprintf("xsd-datetime2-precision-%d", p), fmt.Sprintf("An XSD-DATETIME2 of precision %d: a SqlTime of %d bytes after the precision, holding %d, which is 23:59:59 and all its fraction, and the date 730000.", p, size, last[p]), "2.4.2", nil, func(w *W) {
			in(w, func() { w.DateTime2(bxml.XSDDateTime2, bxml.DateTime2{Precision: p, Time: last[p], Date: 730000}) })
		})
	}
	dt2 := func(t bxml.Type, name, tries string, raised []string, d bxml.DateTime2) {
		s.read(v2, lower(t)+"-"+name, "An "+t.String()+" "+tries+".", "2.4.2", raised, func(w *W) { in(w, func() { w.DateTime2(t, d) }) })
	}
	dt2(bxml.XSDDateTime2, "zero", "of precision 0, time 0 and date 0: 0001-1-1 at midnight", nil, bxml.DateTime2{})
	dt2(bxml.XSDDateTime2, "last-day", "of the date 3652058, 9999-12-31", nil, bxml.DateTime2{Precision: 7, Time: 1, Date: lastDay})
	dt2(bxml.XSDDateTime2, "time-24-hours", "of precision 0 whose time is 86400: 24:00:00. 2.4.2 says a time SHOULD be under that and has a parser move the date; the decoder holds both parts as stored and leaves the move to the tree's reader", nil, bxml.DateTime2{Precision: 0, Time: 86400, Date: 730000})
	dt2(bxml.XSDDateTime2, "time-of-3-bytes-of-ff", "of precision 2 whose time is FF FF FF, 16777215 hundredths: over 46 hours, held as stored", nil, bxml.DateTime2{Precision: 2, Time: 0xFFFFFF, Date: 730000})
	dt2(bxml.XSDDateTime2, "time-of-5-bytes-of-ff", "of precision 7 whose time is FF FF FF FF FF, 1099511627775: over 30 hours, held as stored", nil, bxml.DateTime2{Precision: 7, Time: 0xFFFFFFFFFF, Date: 730000})
	dt2(bxml.XSDDateTime2, "time-of-4-bytes-of-ff", "of precision 4 whose time is FF FF FF FF, 4294967295: past 32 bits signed, held as stored", nil, bxml.DateTime2{Precision: 4, Time: 0xFFFFFFFF, Date: 730000})
	dt2(bxml.XSDDateTime2, "byte-order", "of precision 5 whose time is the bytes 01 02 03 04 05 and whose date is the bytes 06 07 08: each low byte first, the time before the date", nil, bxml.DateTime2{Precision: 5, Time: 0x0504030201, Date: 0x080706})
	dt2(bxml.XSDTime2, "midnight", "of precision 0 and time 0, with the date 693595, which is 1900-1-1", nil, bxml.DateTime2{Date: day1900})
	dt2(bxml.XSDTime2, "precision-3", "of precision 3 and time 86399999, 23:59:59.999, with the date 1900-1-1", nil, bxml.DateTime2{Precision: 3, Time: 86399999, Date: day1900})
	dt2(bxml.XSDTime2, "precision-7", "of precision 7 and time 863999999999, with the date 1900-1-1", nil, bxml.DateTime2{Precision: 7, Time: 863999999999, Date: day1900})
	dt2(bxml.XSDTime2, "time-24-hours", "of precision 0 whose time is 86400, 24:00:00, with the date 1900-1-1: held as stored, the date not moved on", nil, bxml.DateTime2{Precision: 0, Time: 86400, Date: day1900})

	s.refuse(v2, "xsd-datetime2-precision-8", "An XSD-DATETIME2 whose precision byte is 8.", "2.4.2", "a SqlTime's precision is 8, and 2.4.2 has it from 0 to 7", nil, func(w *W) {
		in(w, func() { w.Raw(byte(bxml.XSDDateTime2), 8, 0, 0, 0, 0, 0, 0x90, 0x23, 0x0B) })
	})
	s.refuse(v2, "xsd-datetime2-precision-255", "An XSD-DATETIME2 whose precision byte is 255.", "2.4.2", "a SqlTime's precision is 255, and 2.4.2 has it from 0 to 7", nil, func(w *W) {
		in(w, func() { w.Raw(byte(bxml.XSDDateTime2), 255, 0, 0, 0, 0, 0, 0x90, 0x23, 0x0B) })
	})
	s.refuse(v2, "xsd-datetime2-date-past-last", "An XSD-DATETIME2 whose date is 3652059.", "2.4.1, 2.4.2", "a SqlDate of 3652059 is past 9999-12-31, which is 3652058 (2.4.1)", nil, func(w *W) {
		in(w, func() { w.DateTime2(bxml.XSDDateTime2, bxml.DateTime2{Precision: 0, Time: 0, Date: lastDay + 1}) })
	})
	s.refuse(v2, "xsd-datetime2-precision-3-in-3-bytes", "An XSD-DATETIME2 of precision 3 whose time is written in 3 bytes, as precision 2 would have it: the time takes the date's first byte and the date takes the ENDELEMENT-TOKEN.", "2.4.2", "a SqlTime of precision 3 has 4 bytes (2.4.2): the SqlDate read after them is 16190243, past 9999-12-31 (2.4.1), and the element is then not ended", nil, func(w *W) {
		in(w, func() { w.Raw(byte(bxml.XSDDateTime2), 3, 1, 0, 0, 0x90, 0x23, 0x0B) })
	})
	s.refuse(v2, "xsd-time2-date-0", "An XSD-TIME2 whose date is 0, which is 0001-1-1.", "2.4.2", "the date of an XSD-TIME2 is 0, and 2.4.2 has it 1900-1-1, which is 693595", r(rTime2Date), func(w *W) {
		in(w, func() { w.DateTime2(bxml.XSDTime2, bxml.DateTime2{Precision: 3, Time: 1, Date: 0}) })
	})
	s.refuse(v2, "xsd-time2-date-1900-1-2", "An XSD-TIME2 whose date is 693596, the day after 1900-1-1.", "2.4.2", "the date of an XSD-TIME2 is 693596, and 2.4.2 has it 1900-1-1, which is 693595", r(rTime2Date), func(w *W) {
		in(w, func() { w.DateTime2(bxml.XSDTime2, bxml.DateTime2{Precision: 3, Time: 1, Date: day1900 + 1}) })
	})
	s.refuse(v2, "xsd-time2-precision-8", "An XSD-TIME2 whose precision byte is 8.", "2.4.2", "a SqlTime's precision is 8, and 2.4.2 has it from 0 to 7", nil, func(w *W) {
		in(w, func() { w.Raw(byte(bxml.XSDTime2), 8, 0, 0, 0, 0, 0, 0x5B, 0x95, 0x0A) })
	})

	off := func(t bxml.Type, name, tries string, raised []string, d bxml.DateTimeOffset) {
		s.read(v2, lower(t)+"-"+name, "An "+t.String()+" "+tries+".", "2.4.3", raised, func(w *W) { in(w, func() { w.DateTimeOffset(t, d) }) })
	}
	dto, do, to := bxml.XSDDateTimeOffset, bxml.XSDDateOffset, bxml.XSDTimeOffset
	off(dto, "sample", "of precision 3, time 86399999, date 730000 and zone -300", nil, bxml.DateTimeOffset{Precision: 3, Time: 86399999, Date: 730000, TimeZone: -300})
	off(dto, "zero", "whose every part is 0", nil, bxml.DateTimeOffset{})
	off(dto, "zone-plus-14-hours", "whose zone is +840, the most 2.4.3 allows", nil, bxml.DateTimeOffset{Precision: 0, Time: 1, Date: 730000, TimeZone: 840})
	off(dto, "zone-minus-14-hours", "whose zone is -840, the least 2.4.3 allows: the bytes B8 FC", nil, bxml.DateTimeOffset{Precision: 0, Time: 1, Date: 730000, TimeZone: -840})
	off(dto, "zone-minus-1", "whose zone is -1: the bytes FF FF", nil, bxml.DateTimeOffset{Precision: 7, Time: 1, Date: 730000, TimeZone: -1})
	off(dto, "precision-0", "of precision 0: 8 bytes in all, the least", nil, bxml.DateTimeOffset{Precision: 0, Time: 86399, Date: lastDay, TimeZone: 60})
	off(dto, "precision-7", "of precision 7: 10 bytes in all, the most", nil, bxml.DateTimeOffset{Precision: 7, Time: 863999999999, Date: lastDay, TimeZone: 60})
	off(dto, "time-24-hours", "of precision 0 whose time is 86400: held as stored", nil, bxml.DateTimeOffset{Precision: 0, Time: 86400, Date: 730000, TimeZone: 0})
	off(dto, "byte-order", "of precision 4 whose bytes after the precision are 01 02 03 04, 05 06 07 and 08 01: time, date and zone in that order, each low byte first", nil, bxml.DateTimeOffset{Precision: 4, Time: 0x04030201, Date: 0x070605, TimeZone: 0x0108})
	off(do, "sample", "of date 730000 and zone 60, with a SqlTime of precision 0 and time 0: the tree has the date and the zone alone", nil, bxml.DateTimeOffset{Date: 730000, TimeZone: 60})
	off(do, "time-not-zero", "whose SqlTime is of precision 7 and holds 863999999999: the time is ignored, but its 5 bytes are passed over by its precision", nil, bxml.DateTimeOffset{Precision: 7, Time: 863999999999, Date: 730000, TimeZone: -60})
	off(do, "time-of-ff", "whose SqlTime is of precision 3 and holds FF FF FF FF: ignored", nil, bxml.DateTimeOffset{Precision: 3, Time: 0xFFFFFFFF, Date: 1, TimeZone: 0})
	off(do, "last-day", "of the date 3652058 and zone -840", nil, bxml.DateTimeOffset{Precision: 1, Time: 5, Date: lastDay, TimeZone: -840})
	off(to, "sample", "of precision 0, time 86399 and zone 0, with the date 1900-1-1: the tree has the precision, the time and the zone alone", nil, bxml.DateTimeOffset{Precision: 0, Time: 86399, Date: day1900, TimeZone: 0})
	off(to, "date-0", "whose date is 0: ignored", nil, bxml.DateTimeOffset{Precision: 7, Time: 1, Date: 0, TimeZone: 840})
	off(to, "date-past-last", "whose date is FF FF FF, far past 9999-12-31: 2.4.3 has the date ignored, so its range is not looked at", r(rIgnored), bxml.DateTimeOffset{Precision: 3, Time: 1000, Date: 0xFFFFFF, TimeZone: -1})
	off(to, "time-24-hours", "of precision 2 whose time is 8640000, 24:00:00.00: held as stored", nil, bxml.DateTimeOffset{Precision: 2, Time: 8640000, Date: day1900, TimeZone: 0})

	for _, t := range []bxml.Type{dto, do, to} {
		t := t
		s.refuse(v2, lower(t)+"-zone-841", "An "+t.String()+" whose zone is +841: one minute past 14 hours.", "2.4.3", "a SqlTimeZone of 841 minutes, and 2.4.3 has it within +14:00 and -14:00", nil, func(w *W) {
			in(w, func() { w.DateTimeOffset(t, bxml.DateTimeOffset{Precision: 0, Time: 1, Date: 730000, TimeZone: 841}) })
		})
		s.refuse(v2, lower(t)+"-zone-minus-841", "An "+t.String()+" whose zone is -841.", "2.4.3", "a SqlTimeZone of -841 minutes, and 2.4.3 has it within +14:00 and -14:00", nil, func(w *W) {
			in(w, func() { w.DateTimeOffset(t, bxml.DateTimeOffset{Precision: 0, Time: 1, Date: 730000, TimeZone: -841}) })
		})
		s.refuse(v2, lower(t)+"-precision-8", "An "+t.String()+" whose precision byte is 8.", "2.4.2, 2.4.3", "a SqlTime's precision is 8, and 2.4.2 has it from 0 to 7", map[bool][]string{true: r(rIgnored)}[t == do], func(w *W) {
			in(w, func() { w.Raw(byte(t), 8, 0, 0, 0, 0, 0, 0x90, 0x23, 0x0B, 0, 0) })
		})
	}
	s.refuse(v2, "xsd-datetimeoffset-zone-least", "An XSD-DATETIMEOFFSET whose zone is the bytes 00 80: -32768.", "2.4.3", "a SqlTimeZone of -32768 minutes, and 2.4.3 has it within +14:00 and -14:00", nil, func(w *W) {
		in(w, func() { w.DateTimeOffset(dto, bxml.DateTimeOffset{Date: 730000, TimeZone: math.MinInt16}) })
	})
	s.refuse(v2, "xsd-datetimeoffset-date-past-last", "An XSD-DATETIMEOFFSET whose date is 3652059.", "2.4.1, 2.4.3", "a SqlDate of 3652059 is past 9999-12-31, which is 3652058 (2.4.1)", nil, func(w *W) {
		in(w, func() { w.DateTimeOffset(dto, bxml.DateTimeOffset{Date: lastDay + 1}) })
	})
	s.refuse(v2, "xsd-dateoffset-date-past-last", "An XSD-DATEOFFSET whose date is 3652059: the date is the part that is not ignored.", "2.4.1, 2.4.3", "a SqlDate of 3652059 is past 9999-12-31, which is 3652058 (2.4.1)", nil, func(w *W) {
		in(w, func() { w.DateTimeOffset(do, bxml.DateTimeOffset{Date: lastDay + 1}) })
	})

	for _, t := range bxml.Types() {
		if !t.Version2() {
			continue
		}
		t := t
		s.refuse(v1, lower(t)+"-in-version-1", "An "+t.String()+", well made, in a document of version 1.", "2.4", t.String()+" is a type of version 2 in a document of version 1: 2.4 says a parser SHOULD fail, and the decoder does", nil, func(w *W) {
			in(w, func() { w.Sample(t, 0) })
		})
	}
	s.read(v2, "version-1-dates-in-version-2", "An XSD-DATE, an XSD-DATETIME, an XSD-TIME, an SQL-DATETIME and an SQL-SMALLDATETIME in a document of version 2: the types of 2.3 hold for both versions.", "2, 2.4", r(rTimeOrder), func(w *W) {
		in(w, func() {
			for _, t := range []bxml.Type{bxml.XSDDate, bxml.XSDDateTime, bxml.XSDTime, bxml.SQLDateTime, bxml.SQLSmallDateTime} {
				w.Sample(t, 0)
			}
		})
	})
}

func qnameValues(s *set) {
	s.group = "XSD-QNAME"
	const sec = "2.3.19"

	s.read(v1, "xsd-qname", "An XSD-QNAME of a qname that nothing else uses: the value is its three names.", sec, nil, func(w *W) {
		in(w, func() { w.QNameValue(w.QName("ns", "p", "name")) })
	})
	s.read(v1, "xsd-qname-of-its-element", "An XSD-QNAME whose qname is that of the element it is in.", sec, nil, func(w *W) {
		q := w.QName("", "", "v")
		w.Element(q)
		w.QNameValue(q)
		w.EndElement()
	})
	s.read(v1, "xsd-qname-as-attribute-value", "An XSD-QNAME as an attribute's value, its qname defined between the attribute's qname and the value.", "2.3.19, 2.1.6", nil, func(w *W) {
		e, a := w.QName("", "", "e"), w.QName("", "", "type")
		w.Element(e)
		w.Attribute(a)
		w.QNameValue(w.QName("http://www.example.org/made-up", "xs", "string"))
		w.EndAttributes()
		w.EndElement()
	})
	s.read(v1, "xsd-qname-number-128", "An XSD-QNAME of the 128th qname: its number takes two bytes.", "2.3.19, 2.3.2", nil, func(w *W) {
		for i := 1; i <= 128; i++ {
			w.QNameDef(0, 0, w.NameDef(fmt.Sprintf("n%d", i)))
		}
		w.Element(1)
		w.QNameValue(128)
		w.EndElement()
	})
	s.read(v1, "xsd-qname-after-flush", "An XSD-QNAME, a flush, and an XSD-QNAME of the new qname 1: each value has the names its number had when it was read.", "2.3.19, 2.2", nil, func(w *W) {
		w.Element(w.QName("", "", "v"))
		w.QNameValue(w.QName("urn:a", "a", "before"))
		w.Flush()
		w.QNameValue(w.QName("urn:b", "b", "after"))
		w.EndElement()
	})
	s.read(v1, "xsd-qname-prefix-without-namespace", "An XSD-QNAME whose qname has the prefix p and an empty namespace URI. The rule of 2.1.6 against that is about the qnames of elements and attributes.", "2.3.19, 2.1.6", r(rQNameValue), func(w *W) {
		in(w, func() { w.QNameValue(w.QName("", "p", "name")) })
	})
	s.refuse(v1, "xsd-qname-0", "An XSD-QNAME whose number is 0.", "2.3.19, 2.2.4", "the qname 0: 2.2.4 has 0 invalid", nil, func(w *W) { in(w, func() { w.QNameValue(0) }) })
	s.refuse(v1, "xsd-qname-not-defined", "An XSD-QNAME whose number is 2 when one qname is defined.", "2.3.19, 2.2.4", "the qname 2 is not defined (2.2.4)", nil, func(w *W) { in(w, func() { w.QNameValue(2) }) })
	s.refuse(v1, "xsd-qname-used-after-flush", "An XSD-QNAME of the qname 1 after a flush, with nothing defined again.", "2.3.19, 2.2", "the qname 1 is not defined: the flush discarded it (2.2)", nil, func(w *W) {
		in(w, func() { w.Flush(); w.QNameValue(1) })
	})
	s.refuse(v1, "xsd-qname-is-a-name-number", "Three names and one qname, and an XSD-QNAME whose number is 3.", "2.3.19, 2.2.4", "the qname 3 is not defined (2.2.4)", nil, func(w *W) {
		w.NameDef("a")
		w.NameDef("b")
		in(w, func() { w.QNameValue(3) })
	})
}

// everyType makes, for each atomic type, a case of the type as an
// attribute's value and a case of a document that ends one byte before the
// value does.
func everyType(s *set) {
	for _, t := range bxml.Types() {
		t := t
		h := v1
		if t.Version2() {
			h = v2
		}
		s.group = "Every type as an attribute's value"
		s.read(h, "attribute-value-"+lower(t), "An attribute whose one value is an "+t.String()+".", "2.1.6, 2", map[bool][]string{true: r(rTimeOrder)}[t == bxml.XSDTime], func(w *W) {
			e, a := w.QName("", "", "e"), w.QName("", "", "a")
			w.Element(e)
			w.Attribute(a)
			w.Sample(t, e)
			w.EndAttributes()
			w.EndElement()
		})
	}
	for _, t := range bxml.Types() {
		t := t
		h := v1
		if t.Version2() {
			h = v2
		}
		s.group = "Every type, with the document ending inside the value"
		s.refuse(h, "ends-inside-"+lower(t), "An element, an "+t.String()+", and a document that ends one byte before the value does.", "2", "the document ends inside an "+t.String(), nil, func(w *W) {
			q := w.QName("", "", "v")
			w.Element(q)
			w.Sample(t, q)
		})
		// The last byte of the value is cut off.
		c := &s.cases[len(s.cases)-1]
		c.Document = c.Document[:len(c.Document)-1]
	}
	s.group = "Every type at the root level"
	for _, h := range []header{v1, v2} {
		h := h
		name, tries := "root-every-type-of-version-1", "One value of each of the 36 types of version 1, side by side at the root level of a document of version 1, in the order of their tokens."
		if h == v2 {
			name, tries = "root-every-type-of-version-2", "One value of each of the 42 types, side by side at the root level of a document of version 2, in the order of their tokens."
		}
		s.read(h, name, tries, "2, 2.1.5, 2.4", r(rTimeOrder), func(w *W) {
			q := w.QName("ns", "p", "name")
			for _, t := range bxml.Types() {
				if h == v1 && t.Version2() {
					continue
				}
				w.Sample(t, q)
			}
		})
	}
}
