package project_test

// What validate takes of a pipeline whose data files load once (file sources
// spec #394, sections 14 and 15; issue #405).

import (
	"strings"
	"testing"
)

func TestAFilePipelineMayAppend(t *testing.T) {
	appends := replaced(t, shareOrders, "strategy: full", "strategy: append")
	wantProblems(t, load(t, share("type: local\nroot: /mnt/sales\n", appends)))

	// So may it replace groups.
	groups := replaced(t, shareOrders, "strategy: full", "strategy: group_replace\ngroup_by: [order_no]")
	wantProblems(t, load(t, share("type: local\nroot: /mnt/sales\n", groups)))

	// The strategy that needs more than the list is refused by name.
	for _, strategy := range []string{"merge"} {
		pipeline := replaced(t, shareOrders, "strategy: full", "strategy: "+strategy)
		wantProblems(t, load(t, share("type: local\nroot: /mnt/sales\n", pipeline)),
			shareOrdersPath+":9: strategy: "+strategy+" is not yet built for a pipeline that reads data files…only full…")
	}
}

// The hash of how a pipeline reads its data files is worked out as its
// comment says, and here by hand:
//
//	printf 'format\tcsv\ncolumn\torder_no\tnvarchar(20)\tnull\ncolumn\tunits\tint\tnull\ncolumn\tnet\tdecimal(18,2)\tnot null\n' | sha256sum
func TestTheHashOfHowFilesAreReadCoversTheFormatAndTheColumns(t *testing.T) {
	reading := func(pipeline string) string {
		t.Helper()
		loaded := load(t, share("type: local\nroot: /mnt/sales\n", pipeline))
		wantProblems(t, loaded)
		for _, p := range loaded.Project.Pipelines {
			if p.Name == "orders" {
				return p.ReadingSHA256()
			}
		}
		t.Fatal("the project has no pipeline orders")
		return ""
	}
	const byHand = "a7e8c6422a31bc4c1414a053e92b7dd088a48f0b5346f2a960d614a90a50b7b3"
	if got := reading(shareOrders); got != byHand {
		t.Errorf("the hash is %s, want %s", got, byHand)
	}
	// What says nothing of how a file is read changes nothing.
	for name, pipeline := range map[string]string{
		"another pattern":  replaced(t, shareOrders, "2026/orders.csv", "2027/orders-*.csv"),
		"another strategy": replaced(t, shareOrders, "strategy: full", "strategy: append"),
		"another target":   replaced(t, shareOrders, "stg.orders", "stg.sales"),
		"a comment":        "# the daily drop\n" + shareOrders,
	} {
		if got := reading(pipeline); got != byHand {
			t.Errorf("%s changes the hash to %s", name, got)
		}
	}
	// What does, changes it.
	for name, pipeline := range map[string]string{
		"another type":        replaced(t, shareOrders, "units: int", "units: bigint"),
		"another nullability": replaced(t, shareOrders, "nullable: false", "nullable: true"),
		"another name":        replaced(t, shareOrders, "order_no:", "order_number:"),
		"another order":       replaced(t, shareOrders, "  order_no: nvarchar(20)\n  units: int\n", "  units: int\n  order_no: nvarchar(20)\n"),
		"a column fewer":      replaced(t, shareOrders, "  units: int\n", ""),
	} {
		if got := reading(pipeline); got == byHand || len(got) != 64 || strings.ToLower(got) != got {
			t.Errorf("%s gives the hash %s; want another, of 64 lower-case characters", name, got)
		}
	}

	// So does every key of the csv block and of an entry, each in its own way.
	block := func(keys string) string { return "csv: {" + keys + "}\n" + shareOrders }
	units := func(keys string) string {
		return replaced(t, shareOrders, "units: int", "units: {type: int, "+keys+"}")
	}
	hashes := map[string]string{byHand: "no key"}
	for _, pipeline := range []string{
		block(`delimiter: ";"`), block("delimiter: tab"), block(`quote: "'"`), block("quote: none"), block(`escape: "^"`),
		"csv: {header_rows: 0}\n" + replaced(t, replaced(t, replaced(t, shareOrders, "order_no: nvarchar(20)", "order_no: {type: nvarchar(20), column: 1}"),
			"units: int", "units: {type: int, column: 2}"), "nullable: false", "nullable: false, column: 3"),
		block("skip_rows: 2"), block("encoding: utf-16"), block("encoding: latin-1"),
		block(`decimal_mark: ","`), block(`thousands_mark: ","`), block("negative: [brackets]"), block(`symbols: ["£"]`),
		block("formats: [d/M/yyyy]"), block("null_words: [n/a]"), block(`null_words: ["n/a", "-"]`),
		units("header: Each"), units("header: [Each, Units]"), units("column: 2"), units("optional: true"),
		units(`decimal_mark: "."`), units(`thousands_mark: ","`), units("negative: [brackets]"), units("symbols: []"), units(`symbols: ["£"]`),
		units("percent: true"), units("duration: hours"),
		replaced(t, shareOrders, "units: int", "units: date"), replaced(t, shareOrders, "units: int", "units: {type: date, formats: [d/M/yyyy]}"),
		replaced(t, shareOrders, "units: int", "units: bit"), replaced(t, shareOrders, "units: int", "units: {type: bit, yes: [ja], no: [nein]}"),
	} {
		got := reading(pipeline)
		if other, taken := hashes[got]; taken {
			t.Errorf("these two give one hash:\n%s\nand\n%s", pipeline, other)
		}
		hashes[got] = pipeline
	}
	// A default that is written out changes nothing.
	for _, pipeline := range []string{
		block(`delimiter: ",", quote: "\"", escape: "\"", header_rows: 1, skip_rows: 0, encoding: utf-8, decimal_mark: ".", symbols: []`),
		units("optional: false, percent: false"),
	} {
		if got := reading(pipeline); got != byHand {
			t.Errorf("the defaults written out change the hash to %s:\n%s", got, pipeline)
		}
	}
	// Each key's line, by hand:
	//
	//	printf 'format\tcsv\nblock\tdelimiter\t"\\t"\nblock\tskip_rows\t2\nblock\tnull_words\t["n/a","-"]\ncolumn\torder_no\tnvarchar(20)\tnull\ncolumn\tunits\tint\tnull\nkey\theader\t["Each"]\nkey\toptional\ttrue\ncolumn\tnet\tdecimal(18,2)\tnot null\n' | sha256sum
	const keysByHand = "34504a34399ecb5296c6921a3b6570ab7ce268e20e149ec24f2699c111053b05"
	keyed := "csv: {delimiter: tab, skip_rows: 2, null_words: [n/a, \"-\"]}\n" + units("header: Each, optional: true")
	if got := reading(keyed); got != keysByHand {
		t.Errorf("with keys the hash is %s, want %s", got, keysByHand)
	}
}
