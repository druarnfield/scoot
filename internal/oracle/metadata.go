package oracle

import (
	"context"
	"fmt"
	"strconv"

	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/sqltext"
)

// ErrNoSuchObject is the error for a source object that does not exist or
// that the user cannot see.
type ErrNoSuchObject struct {
	Object string
}

func (e *ErrNoSuchObject) Error() string {
	return fmt.Sprintf("%s does not exist on the source, or the user has no privilege on it; a synonym is not followed, so name the table or view itself", e.Object)
}

// TableColumns reads a table's or view's columns from ALL_TAB_COLUMNS, in
// column order. An object named without a schema is looked for in the
// session's current schema.
func (d *Database) TableColumns(ctx context.Context, object source.OracleObject) ([]source.Column, error) {
	owner := "SYS_CONTEXT('USERENV', 'CURRENT_SCHEMA')"
	if object.Owner != "" {
		owner = sqltext.String(object.Owner)
	}
	// The dictionary's numbers are NUMBER with no precision; they are read
	// as whole numbers here.
	rows, err := d.Query(ctx,
		fmt.Sprintf(`SELECT COLUMN_NAME, DATA_TYPE, DATA_TYPE_OWNER, DATA_LENGTH, CHAR_LENGTH, DATA_PRECISION, DATA_SCALE, NULLABLE
FROM ALL_TAB_COLUMNS WHERE OWNER = %s AND TABLE_NAME = %s ORDER BY COLUMN_ID`, owner, sqltext.String(object.Name)))
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, &ErrNoSuchObject{Object: object.Quoted()}
	}
	columns := make([]source.Column, len(rows))
	for i, row := range rows {
		c := source.Column{Name: text(row[0]), Type: text(row[1]), Nullable: text(row[7]) != "N"}
		// A type with an owner is an object type; XMLTYPE is the one scoot
		// reads, and it is the same type under whichever owner names it.
		if owner := text(row[2]); owner != "" && c.Type != "XMLTYPE" {
			c.Type = owner + "." + c.Type
		}
		switch c.Type {
		case "VARCHAR2", "NVARCHAR2", "CHAR", "NCHAR":
			// The declared length in characters, whether it was declared in
			// bytes or characters.
			c.Length = int(whole(row[4]))
		case "RAW":
			c.Length = int(whole(row[3]))
		}
		c.Precision, c.Scale = int(whole(row[5])), int(whole(row[6]))
		c.Unconstrained = c.Type == "NUMBER" && row[5] == nil && row[6] == nil
		columns[i] = c
	}
	return columns, nil
}

func text(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

// whole is a whole number of the dictionary's, however the driver gives it.
func whole(v any) int64 {
	switch n := v.(type) {
	case int64:
		return n
	case float64:
		return int64(n)
	case string:
		i, _ := strconv.ParseInt(n, 10, 64)
		return i
	}
	return 0
}
