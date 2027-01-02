package project

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/source"
)

// validate checks everything the decoder cannot see from one key's type.
func (l *loader) validate() {
	l.validateProjectFile()
	for _, source := range l.project.Sources {
		l.validateSource(source)
	}
	// In name order, so that of two pipelines at fault the later is named.
	pipelines := slices.SortedStableFunc(slices.Values(l.project.Pipelines), func(a, b *Pipeline) int {
		return strings.Compare(a.Name, b.Name)
	})
	for _, pipeline := range pipelines {
		l.validatePipeline(pipeline)
	}
	l.validateTargets(pipelines)
}

// check reports problems in one file.
type check struct {
	l    *loader
	file string
}

func (c check) add(pos Pos, format string, args ...any) {
	if pos == (Pos{}) {
		pos = top
	}
	c.l.add(c.file, pos, format, args...)
}

func (l *loader) validateProjectFile() {
	c := check{l, ProjectFileName}
	file := &l.project.File

	c.notEmpty(&file.Fields, "name", file.Name)
	c.recordedName(file.At("name"), "name", file.Name)
	c.notEmpty(&file.Fields, "engine", file.Engine)

	given := slices.Sorted(slices.Values(file.entries["environments"]))
	names := slices.Sorted(maps.Keys(file.Environments))

	if file.Has("default_environment") && file.Has("environments") && !slices.Contains(given, file.DefaultEnvironment) {
		among := ""
		if len(given) > 0 {
			among = ": " + strings.Join(given, ", ")
		}
		c.add(file.At("default_environment"), "default_environment: %q is not one of the environments%s", file.DefaultEnvironment, among)
	}
	if file.Has("environments") && len(given) == 0 {
		c.add(file.At("environments"), "environments: at least one environment is needed")
	}
	for _, name := range names {
		env := file.Environments[name]
		if name == "" {
			c.add(env.Pos(), "an environment's name must not be empty")
		}
		c.recordedName(env.Pos(), "an environment's name", name)
		c.connection(connection{
			host: env.Host, port: env.Port, user: env.User, password: env.Password,
			named: map[string]Value[string]{"database": env.Database, "host_name_in_certificate": env.HostNameInCertificate},
		})
		c.login(env.login(), &env.Fields, name+": ")
		c.encryption(env.encryption())
		if env.Has("load_connections") && env.LoadConnections < 1 {
			c.add(env.At("load_connections"), "load_connections: at least 1 is needed, found %d", env.LoadConnections)
		}
		if env.Has("lock_wait_seconds") && env.LockWaitSeconds < 0 {
			c.add(env.At("lock_wait_seconds"), "lock_wait_seconds: 0 or more is needed, found %d", env.LockWaitSeconds)
		}
		if env.Has("retention_days") && env.RetentionDays < minRetentionDays {
			c.add(env.At("retention_days"), "retention_days: at least %d is needed, found %d; leave the key out to keep every run", minRetentionDays, env.RetentionDays)
		}
	}
}

// maxRecordedName is the longest name of a project or of an environment the
// records hold, in UTF-16 code units: the state schema keeps each in an
// nvarchar(128).
const maxRecordedName = engine.MaxProjectName

// recordedName checks the length of a name the records keep.
func (c check) recordedName(pos Pos, what, name string) {
	if n := len(utf16.Encode([]rune(name))); n > maxRecordedName {
		c.add(pos, "%s: at most %d characters are allowed, found %d as SQL Server counts them", what, maxRecordedName, n)
	}
}

// minRetentionDays is the shortest retention period. Pruning forgets run
// keys, and a retry that comes after its key is gone loads again.
const minRetentionDays = 7

func (l *loader) validateSource(source *Source) {
	c := check{l, source.Path}
	switch source.Type {
	case SourceOracle:
		s := source.Oracle
		c.connection(connection{
			host: s.Host, port: s.Port, user: s.User, password: s.Password,
			named: map[string]Value[string]{"service_name": s.ServiceName, "wallet": s.Wallet},
		})
		c.oneOf("native_encryption", s.NativeEncryption, NativeLevels)
		c.oneOf("data_integrity", s.DataIntegrity, NativeLevels)
		// What a reference holds is judged when it is read.
		for _, p := range s.ineffective(s.TCPS.IsRef() || s.TCPS.Literal, s.TrustServerCertificate.IsLiteral() && s.TrustServerCertificate.Literal) {
			c.add(p.at, "%s", p.message)
		}
	case SourceSQLServer:
		s := source.SQLServer
		c.connection(connection{
			host: s.Host, port: s.Port, user: s.User, password: s.Password,
			named: map[string]Value[string]{"database": s.Database, "host_name_in_certificate": s.HostNameInCertificate},
		})
		c.login(s.login(), &s.Fields, "")
		c.encryption(s.encryption())
	case SourceSSAS:
		s := source.SSAS
		c.connection(connection{
			host: s.Host, port: s.Port, user: s.User, password: s.Password,
			named: map[string]Value[string]{"database": s.Database, "instance": s.Instance},
		})
		if s.seen["port"] && s.seen["instance"] {
			c.add(s.At("instance"), "instance: it cannot be combined with port, because the port of an instance is looked up; remove one of the two")
		}
		if s.Has("chunk_connections") && s.ChunkConnections < 1 {
			c.add(s.At("chunk_connections"), "chunk_connections: at least 1 is needed, found %d", s.ChunkConnections)
		}
		c.timeLimit(&s.Fields, s.TimeLimitMinutes)
		if s.Has("response_encoding") && !slices.Contains(ResponseEncodings, s.ResponseEncoding) {
			c.add(s.At("response_encoding"), "response_encoding: %q is not a response encoding; it is %s or %s", s.ResponseEncoding, ResponseBinary, ResponseText)
		}
	case SourceLocal:
		// What a reference holds is judged when it is read.
		switch root := source.Local.Root; {
		case !root.IsLiteral():
		case root.Literal == "":
			c.add(root.Pos, "root: must not be empty")
		case !absolute(root.Literal):
			c.add(root.Pos, "root: %q is not an absolute path: a file source's root is written from the top of the disk, or of the share", root.Literal)
		}
	case SourceSFTP:
		c.sftp(source.SFTP)
	case SourceFTP:
		c.ftp(source.FTP)
	case SourceS3:
		c.s3(source.S3)
	case "":
		// Its type could not be read, which is reported.
	default:
		panic(&UnnamedKindError{Switch: "the rules of a source file", Kind: source.Type})
	}
}

// timeLimit checks a time_limit_minutes, of a source or of a pipeline.
func (c check) timeLimit(fields *Fields, minutes int) {
	if fields.Has("time_limit_minutes") && minutes < 1 {
		c.add(fields.At("time_limit_minutes"), "time_limit_minutes: at least 1 is needed, found %d; the time limit cannot be turned off", minutes)
	}
}

// ineffectiveKey is a key that can have no effect beside the others given.
type ineffectiveKey struct {
	at      Pos
	message string
}

// ineffective are the source's encryption keys that can have no effect (ADR
// 0017), given whether tcps can be true and whether the certificate is known
// to be trusted. A key about the certificate is refused without tcps whatever
// its value.
func (s *OracleSource) ineffective(tcps, trusted bool) []ineffectiveKey {
	var out []ineffectiveKey
	switch {
	case !tcps:
		if s.TrustServerCertificate.IsSet() {
			out = append(out, ineffectiveKey{s.TrustServerCertificate.Pos, "trust_server_certificate: it has no effect without tcps: true"})
		}
		if s.Wallet.IsSet() {
			out = append(out, ineffectiveKey{s.Wallet.Pos, "wallet: it has no effect without tcps: true"})
		}
	case trusted && s.Wallet.IsSet():
		out = append(out, ineffectiveKey{s.Wallet.Pos, "wallet: it has no effect with trust_server_certificate: true, which checks no certificate; remove one of the two"})
	}
	return out
}

// connection is the connection values an environment and a source share.
type connection struct {
	host, user, password Value[string]
	port                 Value[int]
	// named are the other strings that must not be empty, by key.
	named map[string]Value[string]
}

func (c check) connection(conn connection) {
	strs := map[string]Value[string]{"host": conn.host, "user": conn.user}
	for key, v := range conn.named {
		strs[key] = v
	}
	for key, v := range strs {
		if v.IsLiteral() && v.Literal == "" {
			c.add(v.Pos, "%s: must not be empty", key)
		}
	}
	if conn.port.IsLiteral() && (conn.port.Literal < 1 || conn.port.Literal > 65535) {
		c.add(conn.port.Pos, "port: %d is not a port (1 to 65535)", conn.port.Literal)
	}
	// The password itself is never repeated.
	if conn.password.IsLiteral() {
		c.add(conn.password.Pos, "password: a literal password is refused; give it as {env: NAME} and set that environment variable")
	}
}

func (c check) notEmpty(fields *Fields, key, value string) {
	if fields.Has(key) && value == "" {
		c.add(fields.At(key), "%s: must not be empty", key)
	}
}

func (l *loader) validatePipeline(pipeline *Pipeline) {
	c := check{l, pipeline.Path}
	file := &pipeline.File
	if file.at == nil {
		return // the file could not be read as a mapping, which is reported
	}

	source := l.project.Source(file.Source)
	if file.Has("source") && !slices.ContainsFunc(l.project.Sources, func(s *Source) bool { return s.Name == file.Source }) {
		c.add(file.At("source"), "source: %q is not a source; there is no %s", file.Source, path.Join(SourcesDir, file.Source+extension))
	}

	// A source that is missing or could not be read is reported as that; its
	// pipelines are not judged by the rules of a type it may not have.
	var typ string
	if source != nil {
		typ = source.Type
	}
	ssas, files := false, false
	extensions := []string{".sql"}
	switch typ {
	case SourceSSAS:
		ssas, extensions = true, statementExtensions
		c.statementKeys(file)
	case SourceOracle, SourceSQLServer:
		c.readKeys(file, readKeys...)
	case SourceLocal, SourceSFTP, SourceFTP, SourceS3:
		files = true
		c.fileKeys(file, typ)
		c.csvBlock(pipeline)
		c.excelBlock(pipeline)
	case "":
		extensions = append(extensions, statementExtensions...)
		c.readKeys(file, readKeys...)
	default:
		panic(&UnnamedKindError{Switch: "the rules of a pipeline file", Kind: typ})
	}
	if file.Has("query") {
		pipeline.SQL = file.Query
	}
	if file.Has("query_file") {
		pipeline.SQL = c.queryFile(file.At("query_file"), "query_file", file.QueryFile, extensions)
	}
	switch {
	case ssas:
		pipeline.Language = c.language(file)
		pipeline.ValuesStatement = c.chunks(file, pipeline.Language)
		c.placeholder(file, pipeline.SQL)
		key := givenQuery(&file.Fields)
		c.readOnly(file.At(key), key, pipeline.SQL, pipeline.Language)
		c.rename(file)
		c.timeLimit(&file.Fields, file.TimeLimitMinutes)
	case typ != "":
		c.ssasOnly(file)
	}
	if files {
		c.fileStrategy(file)
	} else {
		c.strategy(file, ssas)
		if typ != "" {
			c.noFiles(file, source)
		}
	}

	for i, tag := range file.Tags {
		if file.Has("tags") && !validName(tag) {
			c.add(file.ItemAt("tags", i), "tags: %q is not a tag name: %s", tag, nameRule)
		}
	}
	c.columnList(file, "clustered_index", file.ClusteredIndex)
	if file.Has("depends_on") && len(file.DependsOn) > 0 {
		c.add(file.At("depends_on"), "depends_on: reserved for a later version; it must be absent or empty")
	}
	if files {
		c.fileColumns(pipeline)
	} else {
		c.overrides(file)
	}
	if file.Has("target") {
		if _, fault := parseTarget(file.Target); fault != "" {
			c.add(file.At("target"), "target: %s", fault)
		}
	}
}

// readKeys are the four ways a pipeline says what it reads.
var readKeys = []string{"table", "query", "query_file", "files"}

// readKeys checks that exactly one of the keys that say what is read is
// given, and that it is not empty.
func (c check) readKeys(file *PipelineFile, keys ...string) {
	c.exactlyOne(&file.Fields, "", keys)
	if file.Has("table") && strings.TrimSpace(file.Table) == "" {
		c.add(file.At("table"), "table: must not be empty")
	}
	if file.Has("query") && strings.TrimSpace(file.Query) == "" {
		c.add(file.At("query"), "query: must not be empty")
	}
}

// exactlyOne checks that a mapping gives exactly one of some keys. The
// problem is reported at the second of them when there are more.
func (c check) exactlyOne(fields *Fields, what string, keys []string) bool {
	var given []string
	last := fields.Pos()
	for _, key := range keys {
		if fields.seen[key] {
			given = append(given, key)
			if len(given) == 2 {
				last = fields.At(key)
			}
		}
	}
	if len(given) == 1 {
		return true
	}
	found := "none"
	if len(given) > 0 {
		found = keyList(given)
	}
	c.add(last, "%sexactly one of %s is needed, found %s", what, keyList(keys), found)
	return false
}

// keyList is a list of keys for a message: a, b and c.
func keyList(keys []string) string {
	if len(keys) == 1 {
		return keys[0]
	}
	return strings.Join(keys[:len(keys)-1], ", ") + " and " + keys[len(keys)-1]
}

// byteOrderMark is what some editors put at the start of a UTF-8 file. It is
// no part of the file's text.
const byteOrderMark = "\uFEFF"

// queryFile checks that the query_file written under key is a file under the
// queries directory with one of the extensions, and returns its content,
// which is the query exactly as an inline one is. Only a byte order mark is
// taken off.
func (c check) queryFile(pos Pos, key, written string, extensions []string) string {
	inQueries := path.Join(QueriesDir, written)
	switch local := filepath.FromSlash(written); {
	case !slices.Contains(extensions, path.Ext(written)):
		c.add(pos, "%s: must end in %s, found %q", key, strings.Join(extensions, " or "), written)
	case strings.HasPrefix(written, "/") || !filepath.IsLocal(local):
		c.add(pos, "%s: must be a path inside %s/, found %q", key, QueriesDir, written)
	default:
		name := filepath.Join(c.l.dir, QueriesDir, local)
		info, err := os.Stat(name)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			c.add(pos, "%s: %s does not exist", key, inQueries)
			return ""
		case err != nil:
			c.add(pos, "%s: cannot read %s: %s", key, inQueries, errText(err))
			return ""
		case !info.Mode().IsRegular():
			c.add(pos, "%s: %s is not a file", key, inQueries)
			return ""
		}
		content, err := os.ReadFile(name)
		sql := strings.TrimPrefix(string(content), byteOrderMark)
		switch {
		case err != nil:
			c.add(pos, "%s: cannot read %s: %s", key, inQueries, errText(err))
		case !utf8.ValidString(sql):
			c.add(pos, "%s: %s is not UTF-8", key, inQueries)
		case strings.TrimSpace(sql) == "":
			c.add(pos, "%s: %s must not be empty", key, inQueries)
		default:
			return sql
		}
	}
	return ""
}

// strategy checks the strategy and the options that go with one. ssas says
// the pipeline reads an SSAS source.
func (c check) strategy(file *PipelineFile, ssas bool) {
	if !file.Has("strategy") {
		return
	}
	if !slices.Contains(strategies, file.Strategy) {
		last := len(strategies) - 1
		c.add(file.At("strategy"), "strategy: %q is not a strategy; it is %s or %s", file.Strategy, strings.Join(strategies[:last], ", "), strategies[last])
		return
	}
	c.strategyColumns(file, StrategyGroupReplace, "group_by", "grouping column", file.GroupBy)
	c.strategyColumns(file, StrategyMerge, "key", "key column", file.Key)
	c.watermark(file, ssas)
	c.duplicateKeys(file, ssas)
	c.overlap(file, ssas)
	if file.Strategy != StrategyFull && file.seen["allow_empty"] {
		c.add(file.At("allow_empty"), "allow_empty: only strategy %s takes allow_empty", StrategyFull)
	}
}

// watermark checks what can be known of a watermark without connecting.
func (c check) watermark(file *PipelineFile, ssas bool) {
	if !file.seen["watermark"] {
		return
	}
	at := file.At("watermark")
	switch {
	case ssas:
		c.add(at, "watermark: an ssas source takes no watermark: scoot would have to add a filter to the statement, and it never rewrites a DAX or MDX statement; to read only some periods, use strategy %s with chunks", StrategyGroupReplace)
	case file.Strategy != StrategyMerge:
		c.add(at, "watermark: only strategy %s takes watermark", StrategyMerge)
	case file.Has("watermark") && strings.TrimSpace(file.Watermark) == "":
		c.add(at, "watermark: must not be empty")
	}
}

// duplicateKeys checks what a merge does with rows of one key. The newest of
// them is the one with the greatest watermark, so it needs one.
func (c check) duplicateKeys(file *PipelineFile, ssas bool) {
	if !file.seen["duplicate_keys"] {
		return
	}
	at := file.At("duplicate_keys")
	switch newest := file.DuplicateKeys == DuplicatesNewest; {
	case file.Strategy != StrategyMerge:
		c.add(at, "duplicate_keys: only strategy %s takes duplicate_keys", StrategyMerge)
	case !file.Has("duplicate_keys"):
		// It could not be read, which is reported.
	case !newest && file.DuplicateKeys != DuplicatesFail:
		c.add(at, "duplicate_keys: %q is neither %s nor %s", file.DuplicateKeys, DuplicatesFail, DuplicatesNewest)
	case newest && ssas:
		c.add(at, "duplicate_keys: %s needs a watermark, and an ssas source takes none", DuplicatesNewest)
	case newest && !file.seen["watermark"]:
		c.add(at, "duplicate_keys: %s needs watermark: the newest row of a key is the one with the greatest watermark", DuplicatesNewest)
	}
}

// overlap checks the form of an overlap, and that there is a watermark for it
// to count back from. Whether it fits the watermark's type is known only once
// the source is asked.
func (c check) overlap(file *PipelineFile, ssas bool) {
	if !file.seen["overlap"] {
		return
	}
	at := file.At("overlap")
	switch _, ok := source.ParseOverlap(file.Overlap); {
	case file.Strategy != StrategyMerge:
		c.add(at, "overlap: only strategy %s takes overlap", StrategyMerge)
	case ssas:
		c.add(at, "overlap: needs a watermark, and an ssas source takes none")
	case !file.seen["watermark"]:
		c.add(at, "overlap: needs watermark, the column it counts back from")
	case file.Has("overlap") && !ok:
		c.add(at, "overlap: %q is not an overlap: write a whole number of minutes, hours or days, such as 2 hours, or a whole number alone where the watermark is a number, each from 1 to 999,999", file.Overlap)
	}
}

// strategyColumns checks the list of columns that one strategy needs and no
// other takes: written under key, each a what.
func (c check) strategyColumns(file *PipelineFile, strategy, key, what string, columns []string) {
	switch takes := file.Strategy == strategy; {
	case takes && !file.seen[key]:
		c.add(file.At("strategy"), "strategy: %s needs %s, the list of %ss", strategy, key, what)
	case !takes && file.seen[key]:
		c.add(file.At(key), "%s: only strategy %s takes %s", key, strategy, key)
	case takes && file.Has(key) && len(columns) == 0:
		c.add(file.At(key), "%s: at least one %s is needed", key, what)
	default:
		c.columnList(file, key, columns)
	}
}

// columnList checks a list of extract columns: no empty name and no column
// twice. Columns match ignoring case.
func (c check) columnList(file *PipelineFile, key string, columns []string) {
	if !file.Has(key) {
		return
	}
	seen := map[string]bool{}
	for i, column := range columns {
		folded := strings.ToLower(column)
		switch {
		case column == "":
			c.add(file.ItemAt(key, i), "%s: a column name must not be empty", key)
		case seen[folded]:
			c.add(file.ItemAt(key, i), "%s: %q is listed twice; columns match ignoring case", key, column)
		}
		seen[folded] = true
	}
}

// overrides checks the column overrides.
func (c check) overrides(file *PipelineFile) {
	names := slices.SortedFunc(maps.Keys(file.Columns), func(a, b string) int {
		pa, pb := file.Columns[a].Pos(), file.Columns[b].Pos()
		if pa.Line != pb.Line {
			return pa.Line - pb.Line
		}
		return pa.Column - pb.Column
	})
	seen := map[string]bool{}
	for _, name := range names {
		override := file.Columns[name]
		folded := strings.ToLower(name)
		switch {
		case name == "":
			c.add(override.Pos(), "columns: a column name must not be empty")
		case seen[folded]:
			c.add(override.Pos(), "columns: %q is listed twice; columns match ignoring case", name)
		}
		seen[folded] = true

		if override.short && file.seen["files"] {
			continue // the files key is refused here, and its columns with it
		}
		if override.short {
			// The type alone is how a pipeline that reads data files lists a
			// column: a column override stays a mapping.
			c.add(override.At("type"), "%s: expected a mapping of keys, found %s", name, strconv.Quote(override.Type))
			continue
		}
		for _, key := range fileColumnKeyNames {
			if override.seen[key] {
				c.add(override.At(key), "%[1]s: only a column of a pipeline that reads data files takes %[1]s", key)
			}
		}
		ofFiles := false
		for _, key := range append(slices.Clone(foundByKeys), "from", "format") {
			if override.seen[key] && !file.seen["files"] {
				c.add(override.At(key), "%[1]s: only a pipeline that reads data files takes %[1]s", key)
				ofFiles = true
			}
		}
		if !ofFiles && !override.seen["type"] && !override.seen["nullable"] {
			c.add(override.Pos(), "%s: a column override gives a type, nullable, or both", name)
		}
		if override.Has("type") {
			if _, err := definition.ParseWritableType(override.Type); err != nil {
				c.add(override.At("type"), "type: %v", err)
			}
		}
	}
}

// Target is a pipeline's target as written: two parts or three.
type Target struct {
	// Database is empty for a two-part name, which uses the environment's
	// default database.
	Database, Schema, Table string
}

// ReservedTablePrefix starts the name of every load table; no target may
// take a name that starts with it.
const ReservedTablePrefix = "scoot_load_"

var regularIdentifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// ParseTarget reads a target written schema.table or database.schema.table.
func ParseTarget(written string) (Target, error) {
	target, fault := parseTarget(written)
	if fault != "" {
		return Target{}, errors.New("target: " + fault)
	}
	return target, nil
}

func parseTarget(written string) (Target, string) {
	parts := strings.Split(written, ".")
	if len(parts) != 2 && len(parts) != 3 || slices.Contains(parts, "") {
		return Target{}, strconv.Quote(written) + " is not schema.table or database.schema.table"
	}
	for _, part := range parts {
		if !regularIdentifier.MatchString(part) || len(part) > 128 {
			return Target{}, strconv.Quote(part) + " is not a regular identifier: letters, digits and underscores, starting with a letter or an underscore, at most 128 characters"
		}
	}
	target := Target{Schema: parts[len(parts)-2], Table: parts[len(parts)-1]}
	if len(parts) == 3 {
		target.Database = parts[0]
	}
	if strings.HasPrefix(strings.ToLower(target.Table), ReservedTablePrefix) {
		return Target{}, "a table name starting with " + ReservedTablePrefix + " is reserved for scoot's load tables"
	}
	return target, ""
}

// validateTargets checks that no two pipelines share a target, compared
// ignoring case after filling in the default database, in every environment.
func (l *loader) validateTargets(pipelines []*Pipeline) {
	type placed struct {
		pipeline *Pipeline
		target   Target
	}
	envs := slices.Sorted(maps.Keys(l.project.File.Environments))
	var earlier []placed
	for _, pipeline := range pipelines {
		if !pipeline.File.Has("target") {
			continue
		}
		target, fault := parseTarget(strings.ToLower(pipeline.File.Target))
		if fault != "" {
			continue
		}
		for _, other := range earlier {
			full, where, shared := sharedTarget(target, other.target, envs, l.project.File.Environments)
			if !shared {
				continue
			}
			check{l, pipeline.Path}.add(pipeline.File.At("target"), "target: %s is also the target of pipeline %q (%s)%s; no two pipelines may share a target",
				full, other.pipeline.Name, other.pipeline.Path, where)
			break
		}
		earlier = append(earlier, placed{pipeline, target})
	}
}

// sharedTarget reports whether two lower-cased targets are the same table in
// some environment, the name they share, and " in environment …" when that
// depends on the environment's default database.
func sharedTarget(a, b Target, envs []string, environments map[string]*Environment) (full, where string, shared bool) {
	if a.Schema != b.Schema || a.Table != b.Table {
		return "", "", false
	}
	if (a.Database == "") == (b.Database == "") {
		if a.Database != b.Database {
			return "", "", false
		}
		return a.String(), "", true
	}
	// One names its database and the other takes the default.
	database := a.Database + b.Database
	var in []string
	for _, name := range envs {
		// A default database given by reference is not known until the run.
		if def := environments[name].Database; def.IsLiteral() && strings.ToLower(def.Literal) == database {
			in = append(in, name)
		}
	}
	if len(in) == 0 {
		return "", "", false
	}
	word := " in environment "
	if len(in) > 1 {
		word = " in environments "
	}
	return Target{Database: database, Schema: a.Schema, Table: a.Table}.String(), word + keyList(in), true
}

// SharedTargets are the problems of pipelines that share a target in an
// environment whose default database is a variable holding database: what
// validate could not compare until the variable was read. A pipeline that
// names the database and one that takes the default are the same table when
// the two names match ignoring case.
func (p *Project) SharedTargets(environment *Environment, database string) []engine.Problem {
	if !environment.Database.IsRef() {
		return nil
	}
	var problems []engine.Problem
	earlier := map[Target]*Pipeline{}
	for _, pipeline := range p.Pipelines {
		target, fault := parseTarget(strings.ToLower(pipeline.File.Target))
		if fault != "" {
			continue
		}
		if target.Database == "" {
			target.Database = strings.ToLower(database)
		}
		if other, shared := earlier[target]; shared {
			at := pipeline.File.At("target")
			problems = append(problems, engine.Problem{
				Path: pipeline.Path, Line: at.Line, Column: at.Column,
				Message: fmt.Sprintf("target: %s is also the target of pipeline %q (%s) when %s holds the default database %s; no two pipelines may share a target",
					target, other.Name, other.Path, environment.Database.Env, database),
			})
			continue
		}
		earlier[target] = pipeline
	}
	return problems
}

// String is the target as written: two parts or three.
func (t Target) String() string {
	if t.Database == "" {
		return t.Schema + "." + t.Table
	}
	return t.Database + "." + t.Schema + "." + t.Table
}
