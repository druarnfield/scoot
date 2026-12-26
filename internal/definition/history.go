package definition

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/druarnfield/scoot/internal/engine"
)

// HistoryFormat is the format scoot writes an entry of the definition history
// in. The exact form of each format, and how an entry of an older one is
// compared, are in docs/maintainers/changing-the-records.md: read it before
// changing anything here. A released format never changes.
const HistoryFormat = 1

// HistoryEntry is what an entry of the definition history holds: a target
// definition, and the source type of each column.
type HistoryEntry struct {
	// Columns are in the target's order.
	Columns []HistoryColumn
	// ClusteredIndex is the key columns of the target's clustered index, in
	// key order. It is nil for a heap, and empty for a clustered index with
	// no key, a columnstore, which scoot never builds.
	ClusteredIndex []string
}

// HistoryColumn is one column of an entry.
type HistoryColumn struct {
	Name string
	// Type is the column's type without a collation.
	Type     string
	Nullable bool
	// Collation is that of a char or varchar column; empty for any other.
	Collation string
	// SourceType is the source type the column came from (Column.SourceType).
	SourceType string
}

// FullType is the column's type as the DDL writes it, its collation included.
func (c HistoryColumn) FullType() string { return collated(c.Type, c.Collation) }

// ForHistory is the entry of a table that has a definition and a clustered
// index with the given key; a nil key is a heap.
func ForHistory(def Definition, key []string) HistoryEntry {
	entry := HistoryEntry{ClusteredIndex: key}
	for _, c := range def.Columns {
		typ, collation := splitCollation(c.Type)
		if collation == "" && codePageString(typ) {
			collation = def.DefaultCollation
		}
		entry.Columns = append(entry.Columns, HistoryColumn{
			Name: c.Name, Type: typ, Nullable: c.Nullable, Collation: collation, SourceType: c.SourceType,
		})
	}
	return entry
}

// KeepSourceTypes gives the columns of these names the source type an earlier
// entry has for them: they were taken from the target, and no source said a
// type for them this time.
func (e HistoryEntry) KeepSourceTypes(from HistoryEntry, names []string) {
	for _, name := range names {
		if was, now := from.column(name), e.column(name); was != nil && now != nil {
			now.SourceType = was.SourceType
		}
	}
}

// historyDocument1 is a document of format 1. A key that may be left out is
// left out when there is nothing to say. A pointer tells a missing key from
// an empty value.
type historyDocument1 struct {
	Columns        []historyColumn1 `json:"columns"`
	ClusteredIndex []string         `json:"clustered_index,omitzero"`
}

type historyColumn1 struct {
	Name       *string `json:"name"`
	Type       *string `json:"type"`
	Nullable   *bool   `json:"nullable"`
	Collation  string  `json:"collation,omitempty"`
	SourceType string  `json:"source_type,omitempty"`
}

// Document is the entry as a document of HistoryFormat.
func (e HistoryEntry) Document() (string, error) {
	doc := historyDocument1{ClusteredIndex: e.ClusteredIndex}
	for _, c := range e.Columns {
		doc.Columns = append(doc.Columns, historyColumn1{
			Name: &c.Name, Type: &c.Type, Nullable: &c.Nullable, Collation: c.Collation, SourceType: c.SourceType,
		})
	}
	text, err := json.Marshal(doc)
	return string(text), err
}

// ReadHistoryEntry reads a document of a format. The error says why it cannot
// be read: the format is not one this engine knows, or the document is not of
// that format.
func ReadHistoryEntry(format int64, document string) (HistoryEntry, error) {
	switch format {
	case 1:
		return readHistoryDocument1(document)
	}
	return HistoryEntry{}, fmt.Errorf("it is in format %d, which this engine does not know", format)
}

func readHistoryDocument1(document string) (HistoryEntry, error) {
	var doc historyDocument1
	decoder := json.NewDecoder(strings.NewReader(document))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(&doc)
	if err == nil {
		if _, more := decoder.Token(); !errors.Is(more, io.EOF) {
			err = errors.New("something follows the document")
		}
	}
	if err != nil {
		return HistoryEntry{}, fmt.Errorf("its document is not the JSON of format 1: %w", err)
	}
	if len(doc.Columns) == 0 {
		return HistoryEntry{}, errors.New("its document has no columns")
	}
	entry := HistoryEntry{ClusteredIndex: doc.ClusteredIndex}
	for i, c := range doc.Columns {
		for _, required := range []struct {
			key   string
			there bool
		}{{"name", c.Name != nil}, {"type", c.Type != nil}, {"nullable", c.Nullable != nil}} {
			if !required.there {
				return HistoryEntry{}, fmt.Errorf("column %d of its document has no %s", i+1, required.key)
			}
		}
		entry.Columns = append(entry.Columns, HistoryColumn{
			Name: *c.Name, Type: *c.Type, Nullable: *c.Nullable, Collation: c.Collation, SourceType: c.SourceType,
		})
	}
	return entry, nil
}

// HistoryChange is one difference between two entries. From and To are nil,
// and FromIndex and ToIndex filled, as in a Change.
type HistoryChange struct {
	Change             engine.DefinitionChangeCode
	Column             string
	From, To           *HistoryColumn
	FromIndex, ToIndex []string
}

// CompareHistory lists how an entry differs from the one before it, by the
// rules of Compare and CompareIndex: names match ignoring case, column order
// never counts, and a type spelled another way is the same type. A column
// that differs in its source type alone is a change too. A column has one
// change at most, and its two sides hold everything. The changes are in
// Compare's order, the clustered index's last.
func CompareHistory(from, to HistoryEntry) []HistoryChange {
	var changes []HistoryChange
	for _, c := range to.Columns {
		was := from.column(c.Name)
		change := HistoryChange{Column: c.Name, From: was, To: &c}
		switch {
		case was == nil:
			change.Change = engine.ChangeColumnAdded
		case typeSpelling(was.Type) != typeSpelling(c.Type) || !strings.EqualFold(was.Collation, c.Collation):
			change.Change = engine.ChangeTypeChanged
		case was.Nullable != c.Nullable:
			change.Change = engine.ChangeNullabilityChanged
		case plainSpelling(was.SourceType) != plainSpelling(c.SourceType):
			change.Change = engine.ChangeSourceTypeChanged
		default:
			continue
		}
		changes = append(changes, change)
	}
	for _, c := range from.Columns {
		if to.column(c.Name) == nil {
			changes = append(changes, HistoryChange{Change: engine.ChangeColumnRemoved, Column: c.Name, From: &c})
		}
	}
	if !sameKey(from.ClusteredIndex, to.ClusteredIndex) {
		changes = append(changes, HistoryChange{Change: engine.ChangeClusteredIndexChanged, FromIndex: from.ClusteredIndex, ToIndex: to.ClusteredIndex})
	}
	return changes
}

// column is the entry's column of a name, ignoring case; nil when it has
// none.
func (e HistoryEntry) column(name string) *HistoryColumn {
	for i := range e.Columns {
		if strings.EqualFold(e.Columns[i].Name, name) {
			return &e.Columns[i]
		}
	}
	return nil
}

func sameKey(a, b []string) bool {
	if (a == nil) != (b == nil) || len(a) != len(b) {
		return false
	}
	for i := range a {
		if !strings.EqualFold(a[i], b[i]) {
			return false
		}
	}
	return true
}

// plainSpelling is a type's name with neither case nor white space to tell
// two apart.
func plainSpelling(typ string) string {
	return strings.ToLower(strings.Join(strings.Fields(typ), ""))
}

// typeSpelling is the one spelling of a target type: SQL Server's own where
// T-SQL has several, as for a bare decimal. It is not for a source type, which
// may have the name of a SQL Server type and mean another.
func typeSpelling(typ string) string {
	if t, err := ParseWritableType(typ); err == nil {
		return t.String()
	}
	return plainSpelling(typ)
}
