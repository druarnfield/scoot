package conversion

// Misfits are the values of one column that did not fit, of some of its
// rows: how many, and the first Kept of them in the order they were added.
type Misfits struct {
	Count int64
	First []Misfit
}

// Another is a column of the same declaration that holds no rows and no
// misfits, and shares no memory with this one: for a goroutine that converts
// some of the column's rows while others convert the rest.
func (c *Column) Another() *Column {
	other := *c
	other.ints, other.wide, other.floats, other.bools = nil, nil, nil, nil
	other.arena, other.offsets, other.valid, other.n = nil, []int64{0}, nil, 0
	other.failed, other.failures, other.tries = 0, nil, nil
	return &other
}

// TakeMisfits gives the values that did not fit since NewColumn or the last
// call, and forgets them: those of one batch of rows, when it is called at
// each batch's end.
func (c *Column) TakeMisfits() Misfits {
	taken := Misfits{Count: c.failed, First: c.failures}
	c.failed, c.failures = 0, nil
	return taken
}

// Add adds the values that did not fit of rows that follow, in the file
// set, every row whose misfits m already holds.
func (m *Misfits) Add(next Misfits) {
	m.Count += next.Count
	if room := Kept - len(m.First); room > 0 {
		m.First = append(m.First, next.First[:min(room, len(next.First))]...)
	}
}

// AddMisfits adds values that did not fit, of rows that follow in the file
// set every row whose misfits the column already holds. So a column given
// each batch's misfits in the order of the batches reports the whole file
// set as a column that converted every row itself would.
func (c *Column) AddMisfits(m Misfits) {
	held := Misfits{Count: c.failed, First: c.failures}
	held.Add(m)
	c.failed, c.failures = held.Count, held.First
}
