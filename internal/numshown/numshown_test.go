package numshown

import (
	"errors"
	"math"
	"strings"
	"testing"
)

// custom is the id of a format a workbook defines itself.
const custom = 164

// The table of cases of ADR 0029. A row marked X is what Excel showed, as
// the authors of SheetJS recorded it in their test tables, less the padding
// and the spaces at either end, which ADR 0029 has shown as nothing; the
// others follow from ECMA-376 or from the ADR. Nothing here was opened in
// Excel.
var shown = []struct {
	code string
	v    float64
	want string
}{
	// A format is rendered as its code is written, with . and , as the code
	// has them.
	{"#,##0.00", 1200.5, "1,200.50"},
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
	{"#0#######", 12345, "012345"}, // X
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
	// Text that stands for itself.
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
	// Padding and fill show nothing, and the number as shown is trimmed.
	{"_($* #,##0_);_($* (#,##0);_($* \"-\"_);_(@_)", 1, "$1"},    // X: Excel shows " $1 "
	{"_($* #,##0_);_($* (#,##0);_($* \"-\"_);_(@_)", -1, "$(1)"}, // X: " $(1)"
	{"_($* #,##0_);_($* (#,##0);_($* \"-\"_);_(@_)", 0, "$-"},    // X: " $- "
	{"_(\"$\"* \"-\"??_)", 0, "$-"},                              // the ?? are spaces at the end
	{"** #,###,#00,000.00,**", 1234567.89, "01,234.57"},          // X: " 01,234.57"
	{"\"$\"#,##0_);\\(\"$\"#,##0\\);\"-\"", 0.1, "$0"},           // X: "$0 "
	{"\"$\"#,##0_);\\(\"$\"#,##0\\);\"-\"", -0.1, "($0)"},        // X
	{"_-* #,##0.00_-;\\-* #,##0.00_-;_-* \"-\"??_-;_-@_-", 5, "5.00"},
	{"_-* #,##0.00_-;\\-* #,##0.00_-;_-* \"-\"??_-;_-@_-", -5, "-5.00"},
	{"0\" \"", 5, "5"},
	// A ? is the space of a digit that is not there: inside the text it
	// stays, and at either end it is trimmed.
	{"??", 0, ""},
	{"0.0?", 1.5, "1.5"},
	{"0.0?\" kg\"", 1.5, "1.5  kg"},
	{"\\,##.??;\\(#,###.0\\);0", 12.1, ",12.1"}, // X: ",12.1 "
	// A format that hides the value shows empty text.
	{"0;;;@", 0, ""},
	{"0;;;@", -4, ""},
	{";;;", 4, ""},
	{";;", 0, ""},
	{"[<0]\"\";0%", -0.5, ""},
	{"[=0]?;0%", 0, ""},
	{"\"\"", 5, ""},
	// A negative that rounds to zero shows its sign.
	{"0.00", -0.001, "-0.00"},
	{"0", -0.4, "-0"},
	{"#,##0.00;(#,##0.00)", -0.001, "(0.00)"},
	// Sections, colours, conditions.
	{"0;0", -1.1, "1"}, // X
	{"#,##0_);[Red]\\(#,##0\\)", -5, "(5)"},
	{"[Color 10]0;[color3]-0", -5, "-5"},
	{"\"foo\";\"bar\";@", 0, "foo"},                                      // X
	{"[<=9999999]###-####;(###) ###-####", 8675309, "867-5309"},          // X
	{"[<=9999999]###-####;(###) ###-####", 2813308004, "(281) 330-8004"}, // X
	{"[=0]?;0%", 0.5, "50%"},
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
	// General shows the stored value in plain digits, at 15 significant
	// digits, whatever the column's width.
	{"General", 9312350001234, "9312350001234"}, // a cell shows 9.31235E+12
	{"General", 18474075.5625, "18474075.5625"}, // a cell of default width shows 18474075.56
	{"General", 54.505000000000003, "54.505"},
	{"General", 106.82999999999998, "106.83"},
	{"General", 0.1 + 0.2, "0.3"},
	{"General", 1234567890123456, "1234567890123460"},
	{"General", 123456789012345678, "123456789012346000"},
	{"General", 1e19, "10000000000000000000"},
	{"General", 1.5e-7, "0.00000015"},
	{"General", 0.000001234, "0.000001234"},
	{"General", -12.5, "-12.5"},
	{"General", 0, "0"},
	{"General", math.Copysign(0, -1), "0"},
	// An exponent appears only where plain digits cannot write the value:
	// past 20 digits before the point or after it.
	{"General", 1e20, "1E+20"},
	{"General", 1.234567890123e-15, "1.234567890123E-15"},
	{"General", 1e-100, "1E-100"},
	{"GENERAL", 5, "5"},
	{"General\" kg\"", -5, "-5 kg"},
	{"[Blue]General", -1, "-1"}, // X
	// A number under a text format is shown as General shows it.
	{"@", 12345.678, "12345.678"},
	{"@@", -1, "-1"}, // X
	// Currency and language tags.
	{"[$£-809]#,##0.0000;\\-[$£-809]#,##0.0000", -3.14159, "-£3.1416"}, // X
	{"[$INR]\\ #,##0.00", -3.14159, "-INR 3.14"},                       // X
	{"#,##0.00\\ [$€-40C]", 5, "5.00 €"},
	{"[$€-2] #,##0.00", 1020, "€ 1,020.00"},
	{"[$HKD $]#,##0", 5, "HKD $5"},
	{"[$-1010409]0.0", 5, "5.0"},
	// Dates, with month and weekday names in English.
	{"dd/mm/yyyy", 46383, "27/12/2026"},
	{"DD.MM.YYYY", 46383, "27.12.2026"},
	{"mm-dd-yy", 46383, "12-27-26"}, // the code of built-in 14, on a format the workbook defines itself
	{"m/d/yy h:mm", 46383.5, "12/27/26 12:00"},
	{"yyyy\\-mm\\-dd", 46383.99999, "2026-12-27"},
	{"d mmmm yyyy", 46383, "27 December 2026"},
	{"ddd", 46383, "Sun"},
	{"ddd", 46384, "Mon"},
	{"[$-409]mmm\\-yy", 12345, "Oct-33"}, // X
	{"[$-409]mmmm\\ d\\,\\ yyyy;@", 46383, "December 27, 2026"},
	{"[$-809]dddd d mmmm yyyy", 46383, "Sunday 27 December 2026"},
	{"dddd, ddd d mmmmm y yyy", 46383, "Sunday, Sun 27 D 26 2026"},
	{"h\"时\"mm\"分\"ss\"秒\";@", 0.5, "12时00分00秒"},
	{"[$-407]dd/mm/yyyy", 46383, "27/12/2026"}, // digits under a German tag are the same digits
	{"[$-40C]dd/mm/yyyy", 46383, "27/12/2026"},
	// The 1900 date system has a day 0 and a 29 February 1900, and its
	// weekdays before March 1900 are a day off the real ones.
	{"dd/mm/yyyy", 60, "29/02/1900"},
	{"dddd d/m/yyyy", 0, "Saturday 0/1/1900"}, // X
	{"dddd d/m/yyyy", 1, "Sunday 1/1/1900"},
	{"dddd d/m/yyyy", 59, "Tuesday 28/2/1900"},
	{"dddd d/m/yyyy", 60, "Wednesday 29/2/1900"}, // X
	{"dddd d/m/yyyy", 61, "Thursday 1/3/1900"},
	{"d/m/yyyy", 2958465, "31/12/9999"},
	// Times.
	{"hh:mm AM/PM", 0.7, "04:48 PM"}, // X
	{"h:mm AM/PM", 0, "12:00 AM"},
	{"h:mm AM/PM", 0.75, "6:00 PM"},
	{"[$-809]h:mm AM/PM", 0.75, "6:00 PM"},
	{"h A/P", 0.5, "12 P"},
	{"h:mm", 0.99998, "23:59"},
	{"h:mm:ss", 44000.999999, "0:00:00"},
	{"yyyy-mm-dd hh:mm", 44000.999999, "2020-06-19 00:00"},
	{"hh:mm:ss.000", 0.70707, "16:58:10.848"}, // X
	{"hh:mm:ss", 0.70707, "16:58:11"},
	{"mmss.0", 0.70707, "5810.8"},
	{"mm:ss", 0.70707, "58:11"},
	{"d/m h:m", 46383.5, "27/12 12:0"},
	{"[h]:mm", 3.1875, "76:30"},
	{"[h]:mm:ss;@", 2.9999999999999996, "72:00:00"}, // X
	{"[hh]:mm", 0.1, "02:24"},
	{"[mm]:ss", 1.5, "2160:00"},
	{"[s].00", 0.70707, "61090.85"},
}

func TestANumberIsShownAsItsFormatsCodeIsWritten(t *testing.T) {
	for _, c := range shown {
		f := Read(custom, c.code)
		got, err := f.Show([]byte("<"), c.v, Rules{})
		if err != nil {
			t.Errorf("%q of %v: %v", c.code, c.v, err)
		} else if string(got) != "<"+c.want {
			t.Errorf("%q of %v = %q, want %q", c.code, c.v, got[1:], c.want)
		}
	}
}

func TestADateIsCountedInTheWorkbooksDateSystem(t *testing.T) {
	f := Read(custom, "dddd dd/mm/yyyy")
	for v, want := range map[float64]string{
		0: "Friday 01/01/1904", 59: "Monday 29/02/1904", 60: "Tuesday 01/03/1904", 44921.5: "Sunday 27/12/2026",
	} {
		if got, err := f.Show(nil, v, Rules{Date1904: true}); err != nil || string(got) != want {
			t.Errorf("%v = %q, %v, want %q", v, got, err, want)
		}
	}
}

// What the renderer cannot do exactly is refused, and the refusal names the
// format and says what of it is not shown.
func TestWhatCannotBeShownExactlyIsRefusedNamingTheFormat(t *testing.T) {
	for code, why := range map[string]string{
		"":                       "empty",
		"0;0;0;@;0":              "more than four sections",
		"# ?/?":                  "a fraction",
		"# ?/8":                  "a fraction",
		"[DBNum1][$-804]General": "[DBNum]",
		"[$-3000401]0":           "other digits",
		"[$-411]ggge\"年\"m\"月\"": "era",
		"e":                      "unquoted character",
		"bbbb/m":                 "era",
		"[$-40C]d mmmm yyyy":     "other than English",
		"[$-407]ddd":             "other than English",
		"[$-40C]h:mm AM/PM":      "other than English",
		"[$-41E]dd/mm/yyyy":      "another calendar",
		"[$-2060401]dd/mm/yyyy":  "other digits",
		"[$-zz]0":                "language tag",
		"0 days":                 "date",
		"0 pk":                   "unquoted character 'p'",
		"h:mm am/pm":             "unquoted character 'a'",
		"\"abc":                  "quote that is not closed",
		"0\\":                    "nothing after it",
		"0_":                     "nothing after it",
		"[Red":                   "bracket that is not closed",
		"[Pink]0":                "[Pink]",
		"[!1]0":                  "[!1]",
		"[=>1]0":                 "condition that does not read",
		"0.0.0":                  "second decimal point",
		",0":                     "comma that does not follow",
		"0\" \",0":               "comma that does not follow",
		"0.0,0":                  "comma among the fraction digits",
		"#.##0,00":               "comma among the fraction digits", // a code written the Continental way is not turned round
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
		f := Read(custom, code)
		got, err := f.Show([]byte("kept"), 5, Rules{})
		var r *Refused
		if !errors.As(err, &r) || !strings.Contains(r.Why, why) || string(got) != "kept" {
			t.Errorf("%q = %q, %v, want a refusal that says %q", code, got, err, why)
			continue
		}
		if code != "" && !strings.Contains(err.Error(), `"`+strings.ReplaceAll(code, `"`, `\"`)+`"`) && !strings.Contains(err.Error(), code) {
			t.Errorf("the refusal of %q does not name the format: %v", code, err)
		}
		if f.Refusal() == nil {
			t.Errorf("%q: the format says no refusal, and refused %v", code, err)
		}
	}
}

func TestAValueItsFormatCannotShowExactlyIsRefused(t *testing.T) {
	for _, c := range []struct {
		code string
		v    float64
		why  string
	}{
		{"0", math.NaN(), "not a finite number"},
		{"0", math.Inf(1), "not a finite number"},
		{"dd/mm/yyyy", -1, "negative number as a date"},
		{"yyyy;yyyy", -1, "negative number as a date"},
		{"[h]:mm", -0.5, "negative number as a date"},
		{"dd/mm/yyyy", 2958466, "past 31 December 9999"},
		{"\"abc\"", -1, "single section of text alone"},
		{"_(0_)", -1, "starts with _"},
		{"0;", -1, "empty second section of two"},
		{"[=0]?;0%", -1, "sign of a negative number"},
		{"[<=-25]0;0.0", -25, "sign of a negative number"},
		{"[<100]0;0.0", -1, "sign of a negative number"},
		{"[>5]0", 1, "no section's condition"},
		{"[>5]0;[<2]0", 3, "no section's condition"},
	} {
		f := Read(custom, c.code)
		if f.Refusal() != nil {
			t.Errorf("%q is refused whatever the value: %v", c.code, f.Refusal())
		}
		got, err := f.Show([]byte("kept"), c.v, Rules{})
		var r *Refused
		if !errors.As(err, &r) || !strings.Contains(r.Why, c.why) || string(got) != "kept" || r.Viewer != NoViewer {
			t.Errorf("%q of %v = %q, %v, want %q", c.code, c.v, got, err, c.why)
		}
	}
}

// Built-in formats 14 and 22 are the short date of whoever opens the
// workbook, whatever code stands beside the id: a format the workbook
// defines itself with the same code is shown as written.
func TestTheSystemsShortDateIsRefusedUntilShortDateSaysHowItIsWritten(t *testing.T) {
	british, err := NewShortDate("dd/mm/yyyy")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		id    int
		code  string
		v     float64
		rules Rules
		want  string
		by    Viewer
	}{
		{14, "mm-dd-yy", 46383, Rules{}, "", ShortDateOfViewer},
		{14, "", 46383, Rules{}, "", ShortDateOfViewer},
		{14, "dd/mm/yyyy", 46383, Rules{}, "", ShortDateOfViewer}, // a writer that puts a code beside the id
		{22, "m/d/yy h:mm", 46383.5, Rules{}, "", ShortDateOfViewer},
		{14, "mm-dd-yy", 46383, Rules{ShortDate: british}, "27/12/2026", 0},
		{14, "mm-dd-yy", 46383.75, Rules{ShortDate: british}, "27/12/2026", 0},
		{22, "m/d/yy h:mm", 46383.5, Rules{ShortDate: british}, "27/12/2026 12:00", 0},
		{22, "m/d/yy h:mm", 46383.38125, Rules{ShortDate: british}, "27/12/2026 9:09", 0},
		{14, "mm-dd-yy", 44921, Rules{ShortDate: british, Date1904: true}, "27/12/2026", 0},
		{14, "mm-dd-yy", 60, Rules{ShortDate: british}, "29/02/1900", 0},
		// The same codes on a format of the workbook's own.
		{custom, "mm-dd-yy", 46383, Rules{}, "12-27-26", 0},
		{custom, "m/d/yy h:mm", 46383.5, Rules{}, "12/27/26 12:00", 0},
		{custom, "mm-dd-yy", 46383, Rules{ShortDate: british}, "12-27-26", 0},
		// The tags of the system's long date and its time stay refused.
		{custom, "[$-F800]dddd\\,\\ mmmm\\ dd\\,\\ yyyy", 46383, Rules{}, "", SystemTag},
		{custom, "[$-F800]dddd\\,\\ mmmm\\ dd\\,\\ yyyy", 46383, Rules{ShortDate: british}, "", SystemTag},
		{custom, "[$-F400]h:mm:ss\\ AM/PM", 0.5, Rules{ShortDate: british}, "", SystemTag},
		{custom, "[$-x-sysdate]dddd\\,\\ mmmm\\ dd\\,\\ yyyy", 46383, Rules{ShortDate: british}, "", SystemTag},
		{custom, "[$-x-systime]h:mm:ss\\ AM/PM", 0.5, Rules{}, "", SystemTag},
		{custom, "[$-f800]dddd", 46383, Rules{}, "", SystemTag},
	} {
		f := Read(c.id, c.code)
		got, err := f.Show(nil, c.v, c.rules)
		if c.by == NoViewer {
			if err != nil || string(got) != c.want {
				t.Errorf("format %d %q of %v = %q, %v, want %q", c.id, c.code, c.v, got, err, c.want)
			}
			continue
		}
		var r *Refused
		if !errors.As(err, &r) || r.Viewer != c.by || len(got) != 0 {
			t.Errorf("format %d %q of %v = %q, %v, want it refused as the viewer's", c.id, c.code, c.v, got, err)
		}
		if !f.ByViewer() || !f.IsDate() {
			t.Errorf("format %d %q: ByViewer %v, IsDate %v, want both", c.id, c.code, f.ByViewer(), f.IsDate())
		}
	}
	if f := Read(14, "mm-dd-yy"); f.String() != "built-in format 14" {
		t.Errorf("built-in 14 is named %s", f)
	}
	if f := Read(custom, "mm-dd-yy"); f.String() != `"mm-dd-yy"` || f.ByViewer() {
		t.Errorf("a format of the workbook's own is named %s, by the viewer %v", f, f.ByViewer())
	}
}

func TestAShortDateIsADateAndNoMore(t *testing.T) {
	for _, code := range []string{"", "0.00", "h:mm", "dd/mm/yyyy h:mm", "dd/mm/yyyy;@", "[$-F800]dddd", "# ?/?", "General"} {
		if s, err := NewShortDate(code); err == nil {
			t.Errorf("NewShortDate(%q) = %v, want it refused", code, s)
		}
	}
}

// The built-in formats with no code in every language are refused, by
// their number.
func TestABuiltInFormatTheViewersLanguageDecidesIsRefused(t *testing.T) {
	for id := 0; id < 164; id++ {
		f := Read(id, usual[id])
		_, err := f.Show(nil, 5, Rules{})
		var want string
		switch {
		case id == 14 || id == 22:
			want = "short date"
		case id >= 5 && id <= 8 || id == 42 || id == 44:
			want = "currency"
		case id >= 27 && id <= 36 || id >= 50 && id <= 58:
			want = "language"
		case id == 12 || id == 13:
			want = "a fraction"
		case usual[id] == "":
			want = "no code"
		}
		if want == "" {
			if err != nil {
				t.Errorf("built-in format %d, %q: %v", id, usual[id], err)
			}
			continue
		}
		var r *Refused
		if !errors.As(err, &r) || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), f.String()) {
			t.Errorf("built-in format %d = %v, want it refused saying %q and naming %s", id, err, want, f)
		}
		if id != 12 && id != 13 && f.String() != "built-in format "+itoa(id) {
			t.Errorf("built-in format %d is named %s", id, f)
		}
	}
	// A code the workbook writes beside such an id changes nothing: Excel
	// shows the id by its own settings.
	if _, err := Read(30, `m/d/yy`).Show(nil, 5, Rules{}); err == nil {
		t.Error("built-in format 30 with a code beside it is shown")
	}
	// An id with no meaning of its own takes the code the workbook gives it.
	if got, err := Read(60, "0.0").Show(nil, 5, Rules{}); err != nil || string(got) != "5.0" {
		t.Errorf("format 60 with the code 0.0 = %q, %v", got, err)
	}
}

func itoa(n int) string {
	if n < 10 {
		return string(rune('0' + n))
	}
	return itoa(n/10) + string(rune('0'+n%10))
}

// usual are the codes a format reader gives the built-in ids a styles part
// need not define (ECMA-376 18.8.30, with the United States readings).
var usual = map[int]string{
	0: "General", 1: "0", 2: "0.00", 3: "#,##0", 4: "#,##0.00",
	5: `"$"#,##0_);("$"#,##0)`, 6: `"$"#,##0_);[Red]("$"#,##0)`,
	7: `"$"#,##0.00_);("$"#,##0.00)`, 8: `"$"#,##0.00_);[Red]("$"#,##0.00)`,
	9: "0%", 10: "0.00%", 11: "0.00E+00", 12: "# ?/?", 13: "# ??/??",
	14: "mm-dd-yy", 15: "d-mmm-yy", 16: "d-mmm", 17: "mmm-yy", 18: "h:mm AM/PM",
	19: "h:mm:ss AM/PM", 20: "h:mm", 21: "h:mm:ss", 22: "m/d/yy h:mm",
	37: "#,##0 ;(#,##0)", 38: "#,##0 ;[Red](#,##0)", 39: "#,##0.00;(#,##0.00)", 40: "#,##0.00;[Red](#,##0.00)",
	41: `_(* #,##0_);_(* \(#,##0\);_(* "-"_);_(@_)`, 42: `_("$"* #,##0_);_("$"* \(#,##0\);_("$"* "-"_);_(@_)`,
	43: `_(* #,##0.00_);_(* \(#,##0.00\);_(* "-"??_);_(@_)`, 44: `_("$"* #,##0.00_);_("$"* \(#,##0.00\);_("$"* "-"??_);_(@_)`,
	45: "mm:ss", 46: "[h]:mm:ss", 47: "mmss.0", 48: "##0.0E+0", 49: "@",
}

func TestTheBuiltInFormatsOfEveryLanguageAreShown(t *testing.T) {
	for _, c := range []struct {
		id   int
		v    float64
		want string
	}{
		{0, 1200.5, "1200.5"}, {1, 1200.5, "1201"}, {2, 1200.5, "1200.50"}, {3, 1200.5, "1,201"}, {4, 1200.5, "1,200.50"},
		{9, 0.155, "16%"}, {10, 0.155, "15.50%"}, {11, 12345, "1.23E+04"},
		{15, 46383, "27-Dec-26"}, {16, 46383, "27-Dec"}, {17, 46383, "Dec-26"},
		{18, 0.75, "6:00 PM"}, {19, 0.75, "6:00:00 PM"}, {20, 0.75, "18:00"}, {21, 0.75, "18:00:00"},
		{37, -1200.5, "(1,201)"}, {38, 1200.5, "1,201"}, {39, -1200.5, "(1,200.50)"}, {40, 1200.5, "1,200.50"},
		{41, 1200.5, "1,201"}, {41, -1200.5, "(1,201)"}, {41, 0, "-"}, {43, 1200.5, "1,200.50"}, {43, 0, "-"},
		{45, 0.70707, "58:11"}, {46, 3.1875, "76:30:00"}, {47, 0.70707, "5810.8"}, {48, 12345, "12.3E+3"}, {49, 12.5, "12.5"},
	} {
		if got, err := Read(c.id, usual[c.id]).Show(nil, c.v, Rules{}); err != nil || string(got) != c.want {
			t.Errorf("built-in format %d of %v = %q, %v, want %q", c.id, c.v, got, err, c.want)
		}
	}
}

func TestAFormatSaysWhetherItShowsADateOrATime(t *testing.T) {
	for code, want := range map[string]bool{
		"General": false, "GENERAL": false, "0.00": false, "@": false, "": false, "[Red]0": false,
		"\"days\"0": false, "0\\d": false, "0.00E+00": false, "[$USD]0": false, "[$-409]0": false, "0_d": false,
		"dd/mm/yyyy": true, "[h]:mm": true, "[ss]": true, "mmm-yy": true, "[=0]?;hh:mm": true, "h AM/PM": true, "yyyy": true,
		"[$-F800]dddd": true, "[$-40C]d mmmm yyyy": true,
	} {
		if Read(custom, code).IsDate() != want {
			t.Errorf("IsDate of %q = %v", code, !want)
		}
	}
	for id := 0; id < 164; id++ {
		want := id >= 14 && id <= 22 || id >= 27 && id <= 36 || id >= 45 && id <= 47 || id >= 50 && id <= 58
		if Read(id, usual[id]).IsDate() != want {
			t.Errorf("IsDate of built-in format %d = %v", id, !want)
		}
	}
}

func FuzzShow(f *testing.F) {
	for _, c := range shown {
		f.Add(c.code, c.v)
	}
	f.Fuzz(func(t *testing.T, code string, v float64) {
		p := Read(custom, code)
		p.IsDate()
		for _, in1904 := range []bool{false, true} {
			got, err := p.Show(nil, v, Rules{Date1904: in1904})
			if err == nil && strings.Trim(string(got), " ") != string(got) {
				t.Errorf("%q of %v = %q, which is not trimmed", code, v, got)
			}
		}
	})
}

func BenchmarkShow(b *testing.B) {
	for _, c := range []struct {
		code string
		v    float64
	}{
		{"0.00", 1234.565}, {"#,##0.00", 1234567.891}, {"dd/mm/yyyy", 46383}, {"General", 106.83},
		{"General", 106.82999999999998}, {"dd/mm/yyyy hh:mm:ss", 46383.70707},
	} {
		f := Read(custom, c.code)
		b.Run(strings.ReplaceAll(c.code, "/", "-"), func(b *testing.B) {
			b.ReportAllocs()
			buf := make([]byte, 0, 64)
			for b.Loop() {
				buf, _ = f.Show(buf[:0], c.v, Rules{})
			}
		})
	}
}
