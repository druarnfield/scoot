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

	// The strategies that need more than the list are refused by name.
	for _, strategy := range []string{"merge", "group_replace"} {
		pipeline := replaced(t, shareOrders, "strategy: full", "strategy: "+strategy)
		wantProblems(t, load(t, share("type: local\nroot: /mnt/sales\n", pipeline)),
			shareOrdersPath+":9: strategy: "+strategy+" is not yet built for a pipeline that reads data files…only full and append")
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
}
