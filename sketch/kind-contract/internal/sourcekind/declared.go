// SKETCH for #527.
//
// What a kind's rules are written in (#523, point 5). All of it is in
// project today and moves here whole; project keeps aliases
// (type Value[T] = sourcekind.Value[T]) so no caller outside changes.
//
// FINDING: more than a source kind's needs lands here. The environment of
// the target shares connection, encryption and TLSVersions with the
// SQL Server source (project/encryption.go:36 sqlServerEncryption), and ftp
// shares encryptionOf. They cannot stay in project, which a kind may not
// import, so the target's rules end in the source kind contract package.
package sourcekind

import "github.com/druarnfield/scoot/internal/engine"

// Pos, Fields and Value: project/schema.go:600-659, unchanged.
type (
	Pos    struct{ Line, Column int }
	Fields struct { /* self, at, seen, entries; Has, At, ItemAt */
	}
	Value[T string | int | bool] struct {
		Literal T
		Env     string
		Pos     Pos
	}
)

func (*Fields) Has(key string) bool { panic("sketch") }
func (*Fields) At(key string) Pos   { panic("sketch") }
func (v Value[T]) IsSet() bool      { return v.Pos != Pos{} }
func (v Value[T]) IsRef() bool      { return v.Env != "" }
func (v Value[T]) IsLiteral() bool  { return v.IsSet() && !v.IsRef() }

// Lookup: project/resolve.go:30.
type Lookup func(name string) (value string, ok bool)

// Report takes a problem by its position in the file being checked. It is
// project's `check`, seen from below: project implements it over its loader.
type Report interface {
	Add(pos Pos, format string, args ...any)
}

// The helpers of a source file's rules, from project/validate.go and
// project/encryption.go, as functions over a Report.
type Connection struct {
	Host, User, Password Value[string]
	Port                 Value[int]
	Named                map[string]Value[string]
}

func CheckConnection(r Report, c Connection)                           { panic("sketch") }
func CheckOneOf(r Report, key string, v Value[string], words []string) { panic("sketch") }
func CheckCertificateFile(r Report, key string, v Value[string])       { panic("sketch") }
func CheckTimeLimit(r Report, f *Fields, minutes int)                  { panic("sketch") }
func CheckEncryption(r Report, k Encryption, values []string)          { panic("sketch") }

// Encryption is the encryption keys of ADR 0017, as an environment, a
// SQL Server source and an ftp source have them.
type Encryption struct {
	Encrypt, HostName, Certificate, ServerCertificate, TLSMin Value[string]
	Trust                                                     Value[bool]
}

var TLSVersions = []string{"1.0", "1.1", "1.2", "1.3"}

// Resolver reads values and collects a problem for each that cannot be
// read: project/resolve.go:88, with resolve and oneOf.
type Resolver struct {
	Lookup   Lookup
	Path     string
	Problems []engine.Problem
}

func Resolve[T string | int | bool](r *Resolver, key string, v Value[T], fallback T) T {
	panic("sketch")
}
func (r *Resolver) OneOf(key string, v Value[string], words []string, fallback string) string {
	panic("sketch")
}
func (r *Resolver) Add(pos Pos, message string) { panic("sketch") }
