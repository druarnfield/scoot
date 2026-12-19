package pipelinerun

import (
	"reflect"
	"testing"
)

func TestTheStagedExtractIsCutIntoEqualSlices(t *testing.T) {
	cases := []struct {
		rows        int64
		connections int
		want        []slice
	}{
		{0, 8, nil},
		{1, 8, []slice{{0, 1}}},
		{100_000, 8, []slice{{0, 100_000}}},
		// One row over the boundary earns a second connection.
		{100_001, 8, []slice{{0, 50_001}, {50_001, 100_001}}},
		{250_000, 8, []slice{{0, 83_334}, {83_334, 166_667}, {166_667, 250_000}}},
		// Never more slices than the environment's load_connections.
		{250_000, 2, []slice{{0, 125_000}, {125_000, 250_000}}},
		{5_000_000, 8, []slice{
			{0, 625_000}, {625_000, 1_250_000}, {1_250_000, 1_875_000}, {1_875_000, 2_500_000},
			{2_500_000, 3_125_000}, {3_125_000, 3_750_000}, {3_750_000, 4_375_000}, {4_375_000, 5_000_000},
		}},
		{300_000, 1, []slice{{0, 300_000}}},
	}
	for _, c := range cases {
		if got := cut(c.rows, c.connections); !reflect.DeepEqual(got, c.want) {
			t.Errorf("cut(%d, %d) = %v, want %v", c.rows, c.connections, got, c.want)
		}
	}
}
