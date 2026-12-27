package fileread

import (
	"context"

	"github.com/druarnfield/scoot/internal/duck"
)

// Cut is a read whose CSV files are cut into ranges of a size of the test's
// choosing, so that a range starts wherever the test wants one.
type Cut struct {
	Read
	size int
}

// CutAt is a read with ranges of size bytes.
func CutAt(r Read, size int) Cut { return Cut{r, size} }

// Into reads as Read.Into does. One at a time: the size is the package's.
func (c Cut) Into(ctx context.Context, db *duck.DB, duckTable string) (int64, error) {
	defer func(was int) { rangeBytes = was }(rangeBytes)
	rangeBytes = c.size
	return c.Read.Into(ctx, db, duckTable)
}

// FirstRecordWidth is how many fields the first record of a CSV data file
// has, as the reader counts them.
func FirstRecordWidth(file DataFile, written CSVKeys) (int, error) {
	written = written.filled()
	in, err := openText(file, written.Encoding)
	if err != nil {
		return 0, err
	}
	defer in.close()
	head := &start{ctx: context.Background(), in: in, tokens: tokenizer{notation: notationOf(written)}}
	if err := head.skip(written.SkipRows); err != nil {
		return 0, err
	}
	first, err := head.first()
	return len(first), err
}
