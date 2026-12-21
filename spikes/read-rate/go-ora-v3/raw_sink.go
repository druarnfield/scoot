package go_ora

import (
	"fmt"

	oraTypes "github.com/sijms/go-ora/v3/types"
)

// RawSink takes a query's rows as the server sent them, with no value
// decoded and no row kept by the driver. Set one on a connection before a
// query and every row that query fetches goes to it instead of to Next.
type RawSink interface {
	// RawValue is called for every column of every row, in order. b is the
	// value's bytes as Oracle sent them, valid only until the call returns;
	// an empty b is NULL.
	RawValue(col int, b []byte) error
	// RawRepeat is called in place of RawValue when the server did not send
	// the column again: its value is the previous row's.
	RawRepeat(col int) error
	// RawRowEnd is called after a row's last column.
	RawRowEnd() error
}

// SetRawSink sends the rows of the queries that follow to sink; nil puts
// the driver's own decoding back.
func (conn *Connection) SetRawSink(sink RawSink) { conn.rawSink = sink }

// DrainRaw fetches every row not yet fetched into the connection's sink.
func (dataSet *DataSet) DrainRaw() error {
	resultSet := dataSet.currentResultSet()
	if resultSet.parent == nil {
		return nil
	}
	for resultSet.parent.hasMoreRows() {
		if err := resultSet.parent.fetch(resultSet); err != nil {
			return err
		}
	}
	return nil
}

// readRawRow hands one row's columns to the sink as they stand in the
// input buffer.
func (stmt *defaultStmt) readRawRow(sink RawSink) error {
	session := stmt.connection.session
	for index := range stmt.columns {
		col := &stmt.columns[index]
		if !reusableCoder(col.DataType) || col.ArraySize > 0 {
			return fmt.Errorf("column %s: oracle type %d cannot be read raw", col.Name, col.DataType)
		}
		if !col.getDataFromServer {
			if err := sink.RawRepeat(index); err != nil {
				return err
			}
			continue
		}
		var b []byte
		// As BasicRead: nothing is sent for a zero-length CHAR or RAW.
		if !((col.DataType == oraTypes.NCHAR || col.DataType == oraTypes.CHAR || col.DataType == oraTypes.RAW) && col.MaxLen == 0) {
			var err error
			if b, err = session.GetClrView(); err != nil {
				return err
			}
		}
		if err := sink.RawValue(index, b); err != nil {
			return err
		}
	}
	return sink.RawRowEnd()
}
