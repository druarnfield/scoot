package pipelinerun

// SliceRows is how many staged rows earn one more load connection.
const SliceRows = 100_000

// slice is a run of staged rows by DuckDB row number: from is included, to
// is not.
type slice struct {
	from, to int64
}

// cut divides a staged extract of the given size into equal slices: one per
// SliceRows rows, and no more than connections. An empty extract has none.
func cut(rows int64, connections int) []slice {
	if rows <= 0 {
		return nil
	}
	n := (rows + SliceRows - 1) / SliceRows
	if connections < 1 {
		connections = 1
	}
	if n > int64(connections) {
		n = int64(connections)
	}
	size, extra := rows/n, rows%n
	slices := make([]slice, 0, n)
	var from int64
	for i := int64(0); i < n; i++ {
		to := from + size
		if i < extra {
			to++
		}
		slices = append(slices, slice{from: from, to: to})
		from = to
	}
	return slices
}
