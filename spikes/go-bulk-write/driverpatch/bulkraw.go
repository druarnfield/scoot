// Prototype patch for issue #172: the whole of what go-mssqldb lacks for a
// caller that encodes INSERT BULK rows itself. One new file in package mssql,
// nothing else in the driver touched. patch-driver.sh copies it into a copy of
// v1.12.0.
package mssql

// BulkColumn is one column of the copy as the server described it and as the
// driver declared it in the row stream's COLMETADATA.
type BulkColumn struct {
	Name          string
	TypeId        uint8 // the TDS type token
	Size          int
	Prec, Scale   uint8
	Flags         uint16
	LcidAndFlags  uint32 // collation, for char and varchar
	CollationSort uint8
}

// Start sends INSERT BULK and the column metadata, and returns the columns in
// the order rows must carry them.
func (b *Bulk) Start() ([]BulkColumn, error) {
	if !b.headerSent {
		if err := b.sendBulkCommand(b.ctx); err != nil {
			return nil, err
		}
	}
	cols := make([]BulkColumn, len(b.bulkColumns))
	for i, c := range b.bulkColumns {
		cols[i] = BulkColumn{Name: c.ColName, TypeId: c.ti.TypeId, Size: c.ti.Size, Prec: c.ti.Prec, Scale: c.ti.Scale,
			Flags: c.Flags, LcidAndFlags: c.ti.Collation.LcidAndFlags, CollationSort: c.ti.Collation.SortId}
	}
	return cols, nil
}

// WriteRows sends already encoded ROW tokens. Done ends the copy as usual.
func (b *Bulk) WriteRows(p []byte, rows int) error {
	_, err := b.cn.sess.buf.Write(p)
	b.numRows += rows
	return err
}
