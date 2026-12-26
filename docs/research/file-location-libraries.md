# Which Go libraries would read SFTP, FTP and S3, and what can each location say about a file?

Research for ticket #336, under the map #333 (file sources). Written 26 December 2026. No product code was written and scoot's `go.mod` was not touched.

## How to read the tags

Every claim carries one tag.

- **[read]** read in a source. The link is on the claim or in the Sources list at the end.
- **[inferred]** my reasoning from what I read, or general knowledge not checked against a source. Treat as a hypothesis for the spec to confirm.
- **[measured]** a throwaway build I made in the scratchpad, outside the repo. Nothing was run against a server.

Library facts are from the default branch or latest release on 26 December 2026: `pkg/sftp` v1.13.13, `jlaffaye/ftp` v0.2.4, `minio-go` v7.4.1, `aws-sdk-go-v2` `service/s3` v1.119.3 with `feature/s3/manager` v1.23.42, `hirochachacha/go-smb2` at its October 2026 head. Names of servers, buckets and files are made up or left out.

## The short answer

| Location | Library to use | Why in one line |
|---|---|---|
| SFTP | `github.com/pkg/sftp` on `golang.org/x/crypto/ssh` | The only serious choice. BSD-2-Clause, pure Go, listing returns size and mtime for every entry. |
| FTP and FTPS | `github.com/jlaffaye/ftp` | Supports implicit and explicit TLS, uses MLSD when the server has it, resumes with REST. The rival `secsy/goftp` has had no commit since May 2022. |
| S3 and compatibles | `minio-go` is the lighter fit; `aws-sdk-go-v2` is the safer one for real AWS | Both Apache-2.0, both pure Go, both about 4.4 MB over a bare binary. See the S3 section for the choice. |
| Local disk, SMB mount | the standard library `os` | An SMB mount is the local filesystem to scoot. `go-smb2` exists if scoot ever speaks SMB itself. |

What no location gives: a checksum of the whole file without fetching it, apart from S3. An ETag or checksum exists only on S3. SFTP and FTP give size and a modified time and nothing that proves the file is the same.

## Licence, pure Go, upkeep, size

| | Licence | Pure Go (ADR 0013) | Upkeep on 26 Dec 2026 | Binary added |
|---|---|---|---|---|
| `pkg/sftp` | BSD-2-Clause [read: [repo](https://github.com/pkg/sftp)] | Yes. `go.mod` needs only `kr/fs`, `x/crypto`, `x/sys`; no `import "C"` found in the tree [read: `go.mod`, grep] | Release v1.13.13 on 24 Nov 2026, last push 18 Dec 2026, 72 open issues [read: GitHub API] | +0.87 MB [measured] |
| `x/crypto/ssh` | BSD-3-Clause [read: [repo](https://github.com/golang/crypto)] | Yes (Go project) [inferred: no cgo seen in the `ssh` directory I read] | Pushed 22 Dec 2026 [read: GitHub API] | included above |
| `jlaffaye/ftp` | ISC [read: `LICENSE`] | Yes. `go.mod` has only test dependencies; no `import "C"` [read] | v0.2.4 on 22 Aug 2026, last push 22 Dec 2026, 40 open issues [read: GitHub API] | +1.38 MB [measured] |
| `secsy/goftp` | MIT [read: GitHub API] | Not checked | Last push 13 May 2022; pkg.go.dev shows a 2020 pseudo-version and says it is not the latest version of its module [read: [pkg.go.dev](https://pkg.go.dev/github.com/secsy/goftp)] | not measured |
| `aws-sdk-go-v2` (`service/s3`, `config`, `feature/s3/manager`) | Apache-2.0 [read: GitHub API, `LICENSE.txt`] | Yes. No cgo found in the modules I built [measured: `CGO_ENABLED=0` build succeeded] | A release on 23 Dec 2026 [read: GitHub API] | +4.49 MB; 19 dependency modules [measured] |
| `minio-go/v7` | Apache-2.0 [read: GitHub API] | Yes by default. Three files use cgo but carry `//go:build rdma`; a stub carries `!rdma` [read: `rdma.go`, `rdma_stub.go`]. `CGO_ENABLED=0` build succeeded [measured] | v7.4.1 on 12 Oct 2026, last push 24 Dec 2026 [read: GitHub API] | +4.37 MB [measured] |
| `hirochachacha/go-smb2` | BSD-2-Clause [read: GitHub API] | No `import "C"` found [read: grep]. It pulls `quic-go` and `lz4` | Last push 14 Nov 2026 [read: GitHub API]; `go.mod` says Go 1.27 [read] | not measured |

How the size was measured [measured]: five throwaway modules in the scratchpad, each a `main` that uses the library to list and (for S3) fetch, built with `CGO_ENABLED=0 go build -ldflags="-s -w"`. The bare program (net/http, crypto/tls and fmt only) was 3.75 MB; sftp 4.62 MB, ftp 5.12 MB, minio-go 8.12 MB, aws 8.24 MB. These are floors on a stripped pure-Go binary, not figures for scoot's own binary, which already links DuckDB and so already carries `net/http`, `crypto/tls` and `x/crypto`. The real added cost to scoot is smaller than the table says, because scoot's `go.mod` already lists `golang.org/x/crypto` and `klauspost/compress` [read: scoot `go.mod`]. Measure again on the real binary when a build is chosen.

Three notes on upkeep.

- `minio/minio`, the server, is marked archived on GitHub, last pushed 24 Apr 2026 [read: GitHub API]. `minio-go`, the client, is not archived and was pushed the day before this note. Whether the client keeps being kept up if the server is gone is **not established** and is a risk to weigh. The client talks to any S3-compatible store, not only MinIO [inferred from its API: custom endpoint, path-style lookup in `Options`].
- `minio-go`'s repository now contains files named `api-memory-*.go`, `api-prompt-*.go` and an `AGENTS.md` [read: directory listing]. They are extra API surface scoot would not call. They are compiled into the binary only if imported by the code path; the 4.37 MB figure above already includes whatever the linker kept [measured].
- `minio-go` needs Go 1.26 and `go-smb2` needs Go 1.27 [read: `go.mod`]. Scoot is on Go 1.27 [read: scoot `go.mod`], so both are fine.

Neither S3 library is in conflict with ADR 0013, which is about what the Linux binary loads at run time (glibc, libstdc++) [read: ADR 0013]. A pure-Go library adds nothing there [inferred].

## How each logs in

### SFTP (`pkg/sftp` on `x/crypto/ssh`)

`sftp.NewClient` takes an already-open `*ssh.Client`; all login is `x/crypto/ssh` [read: `client.go` line 214].

- Password: `ssh.Password`, `ssh.PasswordCallback` [read: `client_auth.go`].
- Key: `ssh.PublicKeys` with a `Signer` from `ssh.ParsePrivateKey`, or `ParsePrivateKeyWithPassphrase` for an encrypted key [read: `keys.go`].
- Agent: `ssh.PublicKeysCallback` fed by `x/crypto/ssh/agent.NewClient` over the `SSH_AUTH_SOCK` socket [read: `agent/client.go`; the socket wiring is [inferred]].
- Keyboard-interactive: `ssh.KeyboardInteractive` [read: `client_auth.go`].
- Host key checking: `ClientConfig.HostKeyCallback` is required. Dialling fails with "ssh: must specify HostKeyCallback" if it is nil [read: `client.go` line 78-80]. Options are `ssh.InsecureIgnoreHostKey`, `ssh.FixedHostKey(key)`, and `knownhosts.New(files...)` which reads an OpenSSH `known_hosts` file [read: `client.go`, `knownhosts/knownhosts.go`]. This matches ADR 0017's wish that scoot make no assumption: the library forces the author to choose, and scoot could expose the same three choices as named keys [inferred].
- A connection timeout is `ClientConfig.Timeout` [read: `client.go` line 217].
- Certificates (OpenSSH user certificates) are supported through `ssh.CertChecker` and certificate signers [read: `certs.go`]; not exercised.

### FTP and FTPS (`jlaffaye/ftp`)

- Plain password only: `ServerConn.Login(user, password)` sends `USER` then `PASS` [read: `ftp.go` line 394]. Anonymous is the same call with the conventional name [inferred]. There is no key, token or SASL.
- Implicit TLS: `DialWithTLS(cfg)`. The control connection is a TLS connection from the first byte, so the author supplies the implicit-FTPS port [read: `ftp.go` lines 150-165].
- Explicit TLS: `DialWithExplicitTLS(cfg)`. After the greeting it sends `AUTH TLS`, then upgrades the control connection [read: `ftp.go` lines 188-200].
- With either option set, `Login` also sends `PBSZ 0` and `PROT P` so data connections are encrypted [read: `ftp.go` lines 440-447]. RFC 4217 requires `PBSZ` before `PROT` and `PBSZ 0` for TLS [read: [RFC 4217](https://www.rfc-editor.org/rfc/rfc4217.html)].
- The RFC describes only the explicit (`AUTH TLS`) form; it does not mention implicit FTPS at all [read: RFC 4217]. Implicit FTPS is a convention, not a standard. Both are supported by this library [read].
- Certificate checking is the `*tls.Config` the author passes, so `ServerName`, `RootCAs`, `InsecureSkipVerify` and `MinVersion` all work [inferred; it is a standard `crypto/tls` config]. This lines up with ADR 0017's keys (`certificate`, `server_certificate`, `tls_min`) [inferred].
- Data connections open a fresh `tls.Client` per transfer with the same config [read: `ftp.go` lines 641-655]. Some servers (the RFC allows it) insist a data connection reuse the control connection's TLS session [read: RFC 4217: "It is reasonable for the server to insist that the data connection uses a TLS cached session"]. Whether the library reuses sessions is up to the config's `ClientSessionCache`; the library does not set one [read: no cache set in `ftp.go`]. So a server that demands session reuse may refuse the data connection unless the author sets a cache in the config. Whether that works in practice is **not established**.
- The library itself warns that `tls.DialWithDialer` hangs on some servers (proftpd, pure-ftpd) and works around it for data connections [read: comment in `ftp.go` line 640 onward, linking jlaffaye/ftp issue 282].
- Active mode is not offered. It uses EPSV then PASV, and has a switch to ignore the address a server reports in PASV (for NAT) [read: `DialWithDisabledEPSV`, `DialWithTrustPasvIP`].

### S3 with `aws-sdk-go-v2`

- Credentials follow the SDK's default chain via `config.LoadDefaultConfig`: environment, shared config and credentials files with profile (`config.WithSharedConfigProfile`), SSO, web identity, container and instance metadata roles, and role assumption through the profile [read: `config/load_options.go`; the module list in the built binary included `credentials`, `feature/ec2/imds`, `service/sso`, `service/ssooidc`, `service/sts`, `service/signin` [measured]]. Explicit keys: `credentials.NewStaticCredentialsProvider` [inferred; standard SDK call, not opened].
- Custom endpoint: `config.WithBaseEndpoint(url)` or the `AWS_ENDPOINT_URL` environment variable; `s3.Options.BaseEndpoint` [read: `load_options.go` line 1247, `env_config.go` line 76, `options.go` line 39]. Path-style addressing: `s3.Options.UsePathStyle` [read: `options.go` line 169]. S3-compatible stores usually need both [inferred].
- Region is required [read: `options.go`: "The region to send requests to. (Required)"]. For a compatible store that has no region, a dummy value is needed [inferred].
- Custom TLS: `config.WithHTTPClient` [read: `load_options.go` line 835].
- Checksum defaults matter for non-AWS stores. The Go SDK's own page says that from `service/s3` v1.74.1 the SDK calculates a CRC32 checksum on uploads by default [read: [SDK guide](https://docs.aws.amazon.com/sdk-for-go/v2/developer-guide/s3-checksums.html)]. The client options are `RequestChecksumCalculation` and `ResponseChecksumValidation`, settable in code or by `AWS_REQUEST_CHECKSUM_CALCULATION` [read: `options.go` lines 108-112, `env_config.go` line 88]. Reports that this broke Ceph RGW and ONTAP S3 came from search results, not from the issue pages I opened [not verified: [issue 2808](https://github.com/aws/aws-sdk-go-v2/issues/2808), a Red Hat bug and a Percona forum post]. Scoot only reads, so request-body checksums do not apply to it; whether the response-side default (it asks the store for checksums when it can) upsets a compatible store is **not established** [inferred].

### S3 with `minio-go`

- `minio.New(endpoint, &minio.Options{Creds, Secure, Transport, Region, BucketLookup, ...})` [read: `api.go` line 133]. The endpoint is a host, so a custom endpoint is the normal case. `Transport` carries custom TLS. `BucketLookup` chooses path or virtual-host style [read].
- Credentials are in `pkg/credentials`: static, environment (AWS and MinIO forms), shared files (`file_aws_credentials.go`, `file_minio_client.go`), instance-role (`iam_aws.go`), and STS (`assume_role.go`, client grants, LDAP, TLS identity, custom identity) [read: directory listing]. A chain provider tries several in order [read: `chain.go`]. A profile of the AWS shared file is supported by the file provider [inferred from the file name; the profile argument was not read].
- SSO login (`aws sso login` style) appears only as a sample file, `credentials-sso.sample` [read: directory listing]; whether it is implemented as a provider was not checked. The AWS SDK supports SSO directly [measured: `service/sso` linked in]. If authors use SSO profiles, this favours the AWS SDK [inferred].

Choosing between them. If authors only ever hold access keys against compatible stores, `minio-go` is smaller to configure (one endpoint string) and its `FGetObject` resumes by itself (below). If authors use AWS profiles, SSO or role assumption, the AWS SDK covers those natively [inferred]. The size cost is nearly the same [measured]. The map's own ticket can decide which login styles scoot must support.

## How each lists files

### SFTP

- `Client.ReadDir(path)` returns every entry, `[]os.FileInfo`, with name, size and modified time already filled in, because SFTP's `READDIR` returns "full file attributes for each file" [read: [draft-ietf-secsh-filexfer-02](https://datatracker.ietf.org/doc/html/draft-ietf-secsh-filexfer-02); `client.go` line 399].
- It loads the whole directory into a slice [read: `ReadDirContext` calls `ReaddirContext(ctx, 0)`, where 0 means all, `client.go` lines 407-415, 543]. For a huge directory scoot can instead call `OpenDir` then `Dir.ReaddirContext(ctx, n)` to take n entries at a time [read: `client.go` lines 509-570].
- Cost: one request per batch the server returns, each with attributes. No second stat per file is needed [read: draft]. How many entries one reply holds depends on the server [inferred].
- Order: the draft says nothing about sorting [read: draft]; treat order as unspecified [inferred].
- Patterns: `Client.Glob(pattern)` does the matching on the client over `ReadDir` results; it ignores filesystem errors and only reports a bad pattern [read: `match.go` lines 37-43]. There is no server-side filter in SFTP [inferred]. A pattern over a big directory therefore still lists the whole directory.
- `Client.Walk(root)` walks a tree [read: `client.go` line 393].
- Cancellation of a listing: `ReadDirContext(ctx, ...)` and `ReaddirContext` stop between batches and return what was listed so far. Opening the directory is not cancellable, on purpose [read: `client.go` lines 404-407, 509-515].

### FTP

- `ServerConn.List(path)` uses `MLSD` if the server's `FEAT` list has `MLST` and it is not switched off, else `LIST` [read: `ftp.go` lines 765-781; `Login` sets `mlstSupported` from `FEAT`, lines 427-432].
- It reads the whole listing into a slice [read: `ftp.go` lines 786-800]. There is no paged form.
- `LIST` lines that the library cannot parse are silently dropped: the loop ignores `errParse` [read: `ftp.go` line 794-797]. A file whose listing line is odd can be missing from the result with no error. That is a risk for "no such file" handling [inferred consequence of the read code].
- `LIST` formats understood: Unix `ls`, MS-DOS `DIR`, and a hosted-FTP variant [read: `parse.go`]. `MLSD` is the dependable one.
- Patterns: none in the protocol. `NLST` and `LIST` take a path; some servers accept a wildcard but that is server behaviour, not a protocol feature [inferred]. Match on the client.
- `GetEntry(path)` uses `MLST` for one file over the control connection (no data connection) but only if the server has MLST [read: `ftp.go` lines 815-868].
- `Walk(root)` exists [read: `ftp.go` line 1161].
- Cost: every listing opens a data connection (a new TCP connection, plus a TLS handshake under FTPS) [read: `cmdDataConnFrom`]. Listing many directories is slow compared with SFTP [inferred].
- Cancellation of a listing: `DialWithContext` covers only connection setup [read: `ftp.go` line 314: "used for the initial connection setup"]. `List` takes no context. A deadline can be set on the data connection of a transfer (`Response.SetDeadline`) but the listing reads inside the library [read], so a stuck listing is cancelled by closing the whole control connection from another goroutine [inferred].

### S3

- `ListObjectsV2` returns up to 1,000 keys per call, in lexicographic key order for general-purpose buckets, with `Prefix`, `Delimiter`, `StartAfter` and a continuation token [read: [ListObjectsV2](https://docs.aws.amazon.com/AmazonS3/latest/API/API_ListObjectsV2.html)]. Each entry carries `Key`, `LastModified`, `ETag`, `Size`, `StorageClass` and, where stored, `ChecksumAlgorithm` and `ChecksumType` [read: same page].
- No wildcard. Only a literal prefix is filtered by the store; a pattern like `sales_*.csv` is matched on the client after listing the prefix [read: the request has only `prefix`, `delimiter`, `start-after`; matching on the client is [inferred]]. Authors who want speed should put the fixed part in the prefix.
- Cost on a large prefix: one HTTP request per 1,000 keys [read]. A million files under one prefix is a thousand requests [inferred arithmetic]. It is also billed per request on AWS [inferred; pricing not checked].
- AWS SDK: `s3.NewListObjectsV2Paginator(client, input)` and `HasMorePages` / `NextPage(ctx)` [read: used in my build, `service/s3`; [measured] compiled].
- `minio-go`: `ListObjects(ctx, bucket, ListObjectsOptions{Prefix, Recursive, MaxKeys, StartAfter, UseV1, WithMetadata, ...})` returns a channel. If the context is cancelled the last item is the context error "best effort"; callers must drain the channel or leak goroutines [read: `api-list.go` lines 733-770, 813-824]. `ListObjectsIter` returns a Go iterator instead [read: `api-list.go` line 883]. `Unsorted` is a MinIO-only extension [read: `api-list.go` lines 744-748].
- Directory-style "folders" are only key prefixes; a `Delimiter` of `/` groups keys under `CommonPrefixes` [read: ListObjectsV2 page]. A console-made "folder" is a zero-byte object whose key ends in `/` [read: same page's note].

## What each location can say about a file without fetching it

| | Size | Modified time | Precision and zone | Identity or checksum | Version |
|---|---|---|---|---|---|
| SFTP (`pkg/sftp`) | Yes, uint64 in `attrs` [read] | Yes | Whole seconds, UTC. The protocol field is a uint32 "seconds from Jan 1, 1970 in UTC", and the library converts with `time.Unix(int64(Mtime), 0)` [read: draft; `attrs.go` lines 59-62]. Year 2106 limit of uint32 [inferred]. No zone problem. | None. The library lists only `hardlink`, `posix-rename` and `statvfs` extensions [read: `sftp.go` lines 87-92] and the draft defines no checksum request [read: draft]. Some servers have a `check-file` extension; the library does not call it [inferred from grep: no `check-file` in the library]. | None |
| FTP, MLSD or MLST | Yes. An octet count, "approximate" per the RFC [read: [RFC 3659](https://www.rfc-editor.org/rfc/rfc3659.html)] | Yes, the `Modify` fact | "Always represented in UTC", 14 digits, an optional fraction [read: RFC 3659]. The library parses it with `time.ParseInLocation("20060102150405", value, loc)` (whole seconds) where `loc` is the `DialWithLocation` option, default UTC [read: `parse.go` lines 55-62, `ftp.go` lines 136-138]. | The RFC has a `Unique` fact meaning "same underlying object" [read: RFC 3659]; the library does not return it (`Entry` has only Name, Target, Type, Size, Time) [read: `ftp.go` lines 119-125]. No checksum fact in RFC 3659 [read]. | None |
| FTP, plain `LIST` (no MLSD) | Yes, parsed from text | Minute only, no seconds. Recent files show "month day hh:mm", older ones show only the date, so time becomes 00:00. The server's local zone is not sent, so the author must supply it with `DialWithLocation` [read: `parse.go` `setTime` lines 247-277; `ftp.go` lines 301-306 "dates sent by the server which are in server's timezone"]. The library says it itself: `IsTimePreciseInList()` is true only when MLSD is in use [read: `ftp.go` lines 868-872]. A year is guessed for the recent form by a six-month rule [read: `parse.go` lines 253-266]. | None | None |
| FTP, single file | `SIZE` command [read: `ftp.go` line 908]. RFC 3659 warns the result depends on `TYPE`; in ASCII mode the example grows from 1830 to 1942 [read: RFC 3659]. The library switches to binary at login [read: `ftp.go` lines 421-423], so this is avoided. | `MDTM` returns UTC [read: `GetTime`, lines 919-930], only if the server's `FEAT` has `MDTM` [read] | whole seconds [read: RFC lets a fraction through; the library's format `timeFormat` was not opened, so the fractional case is **not established**] | None | None |
| S3 listing | Yes, `Size` [read] | `LastModified`, an instant [read]. The page does not state a precision or say if it is the time of upload start or completion; the examples show millisecond text (`2009-10-12T17:50:30.000Z`) [read: examples]. For an overwritten object it is the time of the overwrite [inferred]. | UTC instant, no zone problem [inferred from the ISO form with Z in the examples] | `ETag`, and `ChecksumAlgorithm`/`ChecksumType` names. The ETag "may or may not be an MD5 digest of the object data". Objects uploaded in parts, or encrypted with SSE-C or SSE-KMS, have ETags that are not an MD5 [read: type comments in `service/s3/types/types.go`]. So an ETag is a change marker, not a content hash [read, with that conclusion inferred]. | `VersionID` only with `WithVersions` listing (`minio-go`) or `ListObjectVersions` [read: `ListObjectsOptions.WithVersions`; the AWS call name is [inferred]] |
| S3, `HeadObject` / `StatObject` | `Content-Length` | `Last-Modified` | HTTP date, whole seconds [read: examples show `Sun, 1 Jan 2006 12:00:00 GMT`]. Note the listing and the HEAD may carry different precision [inferred from the two formats]. | `ETag`. Also `x-amz-checksum-crc32`, `crc32c`, `crc64nvme`, `sha1`, `sha256`, `sha512`, `md5`, `xxhash*` and `x-amz-checksum-type`, but only if the object was uploaded with a checksum, and only when the request sets `x-amz-checksum-mode: ENABLED`. For a multipart object the value "may not be a direct checksum value of the full object" [read: [HeadObject](https://docs.aws.amazon.com/AmazonS3/latest/API/API_HeadObject.html)]. `minio-go`'s `ObjectInfo` carries all of these checksum fields [read: `api-datatypes.go` lines 252-261]. | `x-amz-version-id` when versioning is on [read: HeadObject]. Objects that existed before versioning was turned on have version `null` [read: [S3 user guide](https://docs.aws.amazon.com/AmazonS3/latest/userguide/Welcome.html)]. |

What follows for the spec [inferred]. SFTP and FTP can offer a "changed or not" test only from size plus mtime. S3 can offer ETag, plus a checksum if the writer chose one. A location-independent "what identifies a file" cannot rely on a content hash from the listing. Whether the ETag of a scoot-read object is stable across a copy within the store was not checked.

### Does the modified time fit scoot's rule about time zones? 

ADR 0003 and the map note a concern with printed dates. For files, the instant is what the location reports; SFTP, FTP-MLSD and S3 all report UTC, so no zone choice is needed [read, as above]. Plain FTP `LIST` reports local clock text with no zone, so the author must declare the zone and only minute precision exists [read]. Scoot should say this in `plan` rather than guess [inferred].

## Can a file being written be told from a finished one?

| Location | Answer |
|---|---|
| S3 | A single `PUT` is atomic: a concurrent `GET` returns "either the old data or the new data, but never partial or corrupt data", and a listing after a successful `PUT` shows the object [read: [S3 consistency model](https://docs.aws.amazon.com/AmazonS3/latest/userguide/Welcome.html)]. So a listed S3 object is a finished one. A multipart upload in progress is not listed as an object until it is completed [inferred; not found on the pages I read; the ListObjectsV2 page only says it "doesn't return prefixes that are related only to in-progress multipart uploads" for general-purpose buckets [read]]. This is the one location where "half written" does not arise, apart from a writer that is slow to finish a large file in several steps of its own [inferred]. |
| SFTP | No marker in the protocol [read: the draft mentions no locking or lock flag]. A file still being written is listed with its current size [inferred]. |
| FTP | Same. RFC 3659 does not address files being written; it says only that `Size` "may change between the time of a MLST and RETR operation" [read: RFC 3659]. |
| Local disk, SMB mount | No marker either. On Linux, mandatory locking is not a dependable guard and advisory locks need the writer to cooperate [inferred; I tried to quote this from `fcntl(2)` and the page does not discuss it [read]]. On a Windows share, a writer that opened the file without allowing others to read can make a reader's open fail with a sharing error [inferred; not sourced]. |

Therefore the map's rule "a file still being written fails cleanly" has to be built by scoot from what it can observe [inferred]: read the size and mtime before and after the fetch (or twice some seconds apart) and refuse if they moved; compare the fetched byte count with the size the listing gave; for S3 add the ETag. An author-declared convention (write to a temporary name, then rename) is the only fully reliable signal on SFTP, FTP and disks [inferred]. Rename is atomic on one filesystem [inferred; not sourced].

## How a fetch is cancelled and resumed

| | Cancel | Resume |
|---|---|---|
| `pkg/sftp` | `File.Read`, `ReadAt` and `WriteTo` take no context [read: `client.go` lines 1356, 1422, 1627]. Only directory reads take one. A fetch is cancelled by closing the `File` or the connection from another goroutine [inferred]. | Yes. `File.Seek` and `ReadAt` read from an offset [read: `client.go` lines 1422, 2345]. `WriteTo` reads with concurrent requests when the client allows (default on); it needs a `Stat` or `Fstat` on the open file to size the work, and some servers break on that, so `UseConcurrentReads(false)` and `UseFstat(true)` exist [read: `client.go` lines 130-170]. |
| `jlaffaye/ftp` | `Response.Close()` ends a transfer; `Response.SetDeadline` sets a read deadline [read: `ftp.go` lines 1212-1236]. No context on `Retr`. | Yes. `RetrFrom(path, offset)` sends `REST <offset>` before `RETR` [read: `ftp.go` lines 972-982, `cmdDataConnFrom` lines 715-720]. RFC 3659 defines `REST` for stream mode only and says it "must be the last command before the data transfer command" [read: RFC 3659]. Whether a given server honours it varies [inferred]. |
| AWS SDK | Every call takes a `context.Context` [read: `Client.GetObject(ctx, ...)`, `manager`] | `GetObjectInput.Range` fetches a byte range. The download manager already fetches in 5 MB parts with 5 workers by default [read: `download.go` lines 24, 28], and each part request sets `IfMatch` to the object's ETag so a part of a changed object fails instead of mixing [read: `download.go` lines 372-378]. It needs an `io.WriterAt`, such as an `*os.File` [read: `download.go`]. The manager does not itself resume a half-downloaded file across runs; scoot would send ranges from the existing file's length [inferred]. |
| `minio-go` | Every call takes a context [read: `api-get-object-file.go` line 31] | `FGetObject` downloads to `<sha256 of name+ETag>.part.minio` in the target directory, and if that part file exists, sends a ranged GET from its size, then renames [read: `api-get-object-file.go` lines 62-145]. Because the part file's name includes the ETag, a changed object does not resume onto stale bytes [read]. `GetObjectOptions.SetRange`, `SetMatchETag` and `SetUnmodified` give the conditional primitives [read: `api-get-options.go`]. Optional checksum verification of a resumed download exists when `Checksum` is set and the object has a full-object checksum [read: `api-get-object-file.go` lines 100-110]. |

Note on the tickets that depend on this: the map's lean is "Go fetches every remote file to a local file that DuckDB's readers read". All four libraries can stream to an `*os.File`. `minio-go` already gives resume-by-ETag out of the box; the others need scoot to write the resume loop [inferred].

## Local filesystem and an SMB mount

Scoot sees both through `os` and `io/fs`; there is no network library involved when the share is mounted [inferred, given the map's note: "the local filesystem (a mounted share included)"].

| | Local disk | SMB mount (Linux `mount.cifs`, Windows drive or UNC path) |
|---|---|---|
| Listing | `os.ReadDir` returns names; sizes and times need an `Info()` per entry. One `stat` per file [inferred; standard library behaviour, not opened]. Directory order from `os.ReadDir` is sorted by name [inferred]. | Same calls, but each `stat` is a network round trip. The Linux client caches attributes for 1 second by default (`actimeo`) [read: [mount.cifs(8)](https://www.man7.org/linux/man-pages/man8/mount.cifs.8.html)], so a listing taken now can show a size or time up to about a second old [inferred]. |
| Size, mtime | Yes | Yes |
| mtime precision | Depends on the filesystem: nanoseconds on ext4 and XFS, 100 ns on NTFS, 2 s on FAT [inferred; not sourced]. Zone: an instant, none needed. | The SMB wire format is a 100 ns Windows FILETIME [inferred; I could not load the MS-FSCC page [read: 404]]. |
| Checksum, ETag, version | None | None |
| Half-written | Not detectable (see above) | Not detectable. Locking and sharing details depend on the mount (`cache=`, `nobrl`) and the server [read: mount.cifs(8) describes `cache=strict` as trusting the cache only when an oplock is held; share-mode behaviour is not described [read]]. |
| Cancel and resume | Read through a context-aware wrapper or close the file; `Seek` to resume [inferred] | Same; a hung server can block a syscall that Go cannot interrupt [inferred]. |
| Mount defaults to know | | `vers=default` negotiates the highest dialect at or above SMB 2.1 on kernels from 4.13.5 [read: mount.cifs(8)] |

If scoot ever speaks SMB itself, `hirochachacha/go-smb2` is a candidate: BSD-2-Clause, SMB 2.0.2 to 3.1.1, NTLMv2 and Kerberos, SMB3 encryption (AES-CCM and GCM), `io/fs` and `context` support, and DFS referrals [read: [README](https://github.com/hirochachacha/go-smb2)]. Its documented limits: some operations (create, tree connect, lock) "may wait for the server's final response" so cancellation can be delayed on an unresponsive server, and the Kerberos exchange cannot be interrupted by a context [read: README]. It is not needed if the map keeps "SMB is a mount".

## Not established

- Real behaviour against a server. Nothing was run against an SFTP, FTP or S3 server; every behaviour above is from source, specification or docs, not from a trial. The map's testing ticket should confirm the points marked "varies" or "inferred" on the containers it chooses.
- Whether FTPS data connections work against servers that require TLS session reuse, with `jlaffaye/ftp` and the default config.
- Whether the AWS SDK's response checksum default upsets a particular S3-compatible store on reads. The reports I found on writes are search-result summaries I did not open.
- The long-term health of `minio-go` given that the `minio/minio` server repository is archived.
- The exact `LastModified` precision and meaning (start or completion of upload) in an S3 listing; the plain-`LIST` zone guess for FTP in practice.
- Binary size inside scoot's real build (the figures are for small stand-ins), and compile time added.
- Any claim marked [inferred] about filesystem timestamp precision, rename atomicity and Windows share locking.
- SSO support in `minio-go`. Only a sample file was seen.
- Whether `go-smb2` is free of cgo on every platform, beyond a search for `import "C"` that found none.

## Sources

Code was read from shallow clones of the default branches on 26 December 2026 at these commits: `pkg/sftp` `2385ba0`, `jlaffaye/ftp` `10ceda0`, `minio/minio-go` `06c4d52`, `hirochachacha/go-smb2` `7f69f65`. AWS and `x/crypto` code was read from the Go module cache of the throwaway build (`service/s3` v1.119.3, `feature/s3/manager` v1.23.42, `config` v1.34.3, `x/crypto` v0.62.0).

- pkg/sftp: https://github.com/pkg/sftp
- jlaffaye/ftp: https://github.com/jlaffaye/ftp
- secsy/goftp: https://github.com/secsy/goftp, https://pkg.go.dev/github.com/secsy/goftp
- minio-go: https://github.com/minio/minio-go
- aws-sdk-go-v2: https://github.com/aws/aws-sdk-go-v2
- x/crypto: https://github.com/golang/crypto
- go-smb2: https://github.com/hirochachacha/go-smb2
- SFTP protocol draft (version 3): https://datatracker.ietf.org/doc/html/draft-ietf-secsh-filexfer-02
- FTP extensions (MLSD, MDTM, SIZE, REST): https://www.rfc-editor.org/rfc/rfc3659.html
- FTP over TLS: https://www.rfc-editor.org/rfc/rfc4217.html
- S3 ListObjectsV2: https://docs.aws.amazon.com/AmazonS3/latest/API/API_ListObjectsV2.html
- S3 HeadObject: https://docs.aws.amazon.com/AmazonS3/latest/API/API_HeadObject.html
- S3 consistency and versioning: https://docs.aws.amazon.com/AmazonS3/latest/userguide/Welcome.html
- AWS SDK for Go v2 checksums: https://docs.aws.amazon.com/sdk-for-go/v2/developer-guide/s3-checksums.html
- mount.cifs: https://www.man7.org/linux/man-pages/man8/mount.cifs.8.html
- scoot ADR 0013 and ADR 0017 in `docs/adr/`.
