package numfmt

import (
	"errors"
	"math"
	"strings"
	"testing"
)

// Rows marked X are outputs recorded from Excel by the authors of SheetJS SSF
// (their test tables); the others follow from ECMA-376 or are judged.
var shown = []struct {
	code string
	v    float64
	want string
}{
	// Placeholders.
	{"0000000", 10442, "0010442"},
	{"0", 0, "0"},
	{"0", 10442.5, "10443"},
	{"0", 1e20, "100000000000000000000"},
	{"0000", 123456, "123456"},
	{"#", 0, ""},
	{"#.##", 0, "."},           // X
	{"#.##", 1, "1."},          // X
	{"#0.#", 12.34, "12.3"},    // X
	{"0.0#", 0.0012345, "0.0"}, // X
	{"0.0#", 12.345, "12.35"},  // X
	{".00", 12.5, "12.50"},
	{"??", 0, "  "},
	{"0.0?", 1.5, "1.5 "},
	{"\\,##.??;\\(#,###.0\\);0", 12.1, ",12.1 "}, // X
	{"#0#######", 12345, "012345"},               // X
	{"0#######0.##0##0######00######0", 12.3456789, "012.3456789000"}, // X
	{"0.000000000000000000000", 0.1, "0.100000000000000000000"},
	// Rounding: 15 significant digits first, then halves away from zero.
	{"0.00", 2.675, "2.68"},
	{"0.00", 1.005, "1.01"},
	{"0.00", -2.675, "-2.68"},
	{"0", 0.5, "1"},
	{"0", 1.5, "2"},
	{"0", 2.5, "3"},
	{"0.0", 0.25, "0.3"},
	{"0.00", 106.82999999999998, "106.83"},
	{"0", 0.49999999999999994, "1"}, // 0.500000000000000 at 15 digits
	{"0.00", 9.999, "10.00"},
	{"0.00", 0.001, "0.00"},
	{"0.00", 1000000000000.125, "1000000000000.13"},
	{"0.00%", 0.00005, "0.01%"},
	{"0.0%", 0.285, "28.5%"},
	{"0%", 0.285, "29%"},
	{"0%%", 0.5, "5000%%"},
	// Grouping and scaling.
	{"#,##0", 1234567, "1,234,567"},
	{"#,##0", 999.5, "1,000"},
	{"#,##0.00", -1234.5, "-1,234.50"},
	{"0,000", 5, "0,005"},
	{"#,##0", 12, "12"},
	{"#.0000,,,", 123456789, ".1235"},     // X
	{"#.0000,,", 1234567890, "1234.5679"}, // X
	{"00,000.00,", 12345, "00,012.35"},    // X
	{"#,##0,", 1500, "2"},
	{"#,##0.0,,\"M\"", 1250000, "1.3M"},
	{"0,.0", 1250, "1.3"},
	{"** #,###,#00,000.00,**", 1234567.89, " 01,234.57"}, // X
	// Literals.
	{"000-00-0000", 123456789, "123-45-6789"},                            // X
	{"00000-0000", 12345.6789, "00001-2346"},                             // X
	{"###\\###\\##0.00", 101, "#1#01.00"},                                // X
	{"\"This is a \".00\"test\"000", -3.14159, "-This is a 3.14test159"}, // X
	{"\"SKU_\"000\" pcs\"", 7, "SKU_007 pcs"},
	{"0.00\"°\"", 1, "1.00°"},
	{"0\\;0", 12, "1;2"},
	{"€0", 5, "€5"},
	{"\"a;b\"0", 5, "a;b5"},
	{"\"$\"#,##0", -5, "-$5"},
	{"(#,##0.00)", -12345.6789, "-(12,345.68)"}, // X
	{"\"foo\";\"bar\";\"baz\"", 0, "baz"},       // X
	// Padding and fill.
	{"_($* #,##0_);_($* (#,##0);_($* \"-\"_);_(@_)", 1, " $1 "},   // X
	{"_($* #,##0_);_($* (#,##0);_($* \"-\"_);_(@_)", -1, " $(1)"}, // X
	{"_($* #,##0_);_($* (#,##0);_($* \"-\"_);_(@_)", 0, " $- "},   // X
	{"_(\"$\"* \"-\"??_)", 0, " $-   "},
	// Sections, colours, conditions.
	{"0;0", -1.1, "1"}, // X
	{"#,##0_);[Red]\\(#,##0\\)", -5, "(5)"},
	{"[Color 10]0;[color3]-0", -5, "-5"},
	{"\"$\"#,##0_);\\(\"$\"#,##0\\);\"-\"", -0.1, "($0)"}, // X
	{"\"$\"#,##0_);\\(\"$\"#,##0\\);\"-\"", 0.1, "$0 "},   // X
	{"0.00", -0.001, "-0.00"},
	{"0;;;@", 0, ""},
	{"0;;;@", -4, ""},
	{";;;", 4, ""},
	{"\"foo\";\"bar\";@", 0, "foo"},                                      // X
	{"[<=9999999]###-####;(###) ###-####", 8675309, "867-5309"},          // X
	{"[<=9999999]###-####;(###) ###-####", 2813308004, "(281) 330-8004"}, // X
	{"[=0]?;0%", 0, " "},
	{"[=0]?;0%", 0.5, "50%"},
	{"[<0]\"\";0%", -0.5, ""},
	{"[>999999]#,,\"M\";[>999]#,\"K\";#", 1500, "2K"},
	{"[>999999]#,,\"M\";[>999]#,\"K\";#", 2500000, "3M"},
	{"[>999999]#,,\"M\";[>999]#,\"K\";#", -5, "-5"},
	{"[Red][<-25]General;[Blue][>25]General;[Green]General;[Yellow]General", -26, "26"},  // X
	{"[Red][<-25]General;[Blue][>25]General;[Green]General;[Yellow]General", -25, "-25"}, // X
	{"[>=0]0;[<0]\\(0\\)", -5, "(5)"},
	// Exponents.
	{"0.00E+00", 1234567890000, "1.23E+12"}, // X
	{"0.00E+00", 0.0123, "1.23E-02"},
	{"0.00E+00", 0, "0.00E+00"},
	{"0.00E+00", 9.999, "1.00E+01"},
	{"0.0E-0", 12345, "1.2E4"},
	{"##0.0E+0", 12345, "12.3E+3"},         // X
	{"##0.0E+0", 1.23457e-13, "123.5E-15"}, // X
	{"####0.0E+0", 1.23457e-9, "12.3E-10"}, // X
	{"##0.0E+0", 999.96, "1.0E+3"},
	// General.
	{"General", 106.82999999999998, "106.83"},
	{"General", 0.1 + 0.2, "0.3"},
	{"General", 1e20, "1E+20"},
	{"General", 1e19, "10000000000000000000"},
	{"General", 1.5e-7, "0.00000015"},
	{"General", 1.234567890123e-15, "1.234567890123E-15"},
	{"General", 1e-100, "1E-100"},
	{"General", -12.5, "-12.5"},
	{"General", 0, "0"},
	{"GENERAL", 1234567890123456, "1234567890123460"},
	{"General\" kg\"", -5, "-5 kg"},
	{"[Blue]General", -1, "-1"}, // X
	{"@", 12345.678, "12345.678"},
	{"@@", -1, "-1"}, // X
	// Currency and locale tags.
	{"[$£-809]#,##0.0000;\\-[$£-809]#,##0.0000", -3.14159, "-£3.1416"}, // X
	{"[$INR]\\ #,##0.00", -3.14159, "-INR 3.14"},                       // X
	{"#,##0.00\\ [$€-40C]", 5, "5.00 €"},
	{"[$HKD $]#,##0", 5, "HKD $5"},
	{"[$-1010409]0.0", 5, "5.0"},
	// Dates.
	{"dd/mm/yyyy", 46383, "27/12/2026"},
	{"DD.MM.YYYY", 46383, "27.12.2026"},
	{"yyyy\\-mm\\-dd", 46383.99999, "2026-12-27"},
	{"[$-409]mmm\\-yy", 12345, "Oct-33"}, // X
	{"[$-409]mmmm\\ d\\,\\ yyyy;@", 46383, "December 27, 2026"},
	{"dddd, ddd d mmmmm y yyy", 46383, "Sunday, Sun 27 D 26 2026"},
	{"[$-F800]dddd\\,\\ mmmm\\ dd\\,\\ yyyy", 46383, "Sunday, December 27, 2026"},
	{"[$-x-sysdate]dddd\\,\\ mmmm\\ dd\\,\\ yyyy", 46383, "Sunday, December 27, 2026"},
	{"h\"时\"mm\"分\"ss\"秒\";@", 0.5, "12时00分00秒"},
	{"[$-407]dd/mm/yyyy", 46383, "27/12/2026"},
	{"dddd d/m/yyyy", 0, "Saturday 0/1/1900"}, // X
	{"dddd d/m/yyyy", 1, "Sunday 1/1/1900"},
	{"dddd d/m/yyyy", 59, "Tuesday 28/2/1900"},
	{"dddd d/m/yyyy", 60, "Wednesday 29/2/1900"}, // X
	{"dddd d/m/yyyy", 61, "Thursday 1/3/1900"},
	{"d/m/yyyy", 2958465, "31/12/9999"},
	// Times.
	{"hh:mm AM/PM", 0.7, "04:48 PM"}, // X
	{"h:mm AM/PM", 0, "12:00 AM"},
	{"h A/P", 0.5, "12 P"},
	{"h:mm", 0.99998, "23:59"},
	{"h:mm:ss", 44000.999999, "0:00:00"},
	{"yyyy-mm-dd hh:mm", 44000.999999, "2020-06-19 00:00"},
	{"hh:mm:ss.000", 0.70707, "16:58:10.848"}, // X
	{"hh:mm:ss", 0.70707, "16:58:11"},
	{"mmss.0", 0.70707, "5810.8"},
	{"mm:ss", 0.70707, "58:11"},
	{"d/m h:m", 46383.5, "27/12 12:0"},
	{"[h]:mm:ss;@", 2.9999999999999996, "72:00:00"}, // X
	{"[hh]:mm", 0.1, "02:24"},
	{"[mm]:ss", 1.5, "2160:00"},
	{"[s].00", 0.70707, "61090.85"},
}

func TestRender(t *testing.T) {
	for _, c := range shown {
		f, err := Parse(c.code)
		if err != nil {
			t.Errorf("Parse: %v", err)
			continue
		}
		got, err := f.Render([]byte("<"), c.v, false)
		if err != nil {
			t.Errorf("Render(%v): %v", c.v, err)
		} else if string(got) != "<"+c.want {
			t.Errorf("%q of %v = %q, want %q", c.code, c.v, got[1:], c.want)
		}
	}
}

func TestDate1904(t *testing.T) {
	for v, want := range map[float64]string{
		0: "Friday 01/01/1904", 59: "Monday 29/02/1904", 60: "Tuesday 01/03/1904", 44921.5: "Sunday 27/12/2026",
	} {
		f, _ := Parse("dddd dd/mm/yyyy")
		if got, err := f.Render(nil, v, true); err != nil || string(got) != want {
			t.Errorf("%v = %q, %v, want %q", v, got, err, want)
		}
	}
}

func TestParseRefuses(t *testing.T) {
	for code, construct := range map[string]string{
		"":                       "empty format code",
		"0;0;0;@;0":              "more than four sections",
		"# ?/?":                  "fraction (?/?)",
		"# ?/8":                  "fraction (?/?)",
		"[DBNum1][$-804]General": "[DBNum]",
		"[$-3000401]0":           "other digits",
		"[$-411]ggge\"年\"m\"月\"": "era or Buddhist year",
		"e":                      "unquoted character",
		"bbbb/m":                 "era or Buddhist year",
		"[$-40C]d mmmm yyyy":     "other than English",
		"[$-809]h:mm AM/PM":      "other than English",
		"[$-41E]dd/mm/yyyy":      "another calendar",
		"[$-2060401]dd/mm/yyyy":  "other digits",
		"[$-zz]0":                "locale tag",
		"0 days":                 "date",
		"0 pk":                   "unquoted character 'p'",
		"\"abc":                  "quote that is not closed",
		"0\\":                    "nothing after it",
		"0_":                     "nothing after it",
		"[Red":                   "bracket that is not closed",
		"[Pink]0":                "bracket [Pink]",
		"[!1]0":                  "bracket [!1]",
		"[=>1]0":                 "condition that does not read",
		"0.0.0":                  "second decimal point",
		",0":                     "comma that does not follow",
		"0\" \",0":               "comma that does not follow",
		"0.0,0":                  "comma among the fraction digits",
		"#,,0":                   "comma among the fraction digits",
		"0,\" \"0":               "after a scaling comma",
		"0,.0,":                  "scaling commas in two places",
		"?,???":                  "? together with grouping",
		"0.0E":                   "unquoted character 'E'",
		"0.0E+#":                 "exponent without a 0",
		"0.0E+0 0":               "after the exponent",
		"00.0E+0":                "not #...#0",
		"0.0E+0%":                "exponent together with",
		"0;[>5]0":                "condition on the second section only",
		"[>5]0;0;0":              "condition on the first of three",
		"[>5]0;[>3]0;[>1]0":      "condition on the third",
		"@;0":                    "not the last",
		"0@":                     "@ together with a number",
		"0;0;0;0":                "in the text section",
		"General 0":              "General together",
		"General yyyy":           "General together with a date",
		"GeneralGeneral":         "General twice",
		"yyyy 0":                 "digit placeholder in a date",
		"hhh:mm":                 "repeated more than",
		"yyyy-mm-ddThh:mm":       "unquoted character 'T'",
		"ss.0000":                "more than three digits",
		"hh.000":                 "does not follow s",
		"mm AM/PM":               "AM/PM without h",
		"[h] AM/PM h":            "AM/PM with an elapsed",
		"[h]:[mm]":               "two elapsed times",
		"h AM/PM m":              "month or minute",
	} {
		_, err := Parse(code)
		var r *RefusedError
		if !errors.As(err, &r) || r.Code != code || !strings.Contains(r.Construct, construct) {
			t.Errorf("Parse(%q) = %v, want %q", code, err, construct)
		}
	}
}

func TestRenderRefuses(t *testing.T) {
	for _, c := range []struct {
		code      string
		v         float64
		construct string
	}{
		{"0", math.NaN(), "not a finite number"},
		{"0", math.Inf(1), "not a finite number"},
		{"dd/mm/yyyy", -1, "negative number as a date"},
		{"yyyy;yyyy", -1, "negative number as a date"},
		{"[h]:mm", -0.5, "negative number as a date"},
		{"dd/mm/yyyy", 2958466, "past 31 December 9999"},
		{"\"abc\"", -1, "single section of plain text"},
		{"_(0_)", -1, "starts with _"},
		{"0;", -1, "empty second section of two"},
		{"[=0]?;0%", -1, "sign of a negative number"},
		{"[<=-25]0;0.0", -25, "sign of a negative number"},
		{"[<100]0;0.0", -1, "sign of a negative number"},
		{"[>5]0", 1, "no section's condition"},
		{"[>5]0;[<2]0", 3, "no section's condition"},
	} {
		f, err := Parse(c.code)
		if err != nil {
			t.Error(err)
			continue
		}
		got, err := f.Render([]byte("kept"), c.v, false)
		var r *RefusedError
		if !errors.As(err, &r) || !strings.Contains(r.Construct, c.construct) || string(got) != "kept" {
			t.Errorf("%q of %v = %q, %v, want %q", c.code, c.v, got, err, c.construct)
		}
	}
}

func TestRenderText(t *testing.T) {
	for _, c := range [][3]string{
		{"0", "x", "x"}, {"@", "x", "x"}, {"@@", "x", "xx"}, {"0;0;0;\"qux\"", "x", "qux"},
		{"_($* #,##0_);_($* (#,##0);_($* \"-\"_);_(@_)", "TODO", " TODO "},
		{"0\\ \\p;;;@\"* p\"", "x", "x* p"}, {"0;0;@", "x", "x"},
	} {
		f, err := Parse(c[0])
		if err != nil {
			t.Error(err)
		} else if got := f.RenderText(nil, c[1]); string(got) != c[2] {
			t.Errorf("%q of %q = %q, want %q", c[0], c[1], got, c[2])
		}
	}
}

func TestIsDate(t *testing.T) {
	for code, want := range map[string]bool{
		"General": false, "GENERAL": false, "0.00": false, "@": false, "": false, "[Red]0": false,
		"\"days\"0": false, "0\\d": false, "0.00E+00": false, "[$USD]0": false, "[$-409]0": false, "0_d": false,
		"dd/mm/yyyy": true, "[h]:mm": true, "[ss]": true, "mmm-yy": true, "[=0]?;hh:mm": true, "h AM/PM": true, "yyyy": true,
	} {
		if IsDate(code) != want {
			t.Errorf("IsDate(%q) = %v", code, !want)
		}
	}
}

func TestLocaleDependent(t *testing.T) {
	for code, want := range map[string]bool{
		"mm-dd-yy": true, "m/d/yy h:mm": true, "m/d/yyyy": true, "#,##0 ;(#,##0)": true,
		"[$-F800]dddd\\,\\ mmmm\\ dd\\,\\ yyyy": true, "[$-F400]h:mm:ss\\ AM/PM": true,
		"dd/mm/yyyy": false, "General": false, "0.00": false, "[$-409]d-mmm-yy;@": false,
	} {
		f, err := Parse(code)
		if err != nil {
			t.Error(err)
		} else if f.LocaleDependent() != want {
			t.Errorf("LocaleDependent(%q) = %v", code, !want)
		}
	}
}

func TestBuiltin(t *testing.T) {
	for id := -1; id < 300; id++ {
		code, ok := Builtin(id)
		if !ok {
			continue
		}
		if _, err := Parse(code); (err != nil) != (id == 12 || id == 13) {
			t.Errorf("built-in %d %q: %v", id, code, err)
		}
		if IsDate(code) != (id >= 14 && id <= 22 || id >= 45 && id <= 47) {
			t.Errorf("IsDate of built-in %d %q", id, code)
		}
	}
	if _, ok := Builtin(5); ok {
		t.Error("built-in 5 is a currency format the standard does not list")
	}
}

func TestGeneralInCell(t *testing.T) {
	for v, want := range map[float64]string{ // all X but the last three
		1234567890000: "1.23457E+12", 1.234567e-5: "1.23457E-05", 0.0000123: "0.0000123", 1.2e-9: "1.2E-09",
		12000000000: "12000000000", 120000000000: "1.2E+11", 4294967296.5: "4294967297", 0.00001: "0.00001",
		-1234.5678901234: "-1234.56789", 0.000123456789: "0.000123457", 0: "0",
	} {
		if got := AppendGeneralInCell(nil, v); string(got) != want {
			t.Errorf("%v = %q, want %q", v, got, want)
		}
	}
}

func FuzzParse(f *testing.F) {
	for _, c := range shown {
		f.Add(c.code, c.v)
	}
	f.Fuzz(func(t *testing.T, code string, v float64) {
		IsDate(code)
		if p, err := Parse(code); err == nil {
			p.RenderText(nil, "x")
			p.Render(nil, v, true)
			p.Render(nil, v, false)
		}
	})
}

func BenchmarkRender(b *testing.B) {
	for _, c := range []struct {
		code string
		v    float64
	}{
		{"0.00", 1234.565}, {"#,##0.00", 1234567.891}, {"dd/mm/yyyy", 46383}, {"General", 106.83},
		{"General", 106.82999999999998}, {"dd/mm/yyyy hh:mm:ss", 46383.70707},
	} {
		f, err := Parse(c.code)
		if err != nil {
			b.Fatal(err)
		}
		b.Run(strings.ReplaceAll(c.code, "/", "-"), func(b *testing.B) {
			b.ReportAllocs()
			buf := make([]byte, 0, 64)
			for b.Loop() {
				buf, _ = f.Render(buf[:0], c.v, false)
			}
		})
	}
}
