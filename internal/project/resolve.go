package project

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
)

// The defaults of the optional keys (step 1 spec, section 2).
const (
	DefaultSQLServerPort   = 1433
	DefaultOraclePort      = 1521
	DefaultLockWaitSeconds = 60
	DefaultLoadConnections = 8

	// Of an SSAS source (SSAS spec, section 2).
	DefaultSSASPort         = 2383
	DefaultChunkConnections = 4
	DefaultTimeLimitMinutes = 30
)

// Lookup looks up an environment variable, as os.LookupEnv does.
type Lookup func(name string) (value string, ok bool)

// Environment gives the environment a run uses: the named one, or the
// project's default when the name is empty. An unknown name is the engine
// error unknown_environment.
func (p *Project) Environment(name string) (string, *Environment, error) {
	if name == "" {
		name = p.File.DefaultEnvironment
	}
	if env, ok := p.File.Environments[name]; ok && env != nil {
		return name, env, nil
	}
	names := make([]string, 0, len(p.File.Environments))
	for n := range p.File.Environments {
		names = append(names, n)
	}
	sort.Strings(names)
	return "", nil, engine.Errorf(engine.CodeUnknownEnvironment, "the project has no environment %q; it has %s", name, strings.Join(names, ", "))
}

// Source gives the named source, or nil.
func (p *Project) Source(name string) *Source {
	for _, s := range p.Sources {
		if s.Name == name {
			return s
		}
	}
	return nil
}

// MissingEnvVars gives the names that are unset, sorted and without
// repeats. A variable that is set but empty counts as unset.
func MissingEnvVars(lookup Lookup, names []string) []string {
	var missing []string
	for _, name := range names {
		if v, ok := lookup(name); !ok || v == "" {
			missing = append(missing, name)
		}
	}
	slices.Sort(missing)
	return slices.Compact(missing)
}

// refs collects the variables a set of values refer to, sorted.
type refs []string

func ref[T string | int | bool](r *refs, v Value[T]) {
	if v.IsRef() {
		*r = append(*r, v.Env)
	}
}

func (r refs) sorted() []string {
	slices.Sort(r)
	return slices.Compact([]string(r))
}

// resolver reads values, collecting a problem for each that cannot be read.
type resolver struct {
	lookup   Lookup
	path     string
	problems []engine.Problem
}

// resolve reads a value: a literal as written, a reference by the field's
// type. A problem names the variable and never shows what it holds.
func resolve[T string | int | bool](r *resolver, key string, v Value[T], fallback T) T {
	if !v.IsSet() {
		return fallback
	}
	if !v.IsRef() {
		return v.Literal
	}
	text, _ := r.lookup(v.Env)
	var out T
	var fault string
	switch p := any(&out).(type) {
	case *string:
		*p = text
	case *int:
		n, err := strconv.Atoi(strings.TrimSpace(text))
		if err != nil {
			fault = "a whole number"
		}
		*p = n
	case *bool:
		switch text {
		case "true":
			*p = true
		case "false":
		default:
			fault = "true or false"
		}
	}
	if fault != "" {
		r.add(v.Pos, fmt.Sprintf("%s: the variable %s does not hold %s", key, v.Env, fault))
	}
	return out
}

func (r *resolver) add(at Pos, message string) {
	r.problems = append(r.problems, engine.Problem{Path: r.path, Line: at.Line, Column: at.Column, Message: message})
}

// oneOf reads a value that is one of a few words.
func (r *resolver) oneOf(key string, v Value[string], words []string, fallback string) string {
	word := resolve(r, key, v, fallback)
	if v.IsRef() && !slices.Contains(words, word) {
		r.add(v.Pos, fmt.Sprintf("%s: the variable %s does not hold one of %s", key, v.Env, strings.Join(words, ", ")))
	}
	return word
}

// EnvVars are the variables the environment refers to, sorted.
func (e *Environment) EnvVars() []string {
	var r refs
	ref(&r, e.Host)
	ref(&r, e.Port)
	ref(&r, e.Database)
	e.login().refs(&r)
	e.encryption().refs(&r)
	return r.sorted()
}

// ResolvedEnvironment is an environment with every value read and every
// default filled in. Authentication is one of AuthenticationValues, and under
// windows User and Password are empty.
type ResolvedEnvironment struct {
	Host                   string
	Port                   int
	Database               string
	Authentication         string
	User                   string
	Password               string
	TrustServerCertificate bool
	HostNameInCertificate  string
	// Encrypt is one of EncryptValues, and TLSMin of TLSVersions or empty.
	Encrypt           string
	Certificate       string
	ServerCertificate string
	TLSMin            string
	CreateSchemas     bool
	LockWaitSeconds   int
	LoadConnections   int
	// RetentionDays is 0 where none is set: everything is kept.
	RetentionDays int
}

// Resolve reads the environment's values. Every variable it refers to must
// be set: check MissingEnvVars first.
func (e *Environment) Resolve(lookup Lookup) (ResolvedEnvironment, []engine.Problem) {
	r := &resolver{lookup: lookup, path: ProjectFileName}
	out := ResolvedEnvironment{
		Host:                   resolve(r, "host", e.Host, ""),
		Port:                   resolve(r, "port", e.Port, DefaultSQLServerPort),
		Database:               resolve(r, "database", e.Database, ""),
		TrustServerCertificate: resolve(r, "trust_server_certificate", e.TrustServerCertificate, false),
		HostNameInCertificate:  resolve(r, "host_name_in_certificate", e.HostNameInCertificate, ""),
		Encrypt:                r.oneOf("encrypt", e.Encrypt, EncryptValues, EncryptMandatory),
		Certificate:            resolve(r, "certificate", e.Certificate, ""),
		ServerCertificate:      resolve(r, "server_certificate", e.ServerCertificate, ""),
		TLSMin:                 r.oneOf("tls_min", e.TLSMin, TLSVersions, ""),
		CreateSchemas:          true,
		LockWaitSeconds:        DefaultLockWaitSeconds,
		LoadConnections:        DefaultLoadConnections,
	}
	if e.Has("create_schemas") {
		out.CreateSchemas = e.CreateSchemas
	}
	if e.Has("lock_wait_seconds") {
		out.LockWaitSeconds = e.LockWaitSeconds
	}
	if e.Has("load_connections") {
		out.LoadConnections = e.LoadConnections
	}
	if e.Has("retention_days") {
		out.RetentionDays = e.RetentionDays
	}
	out.Authentication, out.User, out.Password = r.login(e.login())
	r.encryption(e.encryption(), out.Encrypt, out.TrustServerCertificate)
	return out, r.problems
}

// EnvVars are the variables the source refers to, sorted.
func (s *Source) EnvVars() []string {
	var r refs
	switch s.Type {
	case SourceSQLServer:
		ref(&r, s.SQLServer.Host)
		ref(&r, s.SQLServer.Port)
		ref(&r, s.SQLServer.Database)
		s.SQLServer.login().refs(&r)
		s.SQLServer.encryption().refs(&r)
	case SourceOracle:
		ref(&r, s.Oracle.Host)
		ref(&r, s.Oracle.Port)
		ref(&r, s.Oracle.ServiceName)
		ref(&r, s.Oracle.User)
		ref(&r, s.Oracle.Password)
		ref(&r, s.Oracle.TCPS)
		ref(&r, s.Oracle.TrustServerCertificate)
		ref(&r, s.Oracle.Wallet)
		ref(&r, s.Oracle.NativeEncryption)
		ref(&r, s.Oracle.DataIntegrity)
	case SourceSSAS:
		ref(&r, s.SSAS.Host)
		ref(&r, s.SSAS.Port)
		ref(&r, s.SSAS.Instance)
		ref(&r, s.SSAS.Database)
		ref(&r, s.SSAS.User)
		ref(&r, s.SSAS.Password)
	case SourceLocal:
		ref(&r, s.Local.Root)
	case SourceSFTP:
		ref(&r, s.SFTP.Host)
		ref(&r, s.SFTP.Port)
		ref(&r, s.SFTP.User)
		ref(&r, s.SFTP.Root)
		ref(&r, s.SFTP.Password)
		ref(&r, s.SFTP.PrivateKey)
		ref(&r, s.SFTP.PrivateKeyPassphrase)
		ref(&r, s.SFTP.KnownHosts)
	case SourceFTP:
		s.FTP.refs(&r)
	case SourceS3:
		s.S3.refs(&r)
	case "":
		// It could not be read, which is reported.
	default:
		panic(&UnnamedKindError{Switch: "the variables a source needs", Kind: s.Type})
	}
	return r.sorted()
}

// ResolveProblems are the problems of reading the source's connection
// values: a variable that does not hold its field's type, or a key that can
// have no effect beside the others.
func (s *Source) ResolveProblems(lookup Lookup) []engine.Problem {
	var problems []engine.Problem
	switch s.Type {
	case SourceSQLServer:
		_, problems = s.SQLServer.ResolveAt(s.Path, lookup)
	case SourceOracle:
		_, problems = s.Oracle.ResolveAt(s.Path, lookup)
	case SourceSSAS:
		_, problems = s.SSAS.ResolveAt(s.Path, lookup)
	case SourceLocal:
		_, problems = s.Local.ResolveAt(s.Path, lookup)
	case SourceSFTP:
		_, problems = s.SFTP.ResolveAt(s.Path, lookup)
	case SourceFTP:
		_, problems = s.FTP.ResolveAt(s.Path, lookup)
	case SourceS3:
		_, problems = s.S3.ResolveAt(s.Path, lookup)
	case "":
		// It could not be read, which is reported.
	default:
		panic(&UnnamedKindError{Switch: "the problems of a source's values", Kind: s.Type})
	}
	return problems
}

// ResolvedSQLServerSource is a SQL Server source with every value read.
// Authentication is one of AuthenticationValues, and under windows User and
// Password are empty.
type ResolvedSQLServerSource struct {
	Host                   string
	Port                   int
	Database               string
	Authentication         string
	User                   string
	Password               string
	TrustServerCertificate bool
	HostNameInCertificate  string
	// Encrypt is one of EncryptValues, and TLSMin of TLSVersions or empty.
	Encrypt           string
	Certificate       string
	ServerCertificate string
	TLSMin            string
}

// Resolve reads the source's values. The problems are reported against the
// source file at path.
func (s *SQLServerSource) Resolve(lookup Lookup) (ResolvedSQLServerSource, []engine.Problem) {
	return s.ResolveAt("", lookup)
}

// ResolveAt is Resolve, with the source file's path for the problems.
func (s *SQLServerSource) ResolveAt(path string, lookup Lookup) (ResolvedSQLServerSource, []engine.Problem) {
	r := &resolver{lookup: lookup, path: path}
	out := ResolvedSQLServerSource{
		Host:                   resolve(r, "host", s.Host, ""),
		Port:                   resolve(r, "port", s.Port, DefaultSQLServerPort),
		Database:               resolve(r, "database", s.Database, ""),
		TrustServerCertificate: resolve(r, "trust_server_certificate", s.TrustServerCertificate, false),
		HostNameInCertificate:  resolve(r, "host_name_in_certificate", s.HostNameInCertificate, ""),
		Encrypt:                r.oneOf("encrypt", s.Encrypt, EncryptValues, EncryptMandatory),
		Certificate:            resolve(r, "certificate", s.Certificate, ""),
		ServerCertificate:      resolve(r, "server_certificate", s.ServerCertificate, ""),
		TLSMin:                 r.oneOf("tls_min", s.TLSMin, TLSVersions, ""),
	}
	out.Authentication, out.User, out.Password = r.login(s.login())
	r.encryption(s.encryption(), out.Encrypt, out.TrustServerCertificate)
	return out, r.problems
}

// ResolvedOracleSource is an Oracle source with every value read and the
// defaults filled in.
type ResolvedOracleSource struct {
	Host                   string
	Port                   int
	ServiceName            string
	User                   string
	Password               string
	TCPS                   bool
	TrustServerCertificate bool
	Wallet                 string
	// NativeEncryption and DataIntegrity are each one of NativeLevels.
	NativeEncryption string
	DataIntegrity    string
}

// ResolveAt reads the source's values. The problems are reported against
// the source file at path.
func (s *OracleSource) ResolveAt(path string, lookup Lookup) (ResolvedOracleSource, []engine.Problem) {
	r := &resolver{lookup: lookup, path: path}
	out := ResolvedOracleSource{
		Host:                   resolve(r, "host", s.Host, ""),
		Port:                   resolve(r, "port", s.Port, DefaultOraclePort),
		ServiceName:            resolve(r, "service_name", s.ServiceName, ""),
		User:                   resolve(r, "user", s.User, ""),
		Password:               resolve(r, "password", s.Password, ""),
		TCPS:                   resolve(r, "tcps", s.TCPS, false),
		TrustServerCertificate: resolve(r, "trust_server_certificate", s.TrustServerCertificate, false),
		Wallet:                 resolve(r, "wallet", s.Wallet, ""),
		NativeEncryption:       r.oneOf("native_encryption", s.NativeEncryption, NativeLevels, NativeAccepted),
		DataIntegrity:          r.oneOf("data_integrity", s.DataIntegrity, NativeLevels, NativeAccepted),
	}
	if len(r.problems) == 0 {
		for _, p := range s.ineffective(out.TCPS, out.TrustServerCertificate) {
			r.add(p.at, p.message)
		}
	}
	return out, r.problems
}

// ResolvedSSASSource is an SSAS source with every value read and every
// default filled in.
type ResolvedSSASSource struct {
	Host string
	// Exactly one of Port and Instance is set.
	Port     int
	Instance string
	Database string
	// User is as written: DOMAIN\user or user@domain.
	User             string
	Password         string
	ChunkConnections int
	TimeLimitMinutes int
	// ResponseEncoding is ResponseBinary or ResponseText: what a
	// statement's reply is asked to come as.
	ResponseEncoding string
}

// ResolveAt reads the source's values. The problems are reported against
// the source file at path.
func (s *SSASSource) ResolveAt(path string, lookup Lookup) (ResolvedSSASSource, []engine.Problem) {
	r := &resolver{lookup: lookup, path: path}
	out := ResolvedSSASSource{
		Host:             resolve(r, "host", s.Host, ""),
		Instance:         resolve(r, "instance", s.Instance, ""),
		Database:         resolve(r, "database", s.Database, ""),
		User:             resolve(r, "user", s.User, ""),
		Password:         resolve(r, "password", s.Password, ""),
		ChunkConnections: DefaultChunkConnections,
		TimeLimitMinutes: DefaultTimeLimitMinutes,
		ResponseEncoding: ResponseText,
	}
	// Validation has refused an empty value that was written.
	if s.ResponseEncoding != "" {
		out.ResponseEncoding = s.ResponseEncoding
	}
	if !s.Instance.IsSet() {
		out.Port = resolve(r, "port", s.Port, DefaultSSASPort)
	}
	if s.Has("chunk_connections") {
		out.ChunkConnections = s.ChunkConnections
	}
	if s.Has("time_limit_minutes") {
		out.TimeLimitMinutes = s.TimeLimitMinutes
	}
	return out, r.problems
}

// ResolvedLocalSource is a local file source with its root read.
type ResolvedLocalSource struct {
	// Root is an absolute path.
	Root string
}

// ResolveAt reads the source's values. The problems are reported against
// the source file at path.
func (s *LocalSource) ResolveAt(path string, lookup Lookup) (ResolvedLocalSource, []engine.Problem) {
	r := &resolver{lookup: lookup, path: path}
	out := ResolvedLocalSource{Root: resolve(r, "root", s.Root, "")}
	if s.Root.IsRef() && !absolute(out.Root) {
		r.add(s.Root.Pos, fmt.Sprintf("root: the variable %s does not hold an absolute path", s.Root.Env))
	}
	return out, r.problems
}

// DefaultSFTPPort is the port of an sftp source that gives none.
const DefaultSFTPPort = 22

// ResolvedSFTPSource is an sftp source with every value read and the port's
// default filled in.
type ResolvedSFTPSource struct {
	Host string
	Port int
	User string
	Root string
	// Exactly one of Password and PrivateKey is set. PrivateKey is the key's
	// text.
	Password             string
	PrivateKey           string
	PrivateKeyPassphrase string
	// Exactly one of the three is set: HostKeys, each a public key as
	// ssh-keyscan prints it; KnownHosts, a path; or TrustHostKey.
	HostKeys     []string
	KnownHosts   string
	TrustHostKey bool
}

// ResolveAt reads the source's values. The problems are reported against
// the source file at path.
func (s *SFTPSource) ResolveAt(path string, lookup Lookup) (ResolvedSFTPSource, []engine.Problem) {
	r := &resolver{lookup: lookup, path: path}
	out := ResolvedSFTPSource{
		Host:                 resolve(r, "host", s.Host, ""),
		Port:                 resolve(r, "port", s.Port, DefaultSFTPPort),
		User:                 resolve(r, "user", s.User, ""),
		Root:                 resolve(r, "root", s.Root, ""),
		Password:             resolve(r, "password", s.Password, ""),
		PrivateKey:           resolve(r, "private_key", s.PrivateKey, ""),
		PrivateKeyPassphrase: resolve(r, "private_key_passphrase", s.PrivateKeyPassphrase, ""),
		HostKeys:             []string(s.HostKey),
		KnownHosts:           resolve(r, "known_hosts", s.KnownHosts, ""),
		TrustHostKey:         s.TrustHostKey,
	}
	return out, r.problems
}

// absolute reports whether a root is an absolute path: one of the machine
// scoot runs on, or one that starts with a slash, so that a project written
// for a Linux container is valid on the Windows machine it is edited on.
func absolute(root string) bool {
	return filepath.IsAbs(root) || strings.HasPrefix(root, "/") || windowsAbsolute.MatchString(root)
}

// windowsAbsolute is a path from a drive's top, or a share by its UNC name,
// which is valid on the Linux machine a Windows project is edited on.
var windowsAbsolute = regexp.MustCompile(`^([A-Za-z]:[\\/]|\\\\[^\\]+\\[^\\]+)`)

// OwnTimeLimit is the time limit the pipeline sets for one statement, its
// time_limit_minutes, or zero when it sets none and its source's applies.
func (p *Pipeline) OwnTimeLimit() time.Duration {
	if p.File.Has("time_limit_minutes") {
		return time.Duration(p.File.TimeLimitMinutes) * time.Minute
	}
	return 0
}

// TimeLimit is the source's own time limit for one statement: that of a
// statement no pipeline sends, and of a pipeline that sets none.
func (s ResolvedSSASSource) TimeLimit() time.Duration {
	return time.Duration(s.TimeLimitMinutes) * time.Minute
}
