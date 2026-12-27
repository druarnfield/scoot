package project_test

// What validate takes of a merge over a file set (file sources spec #394,
// sections 6 and 15; ADR 0022; issue #406).

import "testing"

func TestAFilePipelineMayMerge(t *testing.T) {
	const columns = "  changed_on: date\n  month: {type: date, format: yyyy-MM}\n  source_file: {from: file_name}\n  source_row: {from: row_number}\n"
	for name, tc := range map[string]struct {
		strategy string
		want     []string
	}{
		"a key of the data":                      {"strategy: merge\nkey: [order_no]\n", nil},
		"a key of two file columns":              {"strategy: merge\nkey: [source_file, source_row]\n", nil},
		"a watermark that is a column of a file": {"strategy: merge\nkey: [order_no]\nwatermark: changed_on\n", nil},
		"the newest row by a name part":          {"strategy: merge\nkey: [order_no]\nwatermark: month\nduplicate_keys: newest\n", nil},
		"the later read wins":                    {"strategy: merge\nkey: [order_no]\nwatermark: month\nduplicate_keys: fail\n", nil},

		"no key": {
			"strategy: merge\n",
			[]string{":5: strategy: merge needs key, the list of key columns"},
		},
		"the newest row and no watermark": {
			"strategy: merge\nkey: [order_no]\nduplicate_keys: newest\n",
			[]string{":7: duplicate_keys: newest needs watermark: the newest row of a key is the one with the greatest watermark"},
		},
		"an overlap": {
			"strategy: merge\nkey: [order_no]\nwatermark: changed_on\noverlap: 2 days\n",
			[]string{":8: overlap: a pipeline that reads data files takes no overlap: its watermark is only the age of a row and limits nothing, so there is nothing to count back from"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			pipeline := replaced(t, byMonth(t, columns), "strategy: full\n", tc.strategy)
			var want []string
			for _, w := range tc.want {
				want = append(want, shareOrdersPath+w)
			}
			wantProblems(t, load(t, share(patternShare, pipeline)), want...)
		})
	}
}
