// Prototype patch for issue #172: the whole of what go-mssqldb lacks for a
// caller that encodes INSERT BULK rows itself. One new file in package mssql,
// nothing else in the driver touched. patch-driver.sh copies it into a copy of
// v1.12.0.
package mssql

import (
	"fmt"
	"strings"
)

// BulkColumn is one column of the copy as the server described it and as the
// driver declared it in the row stream's COLMETADATA.
type BulkColumn struct {
	Name          string
	TypeId        uint8 // the TDS type token the copy declares
	ColumnTypeId  uint8 // the column's own, which StartAs may have been told to change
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

// StartAs is Start with the caller choosing each column's wire type: wire may
// change TypeId, Size, Prec and Scale of a column before INSERT BULK and the column
// metadata are sent (issue #185: char and varchar declared nvarchar). It
// repeats sendBulkCommand's body, which has no place to hook into; a fork
// that edited that function instead would add three lines to it.
func (b *Bulk) StartAs(wire func(*BulkColumn)) ([]BulkColumn, error) {
	ctx := b.ctx
	if err := b.getMetadata(ctx); err != nil {
		return nil, err
	}
	for _, name := range b.columnsName {
		found := false
		for _, m := range b.metadata {
			if m.ColName != name {
				continue
			}
			if m.ti.TypeId == typeXml {
				m.ti.TypeId = typeNVarChar
			}
			if m.ti.TypeId == typeUdt {
				m.ti.TypeId = typeBigVarBin
			}
			b.bulkColumns = append(b.bulkColumns, m)
			found = true
			break
		}
		if !found {
			return nil, fmt.Errorf("column %s does not exist in destination table %s", name, b.tablename)
		}
	}
	cols := make([]BulkColumn, len(b.bulkColumns))
	var defs []string
	q := TSQLQuoter{}
	for i := range b.bulkColumns {
		c := &b.bulkColumns[i]
		cols[i] = BulkColumn{Name: c.ColName, TypeId: c.ti.TypeId, ColumnTypeId: c.ti.TypeId, Size: c.ti.Size, Prec: c.ti.Prec, Scale: c.ti.Scale,
			Flags: c.Flags, LcidAndFlags: c.ti.Collation.LcidAndFlags, CollationSort: c.ti.Collation.SortId}
		if wire != nil {
			wire(&cols[i])
			c.ti.TypeId, c.ti.Size, c.ti.Prec, c.ti.Scale = cols[i].TypeId, cols[i].Size, cols[i].Prec, cols[i].Scale
		}
		defs = append(defs, q.ID(c.ColName)+" "+makeDecl(c.ti))
	}
	var with []string
	if b.Options.CheckConstraints {
		with = append(with, "CHECK_CONSTRAINTS")
	}
	if b.Options.FireTriggers {
		with = append(with, "FIRE_TRIGGERS")
	}
	if b.Options.KeepNulls {
		with = append(with, "KEEP_NULLS")
	}
	if b.Options.Tablock {
		with = append(with, "TABLOCK")
	}
	withPart := ""
	if len(with) > 0 {
		withPart = "WITH (" + strings.Join(with, ",") + ")"
	}
	quoted, err := quoteObjectName(b.tablename)
	if err != nil {
		return nil, err
	}
	stmt, err := b.cn.PrepareContext(ctx, fmt.Sprintf("INSERT BULK %s (%s) %s", quoted, strings.Join(defs, ", "), withPart))
	if err != nil {
		return nil, err
	}
	if _, err = stmt.(*Stmt).ExecContext(ctx, nil); err != nil {
		return nil, err
	}
	b.headerSent = true
	b.cn.sess.buf.BeginPacket(packBulkLoadBCP, false)
	_, err = b.cn.sess.buf.Write(b.createColMetadata())
	return cols, err
}
