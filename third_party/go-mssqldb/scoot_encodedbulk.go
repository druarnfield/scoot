package mssql

import (
	"errors"
	"fmt"
	"strings"
)

// EncodedColumn is one column of a bulk copy whose rows the caller encodes.
type EncodedColumn struct {
	Name         string
	ColumnTypeID uint8 // the table column's own TDS type token
	// How the copy declares the column, and so how its values are encoded:
	// the TDS type token, as in [MS-TDS] 2.2.5.4, the size in bytes (0xffff
	// for a (max) type), the precision and the scale.
	TypeID uint8
	Size   int
	Prec   uint8
	Scale  uint8
}

// StartEncoded starts the copy for rows the caller encodes: it sends INSERT
// BULK, with the copy's Options, and the column metadata. wire, when not nil,
// is called for each column first and may change its TypeID, Size, Prec and
// Scale: the server converts from what is declared to the column's own type.
// It returns the columns as declared, in the order a row must carry them.
//
// WriteEncoded then sends the rows and Done ends the copy, as it does for
// AddRow. To give a copy up, close the connection: Done would commit what
// was sent.
//
// It repeats sendBulkCommand, which has no place to hook into, so that no
// file of upstream's is edited.
func (b *Bulk) StartEncoded(wire func(*EncodedColumn)) ([]EncodedColumn, error) {
	if b.headerSent {
		return nil, errors.New("mssql: the bulk copy has already started")
	}
	if err := b.getMetadata(b.ctx); err != nil {
		return nil, err
	}
	table, err := quoteObjectName(b.tablename)
	if err != nil {
		return nil, err
	}
	b.bulkColumns = make([]columnStruct, 0, len(b.columnsName))
	cols := make([]EncodedColumn, 0, len(b.columnsName))
	decls := make([]string, 0, len(b.columnsName))
	for _, name := range b.columnsName {
		c, err := b.encodedColumn(name)
		if err != nil {
			return nil, err
		}
		col := EncodedColumn{Name: name, ColumnTypeID: c.ti.TypeId, TypeID: c.ti.TypeId, Size: c.ti.Size, Prec: c.ti.Prec, Scale: c.ti.Scale}
		// xml and CLR types cannot be sent as themselves (sendBulkCommand).
		switch c.ti.TypeId {
		case typeXml:
			col.TypeID = typeNVarChar
		case typeUdt:
			col.TypeID = typeBigVarBin
		}
		if wire != nil {
			wire(&col)
		}
		c.ti.TypeId, c.ti.Size, c.ti.Prec, c.ti.Scale = col.TypeID, col.Size, col.Prec, col.Scale
		b.bulkColumns = append(b.bulkColumns, c)
		cols = append(cols, col)
		decls = append(decls, TSQLQuoter{}.ID(name)+" "+makeDecl(c.ti))
	}

	stmt, err := b.cn.prepareContext(b.ctx, fmt.Sprintf("INSERT BULK %s (%s)%s", table, strings.Join(decls, ", "), b.with()))
	if err != nil {
		return nil, err
	}
	if _, err = stmt.ExecContext(b.ctx, nil); err != nil {
		return nil, err
	}
	b.headerSent = true
	b.cn.sess.buf.BeginPacket(packBulkLoadBCP, false)
	return cols, b.WriteEncoded(b.createColMetadata())
}

// WriteEncoded sends rows already encoded, each a ROW token (0xd1) and its
// values in the order and the types StartEncoded returned. A (max) value goes
// with its whole length unsaid (0xfffffffffffffffe) and then in chunks; the
// server refuses one that says it. p may end anywhere, also within a row.
func (b *Bulk) WriteEncoded(p []byte) error {
	if !b.headerSent {
		return errors.New("mssql: the bulk copy has not started")
	}
	_, err := b.cn.sess.buf.Write(p)
	return b.cn.checkBadConn(b.ctx, err, false)
}

func (b *Bulk) encodedColumn(name string) (columnStruct, error) {
	for _, c := range b.metadata {
		if c.ColName == name {
			return c, nil
		}
	}
	return columnStruct{}, fmt.Errorf("column %s does not exist in destination table %s", name, b.tablename)
}

// with is the WITH clause of INSERT BULK for the copy's options.
func (b *Bulk) with() string {
	var opts []string
	add := func(on bool, opt string) {
		if on {
			opts = append(opts, opt)
		}
	}
	o := b.Options
	add(o.CheckConstraints, "CHECK_CONSTRAINTS")
	add(o.FireTriggers, "FIRE_TRIGGERS")
	add(o.KeepNulls, "KEEP_NULLS")
	add(o.KilobytesPerBatch > 0, fmt.Sprintf("KILOBYTES_PER_BATCH = %d", o.KilobytesPerBatch))
	add(o.RowsPerBatch > 0, fmt.Sprintf("ROWS_PER_BATCH = %d", o.RowsPerBatch))
	order := make([]string, len(o.Order))
	for i, entry := range o.Order {
		order[i] = quoteBulkOrder(entry)
	}
	add(len(order) > 0, "ORDER("+strings.Join(order, ",")+")")
	add(o.Tablock, "TABLOCK")
	if len(opts) == 0 {
		return ""
	}
	return " WITH (" + strings.Join(opts, ",") + ")"
}
