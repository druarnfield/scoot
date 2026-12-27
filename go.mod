module github.com/druarnfield/scoot

go 1.27

// SQL Server 2017 can make itself a certificate with a negative serial number,
// which Go refuses while parsing it, trusted or not. Scoot connected to such
// a server through the mssql extension, and still does (Go drivers spec #209,
// change 6).
godebug x509negativeserial=1

require (
	github.com/Azure/go-ntlmssp v0.1.2-0.20261111092545-5846b35b583b
	// The streaming scan (internal/duck), which the load reads the extract
	// with and a CSV data file's text is read with, runs on
	// duckdb_execute_prepared_streaming, a C API call the bindings mark
	// deprecated: a move to a new DuckDB must check that the call is still
	// there, or move the scan to what replaces it.
	github.com/duckdb/duckdb-go-bindings v0.20001.0
	github.com/duckdb/duckdb-go/v2 v2.20001.0
	// klauspost/compress decompresses a .zst data file for scoot's own scan of
	// it (internal/fileread); the standard library has no zstd.
	github.com/klauspost/compress v1.19.2
	github.com/microsoft/go-mssqldb v1.12.0
	github.com/pkg/sftp v1.13.13
	github.com/sijms/go-ora/v3 v3.0.2-0.20261219212846-827975e1f242
	go.yaml.in/yaml/v4 v4.0.0
	golang.org/x/crypto v0.62.0
	golang.org/x/sys v0.51.0
)

require (
	github.com/apache/arrow-go/v18 v18.5.2 // indirect
	github.com/aws/aws-sdk-go-v2 v1.51.2 // indirect
	github.com/aws/aws-sdk-go-v2/aws/protocol/eventstream v1.8.2 // indirect
	github.com/aws/aws-sdk-go-v2/internal/configsources v1.5.20 // indirect
	github.com/aws/aws-sdk-go-v2/internal/endpoints/v2 v2.8.20 // indirect
	github.com/aws/aws-sdk-go-v2/internal/v4a v1.5.20 // indirect
	github.com/aws/aws-sdk-go-v2/service/internal/accept-encoding v1.13.32 // indirect
	github.com/aws/aws-sdk-go-v2/service/internal/checksum v1.11.21 // indirect
	github.com/aws/aws-sdk-go-v2/service/internal/presigned-url v1.14.20 // indirect
	github.com/aws/aws-sdk-go-v2/service/internal/s3shared v1.21.2 // indirect
	github.com/aws/aws-sdk-go-v2/service/s3 v1.119.3 // indirect
	github.com/aws/smithy-go v1.32.0 // indirect
	github.com/go-viper/mapstructure/v2 v2.5.0 // indirect
	github.com/goccy/go-json v0.12.0 // indirect
	github.com/golang-sql/civil v0.0.0-20220223132316-b832511892a9 // indirect
	github.com/golang-sql/sqlexp v0.1.0 // indirect
	github.com/google/flatbuffers v25.12.19+incompatible // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/klauspost/cpuid/v2 v2.4.2 // indirect
	github.com/kr/fs v0.1.0 // indirect
	github.com/pierrec/lz4/v4 v4.1.33 // indirect
	github.com/shopspring/decimal v1.4.0 // indirect
	github.com/zeebo/xxh3 v1.1.0 // indirect
	go.duckdb.org/libduckdb/darwin-amd64 v0.20001.0 // indirect
	go.duckdb.org/libduckdb/darwin-arm64 v0.20001.0 // indirect
	go.duckdb.org/libduckdb/linux-amd64 v0.20001.0 // indirect
	go.duckdb.org/libduckdb/linux-arm64 v0.20001.0 // indirect
	go.duckdb.org/libduckdb/windows-amd64 v0.20001.0 // indirect
	golang.org/x/exp v0.0.0-20260112195511-716be5621a96 // indirect
	golang.org/x/mod v0.43.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/telemetry v0.0.0-20261116191925-e77a43154acb // indirect
	golang.org/x/text v0.45.0 // indirect
	golang.org/x/tools v0.53.0 // indirect
	golang.org/x/xerrors v0.0.0-20240903120638-7835f813f4da // indirect
)

// The changed drivers are held in the repo, upstream with scoot's patches
// (ADR 0019); internal/tools/thirdparty rebuilds each from the Go proxy.
replace github.com/sijms/go-ora/v3 => ./third_party/go-ora

// The changed go-mssqldb, the same way.
replace github.com/microsoft/go-mssqldb => ./third_party/go-mssqldb
