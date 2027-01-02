package project

import (
	"fmt"
	"github.com/druarnfield/scoot/internal/filepattern"

	"go.yaml.in/yaml/v4"
)

// The types in this file are the schema of the project files: the decoder
// reads a file by walking one of them, so a key a type does not declare is an
// unknown key. A `yaml` tag names the key; `scoot:"required"` makes it
// required and `scoot:"ref"` makes it only ever an {env: NAME} reference.
// `default`, `minimum`, `pattern` and `maxLength` tags carry through to the published
// JSON Schema (see jsonschema.go), which is generated from these types.

// ProjectFile is scoot_project.yaml.
type ProjectFile struct {
	Fields `yaml:"-"`

	Name string `yaml:"name" scoot:"required"`
	// Engine is the engine version the project is written for. It must equal
	// the running engine's version exactly.
	Engine             string                  `yaml:"engine" scoot:"required"`
	DefaultEnvironment string                  `yaml:"default_environment" scoot:"required"`
	Environments       map[string]*Environment `yaml:"environments" scoot:"required"`
}

// Environment is one entry of the project file's `environments`: the SQL
// Server instance the targets are on.
type Environment struct {
	Fields `yaml:"-"`

	Host Value[string] `yaml:"host" scoot:"required"`
	// Port defaults to 1433.
	Port Value[int] `yaml:"port" default:"1433"`
	// Database is the default database: the one a two-part target is in.
	Database Value[string] `yaml:"database" scoot:"required"`
	// Authentication is one of AuthenticationValues and defaults to
	// password. User and Password are required unless it is the literal
	// windows, which refuses them (authentication.go).
	Authentication Value[string] `yaml:"authentication" default:"\"password\""`
	User           Value[string] `yaml:"user"`
	Password       Value[string] `yaml:"password" scoot:"ref"`
	// TrustServerCertificate defaults to false.
	TrustServerCertificate Value[bool]   `yaml:"trust_server_certificate" default:"false"`
	HostNameInCertificate  Value[string] `yaml:"host_name_in_certificate"`
	// The encryption keys beside those two (ADR 0017). Encrypt is one of
	// EncryptValues and defaults to mandatory.
	Encrypt Value[string] `yaml:"encrypt" default:"\"mandatory\""`
	// Certificate and ServerCertificate are the paths of a CA file and of
	// the one certificate the server must present.
	Certificate       Value[string] `yaml:"certificate" pattern:"\\.([Pp][Ee][Mm]|[Dd][Ee][Rr])$"`
	ServerCertificate Value[string] `yaml:"server_certificate" pattern:"\\.([Pp][Ee][Mm]|[Dd][Ee][Rr])$"`
	// TLSMin is one of TLSVersions. Unset is Go's default, 1.2.
	TLSMin Value[string] `yaml:"tls_min"`
	// CreateSchemas defaults to true.
	CreateSchemas bool `yaml:"create_schemas" default:"true"`
	// LockWaitSeconds defaults to 60.
	LockWaitSeconds int `yaml:"lock_wait_seconds" default:"60"`
	// LoadConnections defaults to 8.
	LoadConnections int `yaml:"load_connections" default:"8"`
	// RetentionDays is the retention period. Unset keeps everything.
	RetentionDays int `yaml:"retention_days" minimum:"7"`
}

// The values of a source file's `type`.
const (
	SourceOracle    = "oracle"
	SourceSQLServer = "sqlserver"
	SourceSSAS      = "ssas"
	// SourceLocal is a file source on the machine's own disk, a mounted
	// share included.
	SourceLocal = "local"
	// SourceSFTP is a file source on an SSH server, reached over SFTP.
	SourceSFTP = "sftp"
	// SourceFTP is a file source on an FTP server, over FTPS or plain FTP.
	SourceFTP = "ftp"
	// SourceS3 is a file source in a bucket of S3, or of a store that
	// speaks its protocol.
	SourceS3 = "s3"
)

// OracleSource is a source file whose `type` is oracle.
type OracleSource struct {
	Fields `yaml:"-"`

	Type string        `yaml:"type" scoot:"required"`
	Host Value[string] `yaml:"host" scoot:"required"`
	// Port defaults to 1521.
	Port        Value[int]    `yaml:"port" default:"1521"`
	ServiceName Value[string] `yaml:"service_name" scoot:"required"`
	User        Value[string] `yaml:"user" scoot:"required"`
	Password    Value[string] `yaml:"password" scoot:"required,ref"`
	// The encryption keys (ADR 0017). TCPS defaults to false; the two after
	// it are about its certificate and need it.
	TCPS                   Value[bool] `yaml:"tcps" default:"false"`
	TrustServerCertificate Value[bool] `yaml:"trust_server_certificate" default:"false"`
	// Wallet is a directory that holds an auto-login cwallet.sso.
	Wallet Value[string] `yaml:"wallet"`
	// NativeEncryption and DataIntegrity are each one of NativeLevels and
	// default to accepted.
	NativeEncryption Value[string] `yaml:"native_encryption" default:"\"accepted\""`
	DataIntegrity    Value[string] `yaml:"data_integrity" default:"\"accepted\""`
}

// The levels of Oracle's native network encryption and data integrity.
const (
	NativeAccepted  = "accepted"
	NativeRejected  = "rejected"
	NativeRequested = "requested"
	NativeRequired  = "required"
)

// NativeLevels are the values of native_encryption and data_integrity.
var NativeLevels = []string{NativeAccepted, NativeRejected, NativeRequested, NativeRequired}

// SQLServerSource is a source file whose `type` is sqlserver.
type SQLServerSource struct {
	Fields `yaml:"-"`

	Type string        `yaml:"type" scoot:"required"`
	Host Value[string] `yaml:"host" scoot:"required"`
	// Port defaults to 1433.
	Port     Value[int]    `yaml:"port" default:"1433"`
	Database Value[string] `yaml:"database" scoot:"required"`
	// Authentication is one of AuthenticationValues and defaults to
	// password. User and Password are required unless it is the literal
	// windows, which refuses them (authentication.go).
	Authentication Value[string] `yaml:"authentication" default:"\"password\""`
	User           Value[string] `yaml:"user"`
	Password       Value[string] `yaml:"password" scoot:"ref"`
	// TrustServerCertificate defaults to false.
	TrustServerCertificate Value[bool]   `yaml:"trust_server_certificate" default:"false"`
	HostNameInCertificate  Value[string] `yaml:"host_name_in_certificate"`
	// The encryption keys beside those two (ADR 0017). Encrypt is one of
	// EncryptValues and defaults to mandatory.
	Encrypt Value[string] `yaml:"encrypt" default:"\"mandatory\""`
	// Certificate and ServerCertificate are the paths of a CA file and of
	// the one certificate the server must present.
	Certificate       Value[string] `yaml:"certificate" pattern:"\\.([Pp][Ee][Mm]|[Dd][Ee][Rr])$"`
	ServerCertificate Value[string] `yaml:"server_certificate" pattern:"\\.([Pp][Ee][Mm]|[Dd][Ee][Rr])$"`
	// TLSMin is one of TLSVersions. Unset is Go's default, 1.2.
	TLSMin Value[string] `yaml:"tls_min"`
}

// SSASSource is a source file whose `type` is ssas: SQL Server Analysis
// Services, in either server mode.
type SSASSource struct {
	Fields `yaml:"-"`

	Type string        `yaml:"type" scoot:"required"`
	Host Value[string] `yaml:"host" scoot:"required"`
	// At most one of Port and Instance is given. With neither the port is
	// 2383; with an instance the port is looked up.
	Port     Value[int]    `yaml:"port" default:"2383"`
	Instance Value[string] `yaml:"instance"`
	Database Value[string] `yaml:"database" scoot:"required"`
	// User is written as Windows writes it: DOMAIN\user or user@domain.
	User     Value[string] `yaml:"user" scoot:"required"`
	Password Value[string] `yaml:"password" scoot:"required,ref"`
	// ChunkConnections is the limit on chunks read at once. It defaults to 4.
	ChunkConnections int `yaml:"chunk_connections" default:"4" minimum:"1"`
	// TimeLimitMinutes is the time limit for one statement. It defaults to
	// 30 and cannot be turned off.
	TimeLimitMinutes int `yaml:"time_limit_minutes" default:"30" minimum:"1"`
	// ResponseEncoding is what a statement's reply is asked to come as, one
	// of ResponseEncodings (the SSAS reader spec #581, section 8). It
	// defaults to text and is a plain value: it takes no reference.
	ResponseEncoding string `yaml:"response_encoding" default:"\"text\""`
}

// The values of an SSAS source's `response_encoding`.
const (
	ResponseBinary = "binary"
	ResponseText   = "text"
)

// ResponseEncodings are the values of response_encoding.
var ResponseEncodings = []string{ResponseBinary, ResponseText}

// LocalSource is a source file whose `type` is local: a folder of data
// files, which the operating system has mounted if it is a share.
type LocalSource struct {
	Fields `yaml:"-"`

	Type string `yaml:"type" scoot:"required"`
	// Root is the folder every file pattern of the source is written from.
	// It is an absolute path.
	Root Value[string] `yaml:"root" scoot:"required"`
}

// SFTPSource is a source file whose `type` is sftp: a folder of data files
// on an SSH server (ADR 0028). It logs in one way, with Password or with
// PrivateKey, and checks the server's host key one way, by HostKey, by
// KnownHosts or, under TrustHostKey, not at all.
type SFTPSource struct {
	Fields `yaml:"-"`

	Type string        `yaml:"type" scoot:"required"`
	Host Value[string] `yaml:"host" scoot:"required"`
	// Port defaults to 22.
	Port Value[int]    `yaml:"port" default:"22"`
	User Value[string] `yaml:"user" scoot:"required"`
	// Root is the folder on the server every file pattern of the source is
	// written from.
	Root     Value[string] `yaml:"root" scoot:"required"`
	Password Value[string] `yaml:"password" scoot:"ref"`
	// PrivateKey is the key's text, not the path of its file, and
	// PrivateKeyPassphrase what it is encrypted under, when it is.
	PrivateKey           Value[string] `yaml:"private_key" scoot:"ref"`
	PrivateKeyPassphrase Value[string] `yaml:"private_key_passphrase" scoot:"ref"`
	// HostKey is the server's public key as ssh-keyscan prints it, or a list
	// of them for a server that is changing keys.
	HostKey Texts `yaml:"host_key"`
	// KnownHosts is the path of an OpenSSH known_hosts file.
	KnownHosts Value[string] `yaml:"known_hosts"`
	// TrustHostKey, when true, skips the check of the host key.
	TrustHostKey bool `yaml:"trust_host_key"`
}

// FTPSource is a source file whose `type` is ftp: a folder of data files on an
// FTP server (ADR 0028). Its data connections are encrypted whenever its
// control connection is, and are always passive.
type FTPSource struct {
	Fields `yaml:"-"`

	Type string        `yaml:"type" scoot:"required"`
	Host Value[string] `yaml:"host" scoot:"required"`
	// Port defaults to 21, or to 990 under encrypt: implicit, so it states no
	// one default.
	Port Value[int]    `yaml:"port"`
	User Value[string] `yaml:"user" scoot:"required"`
	// Password is an anonymous server's too, which takes any.
	Password Value[string] `yaml:"password" scoot:"required,ref"`
	// Root is the folder on the server every file pattern of the source is
	// written from.
	Root Value[string] `yaml:"root" scoot:"required"`
	// Encrypt is one of FTPEncryptValues and defaults to explicit.
	Encrypt Value[string] `yaml:"encrypt" default:"\"explicit\""`
	// The four certificate keys, with ADR 0017's meanings. They need TLS.
	TrustServerCertificate Value[bool]   `yaml:"trust_server_certificate" default:"false"`
	HostNameInCertificate  Value[string] `yaml:"host_name_in_certificate"`
	// Certificate is the path of a CA file.
	Certificate Value[string] `yaml:"certificate" pattern:"\\.([Pp][Ee][Mm]|[Dd][Ee][Rr])$"`
	// TLSMin is one of TLSVersions. Unset is Go's default, 1.2.
	TLSMin Value[string] `yaml:"tls_min"`
}

// S3Source is a source file whose `type` is s3: a bucket, or a folder in
// one, on S3 or on a store that speaks its protocol (ADR 0028). Its keys are
// its only credential: nothing of the machine it runs on is read.
type S3Source struct {
	Fields `yaml:"-"`

	Type   string        `yaml:"type" scoot:"required"`
	Bucket Value[string] `yaml:"bucket" scoot:"required"`
	// Root is a folder in the bucket, which every file pattern of the
	// source is written from. Without it that is the bucket itself.
	Root Value[string] `yaml:"root"`
	// Region is always given: a store may refuse one it does not use.
	Region Value[string] `yaml:"region" scoot:"required"`
	// Endpoint is the URL of a store that is not S3 itself. Its scheme says
	// whether the connection is encrypted.
	Endpoint Value[string] `yaml:"endpoint"`
	// PathStyle asks for the bucket in the URL's path and not in its host
	// name. It defaults to false and is never guessed from Endpoint.
	PathStyle bool `yaml:"path_style" default:"false"`
	// AccessKeyID is treated as a user is: it may be printed.
	AccessKeyID     Value[string] `yaml:"access_key_id" scoot:"required"`
	SecretAccessKey Value[string] `yaml:"secret_access_key" scoot:"required,ref"`
	SessionToken    Value[string] `yaml:"session_token" scoot:"ref"`
	// The certificate keys, over HTTPS, with the meanings they have for a
	// SQL Server (ADR 0017). TrustServerCertificate defaults to false.
	TrustServerCertificate Value[bool]   `yaml:"trust_server_certificate" default:"false"`
	HostNameInCertificate  Value[string] `yaml:"host_name_in_certificate"`
	// Certificate is the path of a CA file, which replaces the system's.
	Certificate Value[string] `yaml:"certificate" pattern:"\\.([Pp][Ee][Mm]|[Dd][Ee][Rr])$"`
	// TLSMin is one of TLSVersions. Unset is Go's default, 1.2.
	TLSMin Value[string] `yaml:"tls_min"`
}

// The values of a pipeline's `format`: how its data files are read.
const (
	FormatCSV     = "csv"
	FormatParquet = "parquet"
	FormatExcel   = "excel"
)

// formats are all of them, in the order a message lists them, and
// builtFormats those this engine reads: a pipeline of any other is refused
// by name until its format is built.
var (
	formats      = []string{FormatCSV, FormatParquet, FormatExcel}
	builtFormats = []string{FormatCSV, FormatExcel, FormatParquet}
)

// The values of a pipeline's `strategy`. scoot's records hold them, so none
// is ever renamed (docs/maintainers/changing-the-records.md).
const (
	StrategyFull         = "full"
	StrategyAppend       = "append"
	StrategyGroupReplace = "group_replace"
	StrategyMerge        = "merge"
)

// strategies are all of them, in the order a message lists them.
var strategies = []string{StrategyFull, StrategyAppend, StrategyGroupReplace, StrategyMerge}

// The values of a merge pipeline's `duplicate_keys`: what two rows of one
// extract with the same key do. DuplicatesFail, the default, fails the
// pipeline run; DuplicatesNewest keeps the row with the greatest watermark.
const (
	DuplicatesFail   = "fail"
	DuplicatesNewest = "newest"
)

// The values of a pipeline's `language`: what the statement sent to an SSAS
// source is written in. A query file's extension is its language's name.
const (
	LanguageDAX = "dax"
	LanguageMDX = "mdx"
)

// PipelineFile is one file under pipelines/.
type PipelineFile struct {
	Fields `yaml:"-"`

	Source string `yaml:"source" scoot:"required" pattern:"^[a-z][a-z0-9_]*$" maxLength:"64"`
	// Exactly one of Table, Query, QueryFile and Files is given. An SSAS
	// source has no Table, and its QueryFile ends .dax or .mdx where
	// another's ends .sql. A file source takes Files alone.
	Table     string `yaml:"table"`
	Query     string `yaml:"query"`
	QueryFile string `yaml:"query_file" pattern:"\\.(sql|dax|mdx)$"`
	// Files is the file pattern of a pipeline that reads data files, written
	// from its source's root, and Format how they are read. The two are
	// given together.
	Files  string `yaml:"files"`
	Format string `yaml:"format"`
	// Except are file patterns without name parts: a data file that fits one
	// is not a matching file.
	Except []string `yaml:"except"`
	// NoFiles is ok where no matching file is a success that changes
	// nothing; without it, it is a failure.
	NoFiles string `yaml:"no_files"`
	// SettledFor is how long a data file must have gone unmodified before a
	// run reads it, as SettledForSyntax writes it: 15m.
	SettledFor string `yaml:"settled_for"`
	// CSV is how the files of format csv are written.
	CSV *CSV `yaml:"csv"`
	// Excel is the block of a pipeline that reads a workbook's sheet table.
	Excel *Excel `yaml:"excel"`
	// Language is the language of an SSAS pipeline's statement, dax or mdx.
	Language string `yaml:"language"`
	// Target is schema.table or database.schema.table, as written.
	Target   string   `yaml:"target" scoot:"required" pattern:"^[A-Za-z_][A-Za-z0-9_]*(\\.[A-Za-z_][A-Za-z0-9_]*){1,2}$"`
	Strategy string   `yaml:"strategy" scoot:"required"`
	GroupBy  []string `yaml:"group_by"`
	// Key is a merge pipeline's: the columns that identify one row.
	Key []string `yaml:"key"`
	// Watermark is the column a merge pipeline reads on from: each extract
	// starts at the greatest value the one before it found there.
	Watermark string `yaml:"watermark"`
	// DuplicateKeys is what a merge does with two rows of one extract that
	// have the same key.
	DuplicateKeys string `yaml:"duplicate_keys" default:"\"fail\""`
	// Overlap is how far below the watermark each extract starts, as
	// source.ParseOverlap reads it: 2 hours, or 100 for a number.
	Overlap        string                     `yaml:"overlap"`
	Tags           []string                   `yaml:"tags" pattern:"^[a-z][a-z0-9_]*$" maxLength:"64"`
	Protected      bool                       `yaml:"protected" default:"false"`
	AllowEmpty     bool                       `yaml:"allow_empty" default:"false"`
	ClusteredIndex []string                   `yaml:"clustered_index"`
	Columns        map[string]*ColumnOverride `yaml:"columns"`
	// Chunks, Rename and TimeLimitMinutes are an SSAS pipeline's only.
	Chunks *Chunks `yaml:"chunks"`
	// Rename is the target column name of a server column, by the server's
	// name.
	Rename map[string]string `yaml:"rename"`
	// TimeLimitMinutes overrides the source's.
	TimeLimitMinutes int `yaml:"time_limit_minutes" minimum:"1"`
	// DependsOn is reserved: absent or empty.
	DependsOn []string `yaml:"depends_on"`
}

// The types of a listed chunk value.
const (
	ChunkText    = "text"
	ChunkInteger = "integer"
	ChunkDate    = "date"
)

// Chunks is a pipeline's `chunks`: the chunk values, or the values statement
// that returns them. Exactly one of Values, Query and QueryFile is given.
type Chunks struct {
	Fields `yaml:"-"`

	// Type is the type of the listed values, and is given with them only.
	Type string `yaml:"type"`
	// Values are the chunk values as written, in the order they are read.
	Values    []string `yaml:"values"`
	Query     string   `yaml:"query"`
	QueryFile string   `yaml:"query_file" pattern:"\\.(dax|mdx)$"`
}

// CSV is a pipeline's `csv` block: how its CSV files are written. Nothing is
// taken from a file: a key that is not given has a fixed default.
type CSV struct {
	Fields `yaml:"-"`

	// The dialect (ADR 0025): how a file is split into records and fields.
	// Delimiter is one character or delimiterWord, Quote one or noQuoteWord,
	// and Escape one, or the quote doubled when it is not given.
	Delimiter string `yaml:"delimiter" default:"\",\""`
	Quote     string `yaml:"quote" default:"\"\\\"\""`
	Escape    string `yaml:"escape"`
	// HeaderRows is 1, or 0 where a file has no header and its columns are
	// found by position. SkipRows are the lines above it.
	HeaderRows int    `yaml:"header_rows" default:"1" minimum:"0" maximum:"1"`
	SkipRows   int    `yaml:"skip_rows" default:"0" minimum:"0"`
	Encoding   string `yaml:"encoding" default:"\"utf-8\""`

	// The conversion's keys (ADR 0026), given once for every column. A
	// column's own key replaces the block's.
	DecimalMark   string   `yaml:"decimal_mark"`
	ThousandsMark string   `yaml:"thousands_mark"`
	Negative      []string `yaml:"negative"`
	Symbols       []string `yaml:"symbols"`
	Formats       []string `yaml:"formats"`
	// NullWords are the texts that are NULL in every column.
	NullWords []string `yaml:"null_words"`
}

// Excel is a pipeline's `excel` block: which sheet of a workbook is read and
// which of its rows count (file sources spec #394, section 10).
type Excel struct {
	Fields `yaml:"-"`

	// Sheet is a sheet's name, or a pattern in Excel's wildcards that
	// exactly one sheet fits. Without it the workbook must hold exactly one
	// sheet a pipeline can read that is not hidden, or none of those and
	// exactly one that is.
	Sheet string `yaml:"sheet"`
	// Sheets is a sheet pattern, which may hold name parts: every sheet
	// that fits it is read. It is given in place of Sheet.
	Sheets string `yaml:"sheets"`
	// ExcelTable, NamedRange and Range narrow where scoot looks, and at most
	// one is given: an Excel table by its name, a defined name, or a range
	// such as B:J.
	ExcelTable string `yaml:"excel_table"`
	NamedRange string `yaml:"named_range"`
	Range      string `yaml:"range"`
	// Password opens an encrypted workbook. It is a secret: only ever a
	// reference to an environment variable.
	Password Value[string] `yaml:"password" scoot:"ref"`
	// HeaderRows is how many rows deep the header is, or 0 where the sheet
	// table has none and every column is found by its letter.
	HeaderRows int `yaml:"header_rows" default:"1" minimum:"0" maximum:"10"`
	// EveryRowHas are the columns every row of data holds: a row without
	// one fails the pipeline run unless DropRows drops it.
	EveryRowHas []string `yaml:"every_row_has" scoot:"required"`
	// DropRows are texts: a row with a cell that reads like one is dropped.
	DropRows []string `yaml:"drop_rows"`
	// EndsAt is a text: the row that holds it, and all below, are not read.
	EndsAt string `yaml:"ends_at"`
	// EndsAtBlankRow ends the table at the first blank row.
	EndsAtBlankRow bool `yaml:"ends_at_blank_row" default:"false"`

	// NullWords are the texts that are NULL in every column. They take
	// Excel's errors too: "#N/A".
	NullWords []string `yaml:"null_words"`
	// The conversion's keys (ADR 0026), given once for every column. A
	// column's own key replaces the block's.
	DecimalMark   string   `yaml:"decimal_mark"`
	ThousandsMark string   `yaml:"thousands_mark"`
	Negative      []string `yaml:"negative"`
	Symbols       []string `yaml:"symbols"`
	Formats       []string `yaml:"formats"`
	// ShortDate is how a text column shows a cell under the system's short
	// date, the built-in number formats 14 and 22 (ADR 0029): a date in the
	// letters of formats.
	ShortDate string `yaml:"short_date"`
}

// ColumnOverride is one entry of a pipeline's `columns`: a type, a
// nullability, or both. On a pipeline that reads data files the entries are
// every column it loads, and one may be written as its type alone. A column
// of a Parquet file may give no type, and be written with nothing after its
// name.
type ColumnOverride struct {
	Fields `yaml:"-"`

	// Type is a SQL Server type written as in T-SQL, from the fixed list of
	// types scoot can write.
	Type     string `yaml:"type"`
	Nullable bool   `yaml:"nullable"`

	// How the column is found in a data file, on a pipeline that reads them.
	// Header is what its header reads where that is not its name: a text or
	// a pattern, or a list of either. Column is its place: a number from 1
	// in a CSV file and a letter in a workbook; with Header, both must hold.
	// Optional says a data file may lack it.
	Header   Texts       `yaml:"header"`
	Column   ColumnPlace `yaml:"column"`
	Optional bool        `yaml:"optional" default:"false"`

	// The keys of a workbook's column that does not come from one cell of
	// its row (file sources spec #394, section 10). FillDown gives a blank
	// cell the value above it. HeadingIn names the column a section heading
	// stands in, and Like the pattern such a heading reads like. RightOf is
	// a label above the table, whose value is the cell beside it.
	FillDown  bool   `yaml:"fill_down" default:"false"`
	HeadingIn string `yaml:"heading_in"`
	Like      string `yaml:"like"`
	RightOf   string `yaml:"right_of"`

	// The conversion's keys (ADR 0026): how the column's values are written
	// in a data file. Only a pipeline that reads data files takes them.
	DecimalMark   string   `yaml:"decimal_mark"`
	ThousandsMark string   `yaml:"thousands_mark"`
	Negative      []string `yaml:"negative"`
	Symbols       []string `yaml:"symbols"`
	Percent       bool     `yaml:"percent"`
	Duration      string   `yaml:"duration"`
	Formats       []string `yaml:"formats"`
	Yes           []string `yaml:"yes"`
	No            []string `yaml:"no"`
	// Serials is false where no stored number of a workbook's date or time
	// column is a date serial.
	Serials bool `yaml:"serials" default:"true"`
	// ShortDate is how a text column of a workbook shows a cell under the
	// system's short date; it replaces the excel block's.
	ShortDate string `yaml:"short_date"`

	// The keys of a file column (ADR 0024), on a pipeline that reads data
	// files. From is what an entry's value is taken from in place of the
	// data, one of froms. Format is how the date of a name part is written
	// in the name, in the letters of formats.
	From   string `yaml:"from"`
	Format string `yaml:"format"`

	// short says the entry was written as its type alone.
	short bool
}

// decodeShort reads an entry written as its type alone, `units: int`, as the
// mapping `{type: int}` at the same place.
func (c *ColumnOverride) decodeShort(written string, name, value Pos) {
	c.Fields = Fields{self: name, at: map[string]Pos{"type": value}, seen: map[string]bool{"type": true}, entries: map[string][]string{}}
	c.Type, c.short = written, true
}

// ColumnPlace is an entry's `column`: where the column stands in a data
// file. A CSV file's is a number from 1 and a workbook's the column's
// letter, as Excel names it.
type ColumnPlace struct {
	// Number is the place from 1, whichever way it was written; 0 for
	// letters that name no column.
	Number int
	// Letters is the place as written, when it was not written as a number.
	Letters string
}

func (p *ColumnPlace) decodeNode(d *decoder, n *yaml.Node, key string) bool {
	if n.Kind != yaml.ScalarNode || isNull(n) {
		d.add(at(n), "%s: expected a number or a column's letter, found %s", key, describe(n))
		return false
	}
	if n.Style&quoted == 0 && wholeNumber.MatchString(n.Value) {
		number, ok := d.integer(n, key)
		p.Number = number
		return ok
	}
	p.Letters = n.Value
	p.Number, _ = filepattern.ColumnLetters(n.Value)
	return true
}

// Texts is a text, or a list of them.
type Texts []string

func (t *Texts) decodeNode(d *decoder, n *yaml.Node, key string) bool {
	items := []*yaml.Node{n}
	switch n.Kind {
	case yaml.SequenceNode:
		items = n.Content
	case yaml.MappingNode:
		d.add(at(n), "%s: expected a string or a list of them, found %s", key, describe(n))
		return false
	}
	ok := true
	for _, item := range items {
		if item.Kind == yaml.AliasNode {
			ok = false // reported by plain
			continue
		}
		s, itemOK := d.str(item, key)
		ok = ok && itemOK
		*t = append(*t, s)
	}
	return ok
}

// The words a key of the csv block takes in place of a character.
const (
	delimiterWord = "tab"
	noQuoteWord   = "none"
)

// encodings are the values of the csv block's `encoding`.
var encodings = []string{"utf-8", "utf-16", "latin-1", "windows-1252"}

// Pos is a place in a file. The zero Pos is no place.
type Pos struct {
	Line, Column int
}

// Fields records where a mapping and each of its keys were read from. Every
// schema type embeds it.
type Fields struct {
	self Pos
	// at holds the keys that were read without a problem, and the items of
	// their lists as "key[i]". The strings of a map are "key[name]".
	at map[string]Pos
	// seen holds every key the file gave, read or not.
	seen map[string]bool
	// entries holds, for a key whose value is a map, every name the file
	// gave under it, read or not.
	entries map[string][]string
}

// Pos is where the mapping is: its key for an entry of a map, otherwise its
// first key.
func (f *Fields) Pos() Pos { return f.self }

// Has reports whether the file gave the key and it was read without a
// problem. A key that is absent leaves its field at the zero value, which is
// not always the default.
func (f *Fields) Has(key string) bool {
	_, ok := f.at[key]
	return ok
}

// At is where the key's value is, or the mapping itself when the key is not
// there.
func (f *Fields) At(key string) Pos {
	if pos, ok := f.at[key]; ok {
		return pos
	}
	return f.self
}

// ItemAt is where item i of the key's list is.
func (f *Fields) ItemAt(key string, i int) Pos {
	if pos, ok := f.at[fmt.Sprintf("%s[%d]", key, i)]; ok {
		return pos
	}
	return f.At(key)
}

// Value is a connection value: a literal, or a reference to an environment
// variable written {env: NAME}. The zero Value is one the file did not give.
type Value[T string | int | bool] struct {
	// Literal is the value as written, when Env is empty.
	Literal T
	// Env names the environment variable the value is read from.
	Env string
	// Pos is where the value is; zero when the file did not give it.
	Pos Pos
}

// IsSet reports whether the file gave the value.
func (v Value[T]) IsSet() bool { return v.Pos != Pos{} }

// IsRef reports whether the value is a reference to an environment variable.
func (v Value[T]) IsRef() bool { return v.Env != "" }

// IsLiteral reports whether the file gave the value as a literal.
func (v Value[T]) IsLiteral() bool { return v.IsSet() && !v.IsRef() }
