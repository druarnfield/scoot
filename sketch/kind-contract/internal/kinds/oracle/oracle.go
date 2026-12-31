// SKETCH for #527.
//
// Package oracle is the description of the oracle source kind: the kind
// plan asks most of. It imports no DuckDB and no go-ora.
//
// It gathers what is spread over four packages today:
//
//	project     OracleSource, its rules, ResolveAt, ResolvedOracleSource,
//	            NativeLevels, ineffective            -> this file
//	source      oracle.go (the object, the SELECTs)  -> statements.go
//	source      the Oracle half of watermark.go and
//	            overlap.go                           -> watermark.go
//	definition  oracle.go, oraclequery.go,
//	            oracleresult.go                      -> derive.go
package oracle

import (
	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/sketch/kind-contract/internal/sourcekind"
)

// Kind is the oracle source kind.
var Kind sourcekind.Description = kind{}

type kind struct{}

func (kind) Name() string { return "oracle" }

func (kind) Wording() sourcekind.Wording {
	return sourcekind.Wording{A: "a oracle" /* aKind's answer today, never printed */, ASource: "an Oracle source"}
}

func (kind) New() sourcekind.Declaration { return &Source{} }

func (kind) Schema() sourcekind.Schema {
	return sourcekind.Schema{Enums: map[string][]string{"NativeEncryption": NativeLevels, "DataIntegrity": NativeLevels}}
}

func (kind) Reads() sourcekind.Reads { return sourcekind.TablesAndQueries{} }

// Derive: plan/decide.go:1148. A table's columns are the catalogue's, and
// a query's the DuckDB types of its result.
func (kind) Derive(e sourcekind.Extract) (sourcekind.Derived, error) {
	derive := FromTable
	if e.Query {
		derive = FromQuery
	}
	def, err := derive(e.Columns)
	return sourcekind.Derived{Definition: def, Columns: e.Columns}, err
}

// Watermark: a start at the source. plan/watermark.go:85, :148 and :162
// become these three fields.
func (kind) Watermark() sourcekind.Watermark {
	return sourcekind.StartAtSource{
		Family: func(c source.Column, query bool) source.Family {
			if query {
				return QueryWatermark(c)
			}
			return TableWatermark(c)
		},
		Less: Less,
		Cut:  Cut,
	}
}

func (kind) OpeningProvesRead() bool { return true }

// ---- The declaration (project.OracleSource) ----

var NativeLevels = []string{"accepted", "rejected", "requested", "required"}

type Source struct {
	sourcekind.Fields `yaml:"-"`

	Type                   string                   `yaml:"type" scoot:"required"`
	Host                   sourcekind.Value[string] `yaml:"host" scoot:"required"`
	Port                   sourcekind.Value[int]    `yaml:"port"`
	ServiceName            sourcekind.Value[string] `yaml:"service_name" scoot:"required"`
	User                   sourcekind.Value[string] `yaml:"user" scoot:"required"`
	Password               sourcekind.Value[string] `yaml:"password" scoot:"required,ref"`
	TCPS                   sourcekind.Value[bool]   `yaml:"tcps"`
	TrustServerCertificate sourcekind.Value[bool]   `yaml:"trust_server_certificate"`
	Wallet                 sourcekind.Value[string] `yaml:"wallet"`
	NativeEncryption       sourcekind.Value[string] `yaml:"native_encryption"`
	DataIntegrity          sourcekind.Value[string] `yaml:"data_integrity"`
}

// Check: the oracle arm of project/validate.go:108.
func (s *Source) Check(r sourcekind.Report) {
	sourcekind.CheckConnection(r, sourcekind.Connection{
		Host: s.Host, Port: s.Port, User: s.User, Password: s.Password,
		Named: map[string]sourcekind.Value[string]{"service_name": s.ServiceName, "wallet": s.Wallet},
	})
	sourcekind.CheckOneOf(r, "native_encryption", s.NativeEncryption, NativeLevels)
	sourcekind.CheckOneOf(r, "data_integrity", s.DataIntegrity, NativeLevels)
	// ... and the keys with no effect (ADR 0017), as today.
}

func (s *Source) Secrets() []sourcekind.Value[string] {
	return []sourcekind.Value[string]{s.Password}
}

func (s *Source) ResolveProblems(path string, lookup sourcekind.Lookup) []engine.Problem {
	_, problems := s.ResolveAt(path, lookup)
	return problems
}

// Resolved was project.ResolvedOracleSource. It stays the driver's Config
// field for field (oracleconn converts it by a type conversion, as today).
type Resolved struct { /* Host, Port, ServiceName, User, Password, TCPS, ... */
}

func (s *Source) ResolveAt(path string, lookup sourcekind.Lookup) (Resolved, []engine.Problem) {
	panic("sketch")
}

// ---- statements.go: from source/oracle.go, the names shortened ----

type Object = source.OracleObject // the type moves here; aliased only so the sketch compiles

func ParseObject(written string) (Object, error)                                { panic("sketch") }
func Select(object Object, columns []source.Column, start *source.Start) string { panic("sketch") }
func Query(sql string, columns []source.Column) string                          { panic("sketch") }
func QueryFrom(sql string, columns []source.Column, start *source.Start) string { panic("sketch") }
func Timestamp(typ string) (digits int, local, ok bool)                         { panic("sketch") }
func EmptyFlags(columns []source.Column) []string                               { panic("sketch") }

// ---- watermark.go: the Oracle half of source/watermark.go and overlap.go ----

func TableWatermark(c source.Column) source.Family                { panic("sketch") }
func QueryWatermark(c source.Column) source.Family                { panic("sketch") }
func Less(c source.Column, value string, o source.Overlap) string { panic("sketch") }
func Cut(s source.Start) string                                   { panic("sketch") }

// ---- derive.go: from definition/oracle.go, oraclequery.go, oracleresult.go ----

type ResultColumn = definition.OracleResultColumn

func FromTable(columns []source.Column) (definition.Definition, error) { panic("sketch") }
func FromQuery(columns []source.Column) (definition.Definition, error) { panic("sketch") }
func FromResult(columns []ResultColumn) ([]source.Column, error)       { panic("sketch") }

// WHAT STAYS BEHIND, and cannot follow:
//
//   - source keeps what oracle and sqlserver share, and has to export it,
//     since each kind's half now calls it from another package: Column,
//     Family, Start, Range, Overlap, the watermark's document, GivenValue,
//     and, newly exported, startWhere, cutNumber, cutTime, timeLess,
//     numberLess, cutToColumn and numberColumn (seven functions).
//   - definition keeps Oracle's dates. OracleDate is a field of every
//     definition.Column, Definition.OracleDates() is asked of every
//     definition by pipelinerun/check.go:42 with no kind in hand, and
//     Definition.companion calls source.OracleCompanion. A method of
//     Definition cannot move to another package, so OracleDate,
//     OracleDateRead, OracleDates and OracleCompanion stay where they are,
//     named for Oracle, in the shared packages. So does CheckWidth.
