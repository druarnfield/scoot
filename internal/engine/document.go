package engine

import (
	"encoding/json"
	"reflect"
)

// Document is a result as the JSON document a command prints. Every list
// of it is a list, never null (ADR 0007), whatever the engine left nil: a
// consumer reads a list without first asking whether it is there. The
// result handed over is not changed.
//
// A list whose field is tagged list:"null_when_none" is the exception: null
// says there is none, which the plan document of step 1 says of a heap's
// clustered index and of a definition outside a first run. A document
// printed before ADR 0007's rule was held is not changed under whoever
// reads it. internal/engine/document_test.go names every such field.
func Document(result any) ([]byte, error) {
	if result == nil {
		return json.Marshal(result)
	}
	return json.Marshal(withLists(reflect.ValueOf(result)).Interface())
}

// NullWhenNone is the value of a field's list tag that leaves a list null
// where there is none.
const NullWhenNone = "null_when_none"

var marshaler = reflect.TypeFor[json.Marshaler]()

// withLists is a copy of a value in which no list is nil. A value that
// marshals itself is left as it is.
func withLists(v reflect.Value) reflect.Value {
	kind := v.Type()
	if kind.Implements(marshaler) || !holdsList(kind, nil) {
		return v
	}
	out := reflect.New(kind).Elem()
	out.Set(v)
	switch kind.Kind() {
	case reflect.Pointer, reflect.Interface:
		if v.IsNil() {
			return v
		}
		inner := withLists(v.Elem())
		if kind.Kind() == reflect.Interface {
			out.Set(inner)
			break
		}
		at := reflect.New(kind.Elem())
		at.Elem().Set(inner)
		out.Set(at)
	case reflect.Struct:
		for i := range kind.NumField() {
			field := kind.Field(i)
			if !field.IsExported() || field.Tag.Get("list") == NullWhenNone && v.Field(i).Kind() == reflect.Slice && v.Field(i).IsNil() {
				continue
			}
			out.Field(i).Set(withLists(v.Field(i)))
		}
	case reflect.Slice:
		if kind.Elem().Kind() == reflect.Uint8 {
			return v // bytes are a text
		}
		rows := reflect.MakeSlice(kind, v.Len(), v.Len())
		for i := range v.Len() {
			rows.Index(i).Set(withLists(v.Index(i)))
		}
		out.Set(rows)
	case reflect.Array:
		for i := range v.Len() {
			out.Index(i).Set(withLists(v.Index(i)))
		}
	case reflect.Map:
		if v.IsNil() {
			return v
		}
		copied := reflect.MakeMapWithSize(kind, v.Len())
		for at := v.MapRange(); at.Next(); {
			copied.SetMapIndex(at.Key(), withLists(at.Value()))
		}
		out.Set(copied)
	}
	return out
}

// holdsList says a type may hold a list somewhere in it; a type that may
// not is not copied. An interface may hold anything.
func holdsList(kind reflect.Type, seen map[reflect.Type]bool) bool {
	if seen[kind] {
		return false
	}
	if seen == nil {
		seen = map[reflect.Type]bool{}
	}
	seen[kind] = true
	switch kind.Kind() {
	case reflect.Slice, reflect.Interface:
		return kind.Kind() == reflect.Interface || kind.Elem().Kind() != reflect.Uint8
	case reflect.Pointer, reflect.Array, reflect.Map:
		return holdsList(kind.Elem(), seen)
	case reflect.Struct:
		if kind.Implements(marshaler) {
			return false
		}
		for i := range kind.NumField() {
			if kind.Field(i).IsExported() && holdsList(kind.Field(i).Type, seen) {
				return true
			}
		}
	}
	return false
}
