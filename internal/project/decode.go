package project

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v4"

	"github.com/druarnfield/scoot/internal/engine"
)

// decoder reads one project file into a schema type and collects every
// problem it meets on the way.
type decoder struct {
	path     string
	problems []engine.Problem
	envVars  []string
}

func (d *decoder) add(pos Pos, format string, args ...any) {
	d.problems = append(d.problems, engine.Problem{
		Path: d.path, Line: pos.Line, Column: pos.Column, Message: fmt.Sprintf(format, args...),
	})
}

func at(n *yaml.Node) Pos { return Pos{Line: n.Line, Column: n.Column} }

// top is where a problem about the whole file is reported.
var top = Pos{Line: 1, Column: 1}

// parse reads the file's one YAML document and returns its top-level
// mapping, or nil when there is none to decode.
func (d *decoder) parse(data []byte) *yaml.Node {
	if !utf8.Valid(data) {
		d.add(top, "the file is not valid UTF-8")
		return nil
	}
	loader, err := yaml.NewLoader(bytes.NewReader(data))
	if err != nil {
		d.syntax(err)
		return nil
	}
	var doc yaml.Node
	switch err := loader.Load(&doc); {
	case err == io.EOF:
		d.add(top, "the file is empty")
		return nil
	case err != nil:
		d.syntax(err)
		return nil
	}
	var second yaml.Node
	switch err := loader.Load(&second); {
	case err == io.EOF:
	case err != nil:
		d.syntax(err)
	default:
		d.add(at(&second), "more than one YAML document; a file holds exactly one")
	}
	if len(doc.Content) != 1 {
		d.add(top, "the file is empty")
		return nil
	}
	root := doc.Content[0]
	d.plain(root)
	if root.Kind != yaml.MappingNode {
		if root.Kind != yaml.AliasNode {
			d.add(at(root), "expected a mapping of keys at the top of the file, found %s", describe(root))
		}
		return nil
	}
	return root
}

func (d *decoder) syntax(err error) {
	var loadErr *yaml.LoadError
	if errors.As(err, &loadErr) {
		pos := Pos{Line: loadErr.Mark.Line, Column: loadErr.Mark.Column}
		if pos.Line == 0 {
			pos = top
		}
		msg := loadErr.Message
		if loadErr.ContextMsg != "" {
			msg = loadErr.ContextMsg + ": " + msg
		}
		d.add(pos, "invalid YAML: %s", msg)
		return
	}
	d.add(top, "invalid YAML: %v", err)
}

// plain walks the node tree and reports everything that is not plain YAML:
// anchors, aliases, merge keys and tags.
func (d *decoder) plain(n *yaml.Node) {
	switch {
	case n.Kind == yaml.AliasNode:
		d.add(at(n), "aliases are not supported (*%s); write the value out", n.Value)
		return
	case n.Tag == "!!merge" && n.Style&yaml.TaggedStyle == 0:
		d.add(at(n), "merge keys are not supported (<<); write the keys out")
	case n.Style&yaml.TaggedStyle != 0:
		d.add(at(n), "tags are not supported (%s)", n.Tag)
	}
	if n.Anchor != "" {
		d.add(at(n), "anchors are not supported (&%s)", n.Anchor)
	}
	for _, child := range n.Content {
		d.plain(child)
	}
}

func isMergeKey(n *yaml.Node) bool {
	return n.Kind == yaml.ScalarNode && n.Tag == "!!merge" && n.Style&yaml.TaggedStyle == 0
}

const quoted = yaml.DoubleQuotedStyle | yaml.SingleQuotedStyle | yaml.LiteralStyle | yaml.FoldedStyle

// isNull reports whether a node is a scalar written as nothing, ~ or null.
func isNull(n *yaml.Node) bool {
	return n.Kind == yaml.ScalarNode && n.Style&quoted == 0 && n.Tag == "!!null"
}

func describe(n *yaml.Node) string {
	switch {
	case n.Kind == yaml.MappingNode:
		return "a mapping"
	case n.Kind == yaml.SequenceNode:
		return "a list"
	case isNull(n):
		return "nothing"
	default:
		return strconv.Quote(n.Value)
	}
}

// pairs calls each for every key of a mapping, after reporting keys that are
// not plain strings and keys given twice. It returns false when the node is
// not a mapping.
func (d *decoder) pairs(n *yaml.Node, each func(key, value *yaml.Node)) {
	first := map[string]int{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		key, value := n.Content[i], n.Content[i+1]
		switch {
		case isMergeKey(key) || key.Kind == yaml.AliasNode:
			continue // reported by plain
		case key.Kind != yaml.ScalarNode:
			d.add(at(key), "a key must be a plain string, found %s", describe(key))
			continue
		}
		if line, dup := first[key.Value]; dup {
			d.add(at(key), "duplicate key %q (first given on line %d)", key.Value, line)
			continue
		}
		first[key.Value] = key.Line
		each(key, value)
	}
}

// decodeStruct reads a mapping into a schema struct. self is where problems
// about the mapping as a whole are reported.
func (d *decoder) decodeStruct(n *yaml.Node, out reflect.Value, self Pos, what string) bool {
	if n.Kind == yaml.AliasNode {
		return false
	}
	if n.Kind != yaml.MappingNode {
		d.add(at(n), "%sexpected a mapping of keys, found %s", what, describe(n))
		return false
	}
	fields := out.FieldByName("Fields").Addr().Interface().(*Fields)
	*fields = Fields{self: self, at: map[string]Pos{}, seen: map[string]bool{}, entries: map[string][]string{}}

	byKey := map[string]int{}
	var required []string
	typ := out.Type()
	for i := 0; i < typ.NumField(); i++ {
		key := typ.Field(i).Tag.Get("yaml")
		if key == "" || key == "-" {
			continue
		}
		byKey[key] = i
		if slices.Contains(strings.Split(typ.Field(i).Tag.Get("scoot"), ","), "required") {
			required = append(required, key)
		}
	}

	d.pairs(n, func(key, value *yaml.Node) {
		i, known := byKey[key.Value]
		if !known {
			d.add(at(key), "unknown key %q", key.Value)
			return
		}
		fields.seen[key.Value] = true
		if d.decodeValue(value, out.Field(i), key.Value, fields) {
			fields.at[key.Value] = at(value)
		}
	})
	for _, key := range required {
		if !fields.seen[key] {
			d.add(self, "%smissing required key %q", what, key)
		}
	}
	return true
}

// nodeDecoder is a schema type that reads itself from a node.
type nodeDecoder interface {
	decodeNode(d *decoder, n *yaml.Node, key string) bool
}

// shortDecoder is an entry of a map that may be written as one string in the
// place of its mapping.
type shortDecoder interface {
	decodeShort(written string, name, value Pos)
}

// decodeValue reads the value of one key by the field's declared type.
func (d *decoder) decodeValue(n *yaml.Node, out reflect.Value, key string, fields *Fields) bool {
	if n.Kind == yaml.AliasNode {
		return false
	}
	if dec, ok := out.Addr().Interface().(nodeDecoder); ok {
		return dec.decodeNode(d, n, key)
	}
	switch out.Kind() {
	case reflect.Pointer:
		entry := reflect.New(out.Type().Elem())
		if !d.decodeStruct(n, entry.Elem(), at(n), key+": ") {
			return false
		}
		out.Set(entry)
		return true
	case reflect.String:
		s, ok := d.str(n, key)
		out.SetString(s)
		return ok
	case reflect.Bool:
		b, ok := d.boolean(n, key)
		out.SetBool(b)
		return ok
	case reflect.Int:
		i, ok := d.integer(n, key)
		out.SetInt(int64(i))
		return ok
	case reflect.Slice:
		if n.Kind != yaml.SequenceNode {
			d.add(at(n), "%s: expected a list, found %s", key, describe(n))
			return false
		}
		ok := true
		items := reflect.MakeSlice(out.Type(), 0, len(n.Content))
		for i, item := range n.Content {
			if item.Kind == yaml.AliasNode {
				ok = false
				continue
			}
			s, itemOK := d.str(item, key)
			ok = ok && itemOK
			items = reflect.Append(items, reflect.ValueOf(s))
			fields.at[fmt.Sprintf("%s[%d]", key, i)] = at(item)
		}
		out.Set(items)
		return ok
	case reflect.Map:
		if n.Kind != yaml.MappingNode {
			d.add(at(n), "%s: expected a mapping of names, found %s", key, describe(n))
			return false
		}
		entries := reflect.MakeMap(out.Type())
		d.pairs(n, func(name, value *yaml.Node) {
			fields.entries[key] = append(fields.entries[key], name.Value)
			if out.Type().Elem().Kind() == reflect.String {
				if value.Kind == yaml.AliasNode {
					return
				}
				if s, ok := d.str(value, key); ok {
					entries.SetMapIndex(reflect.ValueOf(name.Value), reflect.ValueOf(s))
					fields.at[fmt.Sprintf("%s[%s]", key, name.Value)] = at(name)
				}
				return
			}
			entry := reflect.New(out.Type().Elem().Elem())
			if short, ok := entry.Interface().(shortDecoder); ok && value.Kind == yaml.ScalarNode && !isNull(value) {
				short.decodeShort(value.Value, at(name), at(value))
				entries.SetMapIndex(reflect.ValueOf(name.Value), entry)
				return
			}
			if _, ok := entry.Interface().(shortDecoder); ok && isNull(value) {
				// A name with nothing after it is an entry that gives no
				// key: a column of a Parquet file under its file's type.
				value = &yaml.Node{Kind: yaml.MappingNode, Line: value.Line, Column: value.Column}
			}
			if d.decodeStruct(value, entry.Elem(), at(name), name.Value+": ") {
				entries.SetMapIndex(reflect.ValueOf(name.Value), entry)
			}
		})
		out.Set(entries)
		return true
	}
	panic(fmt.Sprintf("project: no decoding for %s (key %s)", out.Type(), key))
}

// A string field keeps any scalar as written: no, 012 and 2024-01-01 are
// strings here.
func (d *decoder) str(n *yaml.Node, key string) (string, bool) {
	if n.Kind != yaml.ScalarNode || isNull(n) {
		d.add(at(n), "%s: expected a string, found %s", key, describe(n))
		return "", false
	}
	return n.Value, true
}

// Booleans are only true and false.
func (d *decoder) boolean(n *yaml.Node, key string) (bool, bool) {
	if n.Kind == yaml.ScalarNode && n.Style&quoted == 0 && (n.Value == "true" || n.Value == "false") {
		return n.Value == "true", true
	}
	d.add(at(n), "%s: expected true or false, found %s", key, describe(n))
	return false, false
}

var wholeNumber = regexp.MustCompile(`^-?(0|[1-9][0-9]*)$`)

func (d *decoder) integer(n *yaml.Node, key string) (int, bool) {
	if n.Kind == yaml.ScalarNode && n.Style&quoted == 0 && wholeNumber.MatchString(n.Value) {
		if i, err := strconv.Atoi(n.Value); err == nil {
			return i, true
		}
	}
	d.add(at(n), "%s: expected a whole number, found %s", key, describe(n))
	return 0, false
}

var envVarName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func (v *Value[T]) decodeNode(d *decoder, n *yaml.Node, key string) bool {
	if n.Kind == yaml.MappingNode {
		return v.decodeRef(d, n, key)
	}
	var ok bool
	switch lit := any(&v.Literal).(type) {
	case *string:
		if n.Kind == yaml.ScalarNode && !isNull(n) {
			*lit, ok = n.Value, true
		} else {
			d.add(at(n), "%s: expected a string or {env: NAME}, found %s", key, describe(n))
		}
	case *int:
		if n.Kind == yaml.ScalarNode {
			*lit, ok = d.integer(n, key)
		} else {
			d.add(at(n), "%s: expected a whole number or {env: NAME}, found %s", key, describe(n))
		}
	case *bool:
		if n.Kind == yaml.ScalarNode {
			*lit, ok = d.boolean(n, key)
		} else {
			d.add(at(n), "%s: expected true, false or {env: NAME}, found %s", key, describe(n))
		}
	}
	if ok {
		v.Pos = at(n)
	}
	return ok
}

// decodeRef reads {env: NAME}.
func (v *Value[T]) decodeRef(d *decoder, n *yaml.Node, key string) bool {
	if len(n.Content) != 2 || n.Content[0].Kind != yaml.ScalarNode || n.Content[0].Value != "env" {
		d.add(at(n), "%s: a mapping here must be {env: NAME}, a reference to one environment variable", key)
		return false
	}
	name := n.Content[1]
	if name.Kind == yaml.AliasNode {
		return false
	}
	if name.Kind != yaml.ScalarNode || !envVarName.MatchString(name.Value) || isNull(name) {
		d.add(at(name), "%s: env must name an environment variable, found %s", key, describe(name))
		return false
	}
	v.Env = name.Value
	v.Pos = at(n)
	d.envVars = append(d.envVars, name.Value)
	return true
}

// decodeFile reads a whole file into a schema struct.
func (d *decoder) decodeFile(data []byte, out any) bool {
	root := d.parse(data)
	if root == nil {
		return false
	}
	return d.decodeStruct(root, reflect.ValueOf(out).Elem(), top, "")
}
