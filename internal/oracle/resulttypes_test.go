package oracle_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"

	go_ora "github.com/sijms/go-ora/v3"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/testdb"
)

// undeclared is the precision and the scale go-ora reports of a NUMBER that
// declares neither.
const undeclared = math.MaxInt64

// resultTypeCase is one result column of an Oracle query: what it is on
// Oracle, what go-ora reports of it and the DuckDB type it is staged as.
type resultTypeCase struct {
	// column is the declared type of a table's column, selected as it is;
	// expr, in its place, an expression over a table with the columns of
	// resultTypeBase.
	column, expr string
	// reports, precision and scale are what go-ora says of the column.
	reports          string
	precision, scale int64
	// duckType is the DuckDB type, or empty for a type that is refused.
	duckType string
	// extension is what oracle_scanner answers where that is not duckType:
	// a DuckDB type, or a part of its error. It goes with the extension.
	extension string
	// since is the first Oracle release that has the type, when that is
	// after 21.
	since int
}

const resultTypeBase = "I10 NUMBER(10), N9_2 NUMBER(9,2), D DATE, F FLOAT"

// resultTypeCases has a case for every row of the table "a `query`
// pipeline" of the Go drivers spec (#209, change 4), and for the edges of
// its three NUMBER(p,s) rows.
var resultTypeCases = []resultTypeCase{
	// Text.
	{column: "VARCHAR2(20 BYTE)", reports: "VARCHAR2", duckType: "VARCHAR"},
	{column: "VARCHAR2(4000)", reports: "VARCHAR2", duckType: "VARCHAR"},
	{column: "NVARCHAR2(10)", reports: "NVARCHAR2", duckType: "VARCHAR"},
	{column: "CHAR(10)", reports: "CHAR", duckType: "VARCHAR"},
	{column: "NCHAR(5)", reports: "NCHAR", duckType: "VARCHAR"},
	{column: "CLOB", reports: "NCLOB", duckType: "VARCHAR"},
	{column: "NCLOB", reports: "NCLOB", duckType: "VARCHAR"},
	{column: "LONG", reports: "LONG", duckType: "VARCHAR"},
	{column: "ROWID", reports: "ROWID", duckType: "VARCHAR"},
	{column: "UROWID", reports: "UROWID", duckType: "VARCHAR"},
	{expr: "TO_CHAR(D, 'YYYY')", reports: "VARCHAR2", duckType: "VARCHAR"},
	{expr: "NULL", reports: "VARCHAR2", duckType: "VARCHAR"},
	{expr: "'x'", reports: "CHAR", duckType: "VARCHAR"},
	{column: "JSON", reports: "JSON", duckType: "JSON"},

	// NUMBER: what Oracle computes (precision and scale both zero), and what
	// declares no precision. Inside the query that describes it an aggregate
	// is reported as undeclared; selected directly it is both zero.
	{expr: "COUNT(*)", reports: "NUMBER", precision: undeclared, scale: undeclared, duckType: "DECIMAL(38,10)"},
	{expr: "SUM(I10)", reports: "NUMBER", precision: undeclared, scale: undeclared, duckType: "DECIMAL(38,10)"},
	{expr: "AVG(N9_2)", reports: "NUMBER", precision: undeclared, scale: undeclared, duckType: "DECIMAL(38,10)"},
	{expr: "I10 + 0.5", reports: "NUMBER", duckType: "DECIMAL(38,10)"},
	{expr: "I10 + I10", reports: "NUMBER", duckType: "DECIMAL(38,10)"},
	{column: "NUMBER", reports: "NUMBER", precision: undeclared, scale: undeclared, duckType: "DECIMAL(38,10)"},
	{expr: "1/3", reports: "NUMBER", precision: undeclared, scale: undeclared, duckType: "DECIMAL(38,10)"},

	{expr: "ROUND(N9_2, 1)", reports: "NUMBER", duckType: "DECIMAL(38,10)"},
	{expr: "N9_2 * 2", reports: "NUMBER", duckType: "DECIMAL(38,10)"},
	{expr: "NVL(N9_2, 0)", reports: "NUMBER", duckType: "DECIMAL(38,10)"},
	{expr: "MAX(N9_2)", reports: "NUMBER", precision: undeclared, scale: undeclared, duckType: "DECIMAL(38,10)"},
	{expr: "CASE WHEN I10 > 0 THEN N9_2 END", reports: "NUMBER", precision: 9, scale: 2, duckType: "DECIMAL(9,2)"},
	{expr: "CAST(I10 AS INTEGER)", reports: "NUMBER", precision: 38, duckType: "DECIMAL(38,0)"},
	{expr: "1", reports: "NUMBER", precision: undeclared, scale: undeclared, duckType: "DECIMAL(38,10)"},

	// NUMBER(p,s) with no fraction.
	{column: "NUMBER(1)", reports: "NUMBER", precision: 1, duckType: "BIGINT"},
	{column: "NUMBER(10)", reports: "NUMBER", precision: 10, duckType: "BIGINT"},
	{column: "NUMBER(18)", reports: "NUMBER", precision: 18, duckType: "BIGINT"},
	{column: "NUMBER(19)", reports: "NUMBER", precision: 19, duckType: "DECIMAL(19,0)"},
	{column: "NUMBER(38)", reports: "NUMBER", precision: 38, duckType: "DECIMAL(38,0)"},
	{column: "INTEGER", reports: "NUMBER", precision: 38, duckType: "DECIMAL(38,0)"},
	{column: "NUMBER(5,-1)", reports: "NUMBER", precision: 5, scale: -1, duckType: "BIGINT"},
	{column: "NUMBER(10,-2)", reports: "NUMBER", precision: 10, scale: -2, duckType: "BIGINT"},
	{column: "NUMBER(16,-2)", reports: "NUMBER", precision: 16, scale: -2, duckType: "BIGINT"},
	{column: "NUMBER(17,-2)", reports: "NUMBER", precision: 17, scale: -2, duckType: "DECIMAL(19,0)"},
	{column: "NUMBER(20,-2)", reports: "NUMBER", precision: 20, scale: -2, duckType: "DECIMAL(22,0)"},
	{column: "NUMBER(36,-2)", reports: "NUMBER", precision: 36, scale: -2, duckType: "DECIMAL(38,0)"},
	// No decimal is wider than 38 digits: the extension gives text.
	{column: "NUMBER(37,-2)", reports: "NUMBER", precision: 37, scale: -2, duckType: "VARCHAR"},
	{column: "NUMBER(10,-84)", reports: "NUMBER", precision: 10, scale: -84, duckType: "VARCHAR"},

	// NUMBER(p,s) with a fraction.
	{column: "NUMBER(9,2)", reports: "NUMBER", precision: 9, scale: 2, duckType: "DECIMAL(9,2)"},
	{column: "NUMBER(38,38)", reports: "NUMBER", precision: 38, scale: 38, duckType: "DECIMAL(38,38)"},
	{column: "NUMBER(3,5)", reports: "NUMBER", precision: 3, scale: 5, duckType: "DECIMAL(5,5)"},
	{column: "NUMBER(3,38)", reports: "NUMBER", precision: 3, scale: 38, duckType: "DECIMAL(38,38)"},
	{column: "NUMBER(*,3)", reports: "NUMBER", precision: 38, scale: 3, duckType: "DECIMAL(38,3)"},
	{expr: "CAST(I10 AS NUMBER(12,2))", reports: "NUMBER", precision: 12, scale: 2, duckType: "DECIMAL(12,2)"},
	// Past 38 digits, as above.
	{column: "NUMBER(3,39)", reports: "NUMBER", precision: 3, scale: 39, duckType: "VARCHAR"},
	{column: "NUMBER(38,127)", reports: "NUMBER", precision: 38, scale: 127, duckType: "VARCHAR"},

	// Floating point.
	{column: "FLOAT", reports: "FLOAT", precision: 126, scale: -127, duckType: "VARCHAR"},
	{column: "FLOAT(10)", reports: "FLOAT", precision: 10, scale: -127, duckType: "VARCHAR"},
	{column: "REAL", reports: "FLOAT", precision: 63, scale: -127, duckType: "VARCHAR"},
	{expr: "F + 1", reports: "NUMBER", duckType: "DECIMAL(38,10)"},
	{column: "BINARY_FLOAT", reports: "BINARY_FLOAT", duckType: "FLOAT"},
	{column: "BINARY_DOUBLE", reports: "BINARY_DOUBLE", duckType: "DOUBLE"},

	// Dates and times. go-ora does not report a timestamp's digits. The
	// extension gives more than six of them as nanoseconds, which are cut to
	// microseconds as they are staged.
	{column: "DATE", reports: "DATE", duckType: "TIMESTAMP"},
	{expr: "SYSDATE", reports: "DATE", duckType: "TIMESTAMP"},
	{expr: "D - 1", reports: "DATE", duckType: "TIMESTAMP"},
	{column: "TIMESTAMP(0)", reports: "TIMESTAMP", duckType: "TIMESTAMP"},
	{column: "TIMESTAMP(6)", reports: "TIMESTAMP", duckType: "TIMESTAMP"},
	{column: "TIMESTAMP(7)", reports: "TIMESTAMP", duckType: "TIMESTAMP", extension: "TIMESTAMP_NS"},
	{column: "TIMESTAMP(9)", reports: "TIMESTAMP", duckType: "TIMESTAMP", extension: "TIMESTAMP_NS"},
	{column: "TIMESTAMP(6) WITH LOCAL TIME ZONE", reports: "TIMESTAMP WITH LOCAL TIME ZONE", duckType: "TIMESTAMP WITH TIME ZONE"},
	{column: "TIMESTAMP(9) WITH LOCAL TIME ZONE", reports: "TIMESTAMP WITH LOCAL TIME ZONE", duckType: "TIMESTAMP WITH TIME ZONE"},
	{column: "TIMESTAMP(6) WITH TIME ZONE", reports: "TIMESTAMP WITH TIME ZONE", duckType: "VARCHAR"},
	{expr: "SYSTIMESTAMP", reports: "TIMESTAMP WITH TIME ZONE", duckType: "VARCHAR"},

	// Bytes.
	{column: "BLOB", reports: "BLOB", duckType: "BLOB"},
	{column: "RAW(16)", reports: "RAW", duckType: "BLOB"},
	{column: "LONG RAW", reports: "LONG RAW", duckType: "BLOB"},

	{column: "BOOLEAN", reports: "BOOLEAN", duckType: "BOOLEAN", since: 23},

	// Refused, under the name go-ora reports.
	{column: "XMLTYPE", reports: "XMLTYPE", extension: "cannot be read"},
	{column: "INTERVAL YEAR TO MONTH", reports: "INTERVAL YEAR TO MONTH", extension: "INTERVAL"},
	{column: "INTERVAL DAY TO SECOND", reports: "INTERVAL DAY TO SECOND", extension: "INTERVAL"},
	{column: "BFILE", reports: "BFILE", extension: "cannot be read"},
}

func (c resultTypeCase) name() string { return c.column + c.expr }

// check holds the mapping to the case, given what is reported of its
// column, named C.
func (c resultTypeCase) check(t *testing.T, reported definition.OracleResultColumn) {
	t.Helper()
	got, err := definition.FromOracleResult([]definition.OracleResultColumn{reported})
	if c.duckType == "" {
		var refused *definition.RefusedTypes
		if want := []definition.RefusedColumn{{Column: "C", Type: c.reports}}; !errors.As(err, &refused) || !reflect.DeepEqual(refused.Columns, want) {
			t.Errorf("got %+v and %v, want it refused as %s", got, err, c.reports)
		}
		return
	}
	if want := []source.Column{{Name: "C", Type: c.duckType, Nullable: true}}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v and %v, want %+v", got, err, want)
	}
}

// What go-ora reports of a result column decides the DuckDB type it is
// staged as. This test needs no database and outlives the extension.
func TestAnOracleResultColumnsReportedTypeGivesItsDuckDBType(t *testing.T) {
	t.Parallel()
	for _, c := range resultTypeCases {
		t.Run(c.name(), func(t *testing.T) {
			c.check(t, definition.OracleResultColumn{Name: "C", Type: c.reports, Precision: c.precision, Scale: c.scale})
		})
	}
}

// The reports above are go-ora's own, of a query described as scoot will
// describe one, and the DuckDB types are those oracle_scanner gives for the
// same query. At the cutover the half that asks the extension goes, with
// the extension field.
func TestOracleResultTypesAgreeWithGoOraAndTheExtension(t *testing.T) {
	t.Parallel()
	o := testdb.NewOracle(t)
	ctx := context.Background()
	cfg, _ := testdb.Oracle()
	// A release 23 server does not answer v3 without FAST LOGIN=FALSE.
	db := sql.OpenDB(go_ora.NewConnector(go_ora.BuildUrl(cfg.Host, cfg.Port, cfg.ServiceName, cfg.User, cfg.Password,
		map[string]string{"FAST LOGIN": "FALSE"})))
	defer db.Close()
	extension := connected(t)
	// One table for them all, but for the two long types: a table takes one
	// column of either.
	base, declared := resultTypeBase, map[int]string{}
	for i, c := range resultTypeCases {
		switch {
		case c.column == "" || o.Version() < c.since:
		case strings.HasPrefix(c.column, "LONG"):
			declared[i] = "C FROM " + o.CreateTable(fmt.Sprintf("LONG%d", i), "C "+c.column)
		default:
			base += fmt.Sprintf(", C%d %s", i, c.column)
			declared[i] = fmt.Sprintf("C%d AS C FROM ", i) + o.Table("BASE")
		}
	}
	base = o.CreateTable("BASE", base)

	for i, c := range resultTypeCases {
		t.Run(c.name(), func(t *testing.T) {
			if o.Version() < c.since {
				t.Skipf("needs Oracle %d", c.since)
			}
			query := "SELECT " + c.expr + " AS C FROM " + base
			if c.column != "" {
				query = "SELECT " + declared[i]
			}

			reported := describe(ctx, t, db, query)
			if want := (definition.OracleResultColumn{Name: "C", Type: c.reports, Precision: c.precision, Scale: c.scale}); reported != want {
				t.Errorf("go-ora reports %+v, want %+v", reported, want)
			}
			c.check(t, reported)

			answer := c.extension
			if answer == "" {
				answer = c.duckType
			}
			columns, err := extension.QueryColumns(ctx, query)
			switch {
			case err != nil:
				if answer == "" || !strings.Contains(err.Error(), answer) {
					t.Errorf("the extension fails: %v, want %q", err, answer)
				}
			case len(columns) != 1 || columns[0].Type != answer:
				t.Errorf("the extension gives %+v, want %q", columns, answer)
			}
		})
	}
}

// describe is what go-ora reports of a query of one column, without running
// the query itself.
func describe(ctx context.Context, t *testing.T, db *sql.DB, query string) definition.OracleResultColumn {
	t.Helper()
	rows, err := db.QueryContext(ctx, "SELECT * FROM (\n"+query+"\n) WHERE 1 = 0")
	if err != nil {
		t.Fatalf("go-ora: %v", err)
	}
	defer rows.Close()
	types, err := rows.ColumnTypes()
	if err != nil {
		t.Fatalf("go-ora: %v", err)
	}
	if len(types) != 1 {
		t.Fatalf("go-ora reports %d columns, want 1", len(types))
	}
	precision, scale, _ := types[0].DecimalSize()
	return definition.OracleResultColumn{Name: types[0].Name(), Type: types[0].DatabaseTypeName(), Precision: precision, Scale: scale}
}
