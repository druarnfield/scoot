package main

/*
#include <stdint.h>

// The three DuckDB C API calls this needs, declared here so the spike does
// not need the binding's include path. They link from the binding's library.
typedef struct _duckdb_vector { void *internal_ptr; } *duckdb_vector;
extern void duckdb_unsafe_vector_assign_string_element_len(duckdb_vector vector, uint64_t index, const char *str, uint64_t str_len);
extern void duckdb_vector_ensure_validity_writable(duckdb_vector vector);
extern uint64_t *duckdb_vector_get_validity(duckdb_vector vector);

// rr_assign writes n packed values into a VARCHAR or BLOB vector: row r is
// buf[end[r-1]:end[r]], or NULL where null[r] is set.
static void rr_assign(void *vec, uint64_t n, const char *buf, const uint32_t *end, const uint8_t *null) {
	duckdb_vector v = (duckdb_vector)vec;
	uint64_t *validity = 0;
	uint32_t start = 0;
	for (uint64_t r = 0; r < n; r++) {
		if (null[r]) {
			if (!validity) {
				duckdb_vector_ensure_validity_writable(v);
				validity = duckdb_vector_get_validity(v);
			}
			validity[r / 64] &= ~((uint64_t)1 << (r % 64));
		} else {
			duckdb_unsafe_vector_assign_string_element_len(v, r, buf + start, end[r] - start);
		}
		start = end[r];
	}
}
*/
import "C"

import (
	"errors"
	"reflect"
	"unicode/utf8"
	"unsafe"

	"github.com/duckdb/duckdb-go/v2"
)

// bulk is whether a packed column goes to DuckDB in one call (ticket #193).
var bulk bool

// The binding gives no public way to the C vector behind a chunk's column,
// so the spike reads its unexported field: Vector.v.vec.Ptr. A build would
// need a small addition to the binding in place of this.
var vecHandle, vecPtr uintptr

func init() {
	t := reflect.TypeOf(duckdb.Vector{})
	v, ok := t.FieldByName("v")
	if !ok {
		panic("duckdb.Vector has no field v")
	}
	vec, ok := v.Type.Elem().FieldByName("vec")
	if !ok {
		panic("duckdb's vector has no field vec")
	}
	vecHandle, vecPtr = v.Offset, vec.Offset
}

// assignPacked writes a packed column's first n rows to the chunk's column.
func assignPacked(chunk *duckdb.DataChunk, c int, col *column, n int, text bool) error {
	if n == 0 {
		return nil
	}
	if text && !ascii(col.buf) {
		// DuckDB copies the bytes unchecked; a VARCHAR must be UTF-8.
		for r := 0; r < n; r++ {
			if !col.null[r] && !utf8.Valid(col.span(r)) {
				return errors.New("a string that is not UTF-8")
			}
		}
	}
	v, err := chunk.GetVector(c)
	if err != nil {
		return err
	}
	inner := *(*unsafe.Pointer)(unsafe.Add(unsafe.Pointer(&v), vecHandle))
	handle := *(*unsafe.Pointer)(unsafe.Add(inner, vecPtr))
	C.rr_assign(handle, C.uint64_t(n), (*C.char)(unsafe.Pointer(unsafe.SliceData(col.buf))),
		(*C.uint32_t)(unsafe.Pointer(&col.end[0])), (*C.uint8_t)(unsafe.Pointer(&col.null[0])))
	return nil
}

func ascii(b []byte) bool {
	var or byte
	for _, x := range b {
		or |= x
	}
	return or < 0x80
}
