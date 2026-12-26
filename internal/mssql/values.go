package mssql

import (
	"fmt"
	"time"
)

// The values of a row come as go-mssqldb hands them over: an integer of any
// width as an int64, a bit as a bool, a string as a string, a date and time
// as a time.Time, a float as a float64 and binary as bytes. A Server and a Tx
// give an exact number as the text of its digits and a uniqueidentifier as
// SQL Server writes one; a Session gives both as the driver's bytes. These
// read a value as the type the caller expects; a NULL reads as the zero
// value.

// Int reads an integer column.
func Int(v any) int64 {
	switch v := v.(type) {
	case int64:
		return v
	case int32:
		return int64(v)
	case int16:
		return int64(v)
	case int8:
		return int64(v)
	case uint8:
		return int64(v)
	case int:
		return int64(v)
	case bool:
		if v {
			return 1
		}
	}
	return 0
}

// Float reads a float column.
func Float(v any) float64 {
	f, _ := v.(float64)
	return f
}

// String reads a string column.
func String(v any) string {
	switch v := v.(type) {
	case nil:
		return ""
	case string:
		return v
	case []byte:
		return string(v)
	}
	return fmt.Sprint(v)
}

// Bool reads a bit column.
func Bool(v any) bool {
	if b, ok := v.(bool); ok {
		return b
	}
	return Int(v) != 0
}

// Time reads a date and time column, in UTC.
func Time(v any) time.Time {
	if t, ok := v.(time.Time); ok {
		return t.UTC()
	}
	return time.Time{}
}

// Null reports whether the value is NULL.
func Null(v any) bool { return v == nil }
