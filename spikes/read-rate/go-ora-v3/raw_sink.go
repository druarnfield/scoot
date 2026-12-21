package go_ora

import (
	"context"
	"database/sql/driver"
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

// RawDriverSink is a RawSink that also takes the columns the driver cannot
// hand over as bytes: a LOB, JSON, a ROWID. Without it a query with such a
// column fails. Those columns get no RawValue or RawRepeat call.
type RawDriverSink interface {
	RawSink
	// DriverValue is called once the rows of a fetch have all been given,
	// for each such column of each of those rows: row counts from the
	// fetch's first row, and v is what the driver's own Next would give. A
	// LOB longer than what came with its row is read from the server first,
	// which cannot happen while the rows are still being read.
	DriverValue(row, col int, v driver.Value) error
}

// RawColumn describes a result column for a sink's decoders.
type RawColumn struct {
	Name        string
	DataType    uint16 // Oracle's type code, as in go-ora's types package
	TypeName    string // as ColumnTypeDatabaseTypeName
	Precision   int
	Scale       int
	MaxLen      int64
	CharsetID   int
	CharsetForm int  // 1 the database character set, 2 the national one
	Raw         bool // given to RawValue; otherwise to DriverValue
}

// RawColumns describes the query's result columns.
func (dataSet *DataSet) RawColumns() []RawColumn {
	resultSet := dataSet.currentResultSet()
	if resultSet.cols == nil {
		return nil
	}
	out := make([]RawColumn, len(*resultSet.cols))
	for i := range *resultSet.cols {
		col := &(*resultSet.cols)[i]
		out[i] = RawColumn{Name: col.Name, DataType: col.DataType, TypeName: dataSet.ColumnTypeDatabaseTypeName(i),
			Precision: int(col.Precision), Scale: int(int8(col.Scale)), MaxLen: col.MaxLen,
			CharsetID: col.CharsetID, CharsetForm: col.CharsetForm, Raw: rawReadable(col)}
	}
	return out
}

// rawReadable says whether a column's value is on the wire as one
// length-prefixed run of bytes, which is what a sink's RawValue takes.
func rawReadable(col *ParameterInfo) bool {
	if col.ArraySize > 0 {
		return false
	}
	switch col.DataType {
	case 0, oraTypes.LONG, oraTypes.LongRaw, oraTypes.LongVarChar, oraTypes.LongVarRaw,
		oraTypes.TimeStampTZ_DTY, oraTypes.TIMESTAMPTZ,
		oraTypes.INTERVALYM_DTY, oraTypes.INTERVALDS_DTY, oraTypes.IntervalYM, oraTypes.IntervalDS,
		oraTypes.BOOLEAN:
		return true
	}
	return reusableCoder(col.DataType)
}

// readRawRow hands one row's columns to the sink as they stand in the
// input buffer.
func (stmt *defaultStmt) readRawRow(sink RawSink) error {
	session := stmt.connection.session
	var pending Row
	for index := range stmt.columns {
		col := &stmt.columns[index]
		if !rawReadable(col) {
			if _, ok := sink.(RawDriverSink); !ok {
				return fmt.Errorf("column %s: oracle type %d cannot be read raw", col.Name, col.DataType)
			}
			if col.getDataFromServer {
				if err := stmt.calculateColumnValue(col, false); err != nil {
					return err
				}
			}
			if pending == nil {
				pending = make(Row, len(stmt.columns))
			}
			pending[index] = col.oPrimValue
			continue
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
		if col.isLongType() {
			// As the driver's own read: two numbers follow a LONG.
			for i := 0; i < 2; i++ {
				if _, err := session.GetInt(4, true, true); err != nil {
					return err
				}
			}
		}
	}
	if pending != nil {
		stmt.rawPending = append(stmt.rawPending, pending)
	}
	return sink.RawRowEnd()
}

// flushRawPending gives a RawDriverSink the driver-read columns of the rows
// read since the last call, each finished as the driver's own rows are.
func (stmt *defaultStmt) flushRawPending(sink RawSink) error {
	rows := stmt.rawPending
	stmt.rawPending = nil
	if err := stmt.decodePrim(&ResultSet{rows: rows}); err != nil {
		return err
	}
	ds := sink.(RawDriverSink)
	for r, row := range rows {
		for c := range stmt.columns {
			if rawReadable(&stmt.columns[c]) {
				continue
			}
			if err := ds.DriverValue(r, c, row[c]); err != nil {
				return err
			}
		}
	}
	return nil
}

// DrainRawContext is DrainRaw of a query on this connection that a done
// context interrupts, as it interrupts the query itself.
func (conn *Connection) DrainRawContext(ctx context.Context, dataSet *DataSet) error {
	done := conn.session.StartContext(ctx)
	defer conn.session.EndContext(done)
	return dataSet.DrainRaw()
}
