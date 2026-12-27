// Command arrowfiles writes small Parquet files that DuckDB did not write,
// with Apache Arrow's Go library, whose columns cover the types Parquet has.
// It is a module of its own, so that the library does not become a direct
// need of scoot's go.mod. It uses the library's low-level writer, because the
// Arrow-record writer needs modules that were not on the machine.
// Throwaway, for docs/research/csv-parquet-declared-reads.md.
//
//	GOPROXY=off go run . ../declared/files
package main

import (
	"encoding/binary"
	"math/big"
	"os"
	"path/filepath"

	"github.com/apache/arrow-go/v18/parquet"
	"github.com/apache/arrow-go/v18/parquet/file"
	"github.com/apache/arrow-go/v18/parquet/schema"
)

type column struct {
	name    string
	phys    parquet.Type
	length  int
	logical schema.LogicalType
	value   any
}

const (
	// 1 July 2026, 12:00:00, in seconds from 1970 and as a Julian day.
	noon   = int64(1782907200)
	julian = uint32(2461223)
)

func dec(p, s int32) schema.LogicalType { return schema.NewDecimalLogicalType(p, s) }

// fixed writes a decimal's unscaled number big-endian, in n bytes.
func fixed(digits string, n int) parquet.FixedLenByteArray {
	v, ok := new(big.Int).SetString(digits, 10)
	if !ok {
		panic(digits)
	}
	return v.FillBytes(make([]byte, n))
}

func main() {
	t := parquet.Types
	ms, us, ns := schema.TimeUnitMillis, schema.TimeUnitMicros, schema.TimeUnitNanos
	none := schema.LogicalType(schema.NoLogicalType{})
	in := schema.NewIntLogicalType
	stamp, clock := schema.NewTimestampLogicalType, schema.NewTimeLogicalType
	var int96 parquet.Int96
	binary.LittleEndian.PutUint64(int96[:8], uint64(12*3600)*1e9)
	binary.LittleEndian.PutUint32(int96[8:], julian)

	cols := []column{
		{"bool", t.Boolean, 0, none, true},
		{"int8", t.Int32, 0, in(8, true), int32(-8)},
		{"int16", t.Int32, 0, in(16, true), int32(-16)},
		{"int32", t.Int32, 0, in(32, true), int32(-32)},
		{"int32_plain", t.Int32, 0, none, int32(-32)},
		{"int64", t.Int64, 0, in(64, true), int64(-64)},
		{"int64_plain", t.Int64, 0, none, int64(-64)},
		{"uint8", t.Int32, 0, in(8, false), int32(255)},
		{"uint16", t.Int32, 0, in(16, false), int32(65535)},
		{"uint32", t.Int32, 0, in(32, false), int32(-1)},
		{"uint64", t.Int64, 0, in(64, false), int64(-1)},
		{"float16", t.FixedLenByteArray, 2, schema.Float16LogicalType{}, parquet.FixedLenByteArray{0x00, 0x3e}},
		{"float", t.Float, 0, none, float32(1.5)},
		{"double", t.Double, 0, none, 1.5},
		{"dec_4_1_int32", t.Int32, 0, dec(4, 1), int32(1234)},
		{"dec_18_4_int64", t.Int64, 0, dec(18, 4), int64(123456789012345678)},
		{"dec_18_4_fixed", t.FixedLenByteArray, 8, dec(18, 4), fixed("123456789012345678", 8)},
		{"dec_18_4_bytes", t.ByteArray, 0, dec(18, 4), parquet.ByteArray(fixed("123456789012345678", 8))},
		{"dec_38_10_fixed", t.FixedLenByteArray, 16, dec(38, 10), fixed("12345678901234567890123456780123456789", 16)},
		{"dec_50_2_fixed", t.FixedLenByteArray, 21, dec(50, 2), fixed("12345678901234567890123456789012345678901234567825", 21)},
		{"date", t.Int32, 0, schema.DateLogicalType{}, int32(noon / 86400)},
		{"time_ms", t.Int32, 0, clock(false, ms), int32(45296789)},
		{"time_us", t.Int64, 0, clock(false, us), int64(45296789012)},
		{"time_ns", t.Int64, 0, clock(false, ns), int64(45296789012345)},
		{"time_us_utc", t.Int64, 0, clock(true, us), int64(45296789012)},
		{"ts_ms", t.Int64, 0, stamp(false, ms), noon * 1e3},
		{"ts_us", t.Int64, 0, stamp(false, us), noon * 1e6},
		{"ts_ns", t.Int64, 0, stamp(false, ns), noon*1e9 + 123456789},
		{"ts_ms_utc", t.Int64, 0, stamp(true, ms), noon * 1e3},
		{"ts_us_utc", t.Int64, 0, stamp(true, us), noon * 1e6},
		{"ts_ns_utc", t.Int64, 0, stamp(true, ns), noon*1e9 + 123456789},
		{"ts_int96", t.Int96, 0, none, int96},
		{"interval", t.FixedLenByteArray, 12, schema.IntervalLogicalType{}, parquet.FixedLenByteArray{1, 0, 0, 0, 2, 0, 0, 0, 232, 3, 0, 0}},
		{"string", t.ByteArray, 0, schema.StringLogicalType{}, parquet.ByteArray("text")},
		{"enum", t.ByteArray, 0, schema.EnumLogicalType{}, parquet.ByteArray("text")},
		{"json", t.ByteArray, 0, schema.JSONLogicalType{}, parquet.ByteArray(`{"a":1}`)},
		{"bytes_unmarked", t.ByteArray, 0, none, parquet.ByteArray("text")},
		{"fixed_unmarked", t.FixedLenByteArray, 4, none, parquet.FixedLenByteArray{0, 1, 2, 255}},
		{"uuid", t.FixedLenByteArray, 16, schema.UUIDLogicalType{}, parquet.FixedLenByteArray("0123456789abcdef")},
	}
	write("arrow_types.parquet", cols)
	// On its own, because DuckDB refuses the whole file for it.
	write("arrow_bson.parquet", []column{{"bson", t.ByteArray, 0, schema.BSONLogicalType{}, parquet.ByteArray("\x05\x00\x00\x00\x00")}})
}

func write(name string, cols []column) {
	fields := schema.FieldList{schema.NewInt64Node("required_id", parquet.Repetitions.Required, -1)}
	for _, c := range cols {
		n, err := schema.NewPrimitiveNodeLogical(c.name, parquet.Repetitions.Optional, c.logical, c.phys, c.length, -1)
		check(c.name, err)
		fields = append(fields, n)
	}
	root, err := schema.NewGroupNode("schema", parquet.Repetitions.Required, fields, -1)
	check("schema", err)
	f, err := os.Create(filepath.Join(os.Args[1], name))
	check("create", err)
	w := file.NewParquetWriter(f, root, file.WithWriterProps(parquet.NewWriterProperties(parquet.WithVersion(parquet.V2_LATEST))))
	rows := w.AppendRowGroup()

	// Two records: every column filled, then every OPTIONAL one NULL.
	id, err := rows.NextColumn()
	check("required_id", err)
	_, err = id.(*file.Int64ColumnChunkWriter).WriteBatch([]int64{1, 2}, nil, nil)
	check("required_id", err)
	check("required_id", id.Close())
	def := []int16{1, 0}
	for _, c := range cols {
		cw, err := rows.NextColumn()
		check(c.name, err)
		switch v := c.value.(type) {
		case bool:
			_, err = cw.(*file.BooleanColumnChunkWriter).WriteBatch([]bool{v}, def, nil)
		case int32:
			_, err = cw.(*file.Int32ColumnChunkWriter).WriteBatch([]int32{v}, def, nil)
		case int64:
			_, err = cw.(*file.Int64ColumnChunkWriter).WriteBatch([]int64{v}, def, nil)
		case float32:
			_, err = cw.(*file.Float32ColumnChunkWriter).WriteBatch([]float32{v}, def, nil)
		case float64:
			_, err = cw.(*file.Float64ColumnChunkWriter).WriteBatch([]float64{v}, def, nil)
		case parquet.Int96:
			_, err = cw.(*file.Int96ColumnChunkWriter).WriteBatch([]parquet.Int96{v}, def, nil)
		case parquet.ByteArray:
			_, err = cw.(*file.ByteArrayColumnChunkWriter).WriteBatch([]parquet.ByteArray{v}, def, nil)
		case parquet.FixedLenByteArray:
			_, err = cw.(*file.FixedLenByteArrayColumnChunkWriter).WriteBatch([]parquet.FixedLenByteArray{v}, def, nil)
		default:
			panic(c.name)
		}
		check(c.name, err)
		check(c.name, cw.Close())
	}
	check("row group", rows.Close())
	check("file", w.Close())
}

func check(what string, err error) {
	if err != nil {
		panic(what + ": " + err.Error())
	}
}
