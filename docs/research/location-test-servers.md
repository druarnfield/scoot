# Which test servers for SFTP, FTP with FTPS and an S3-compatible store can run in containers, and what do they show?

Research for ticket #386, under the map #333 (file sources). Written 27 December 2026. The spike code is in `spikes/location-test-servers/` (its own Go module, so scoot's `go.mod` is untouched); `run.sh` starts every container, runs the trials and removes the containers, and `output/` keeps what the last run printed. Every name, user, password, key and bucket in it is made up.

## The short answer

| Location | Image to use | Why |
|---|---|---|
| SFTP | `atmoz/sftp:alpine`, pinned by digest | MIT, OpenSSH 10.6 itself, 7.6 MB to pull, answers in 1 to 4 s. Users, keys, host keys and files are all given by mounts. Needs one drop-in that turns off OpenSSH's per-source penalties, or the tests that are meant to fail lock out the ones that are meant to pass. |
| FTP with FTPS | `delfer/alpine-ftp-server` (vsftpd 3.0.5), pinned by digest, as two or three services: explicit, implicit, plain | 4.3 MB, banner in 1.5 to 2.8 s. vsftpd demands TLS session reuse on every data connection by default, which is the case ADR 0028 left open, and it does both explicit and implicit FTPS from environment variables alone. It has no `MLSD`, so it also covers the `LIST`-only path. Its repository has no licence file. |
| FTP with `MLSD` | `stilliard/pure-ftpd`, pinned by digest, if the spec wants the `MLSD` path tested | MIT. Shows `MLSD`, exact times and the `.` and `..` entries a listing then carries. 74.6 MB to pull. |
| S3-compatible | `versity/versitygw` (v1.12.0, posix backend), pinned by digest, as an `http://` service and an `https://` one | Apache-2.0, maintained, 39 MB to pull, answers in under 1.3 s. It checks signatures and the region, stores and returns checksums, and its backend is a directory, so a test can drop a file in or change one under its stored checksum. |

`aws-sdk-go-v2` met ADR 0028's condition: with static keys, `BaseEndpoint` and `UsePathStyle`, it listed, read and checked ETags against all four stores tried. The response checksum check worked too, and caught bytes changed under a stored checksum. But the SDK's default of checking response checksums is filled in by `config.LoadDefaultConfig`, which scoot does not call. A client built from `s3.Options` alone checks nothing until scoot sets the option itself.

**What was run.** All three cases the ticket names, against containers on this machine (Docker 29.10.2, linux/amd64), with `pkg/sftp` v1.13.13 on `x/crypto` v0.62.0, `jlaffaye/ftp` v0.2.4 and `aws-sdk-go-v2` `service/s3` v1.119.3. The images run were atmoz/sftp, delfer/alpine-ftp-server, stilliard/pure-ftpd, versitygw, SeaweedFS, RustFS and Adobe S3Mock. A fetch that stalls partway was run against each, by freezing the container. **What was only read.** SFTPGo, linuxserver/openssh-server, garethflowers/ftp-server, MinIO, LocalStack, Garage and Zenko CloudServer; the GitHub runner itself. Nothing ran in GitHub Actions.

## How to read the tags

- **[run]**: I ran it here. The lines are in `spikes/location-test-servers/output/`.
- **[source]**: read in the code of a library, a server or an image.
- **[docs]**: read in a project's README or manual.
- **[inferred]**: my reasoning, not checked. Treat as a hypothesis.

## The candidates

Sizes are the linux/amd64 layers as pulled (compressed) [run: `docker manifest inspect -v`]. Start time is from `docker run` until the server answered, on this machine [run]. Every image here has a linux/amd64 build [run: `docker buildx imagetools inspect`], which is the architecture of the `ubuntu-24.04` runner the pull-request workflow's database jobs use [source: `.github/workflows/pull-request.yml`; that the hosted runner is x86-64 is [inferred]]. Docker and compose are already used on that runner by `make test-integration` [source: same file]. Any image can be pinned by digest, as compose already does for `oracle-codepage` [source: `compose.yaml`]; the digests that were run are in `run.sh`.

### SFTP

| Image | Licence | Upkeep | Pull | Start | How a test seeds it | Verdict |
|---|---|---|---|---|---|---|
| `atmoz/sftp:alpine` | MIT [source: `LICENSE.txt`] | Image built 23 Dec 2026, last commit 9 Dec 2026 [docs: Docker Hub, GitHub API] | 7.6 MB (`debian` tag 75.6 MB) | 1.0 to 3.6 s to a login with mounted host keys; 2.8 to 3.8 s to a host key when it makes its own [run] | A user is an argument, `testuser::1001` (an empty password means key only). Public keys go in `/home/testuser/.ssh/keys/`; host keys at `/etc/ssh/ssh_host_*_key`; files are a directory mounted inside the home, read-only [docs: README; run] | **Use** |
| `drakkan/sftpgo` | AGPL-3.0 [docs: GitHub API] | v2.8.0, 8 Dec 2026 [docs] | 66.3 MB (`alpine` 32.6 MB) | not run | Users by its REST API or a data file [inferred] | One image for SFTP and FTPS, but its FTPS has no setting to demand session reuse [source: `internal/ftpd/ftpd.go`, the `Binding` struct], so it cannot stand in for the case ADR 0028 left open. Not run. |
| `linuxserver/openssh-server` | GPL-3.0 [docs] | pushed 20 Dec 2026 [docs] | not measured | not run | | A full SSH server with a shell, more than a test needs [inferred]. Not run. |

### FTP and FTPS

| Image | Licence | Upkeep | Pull | Start | How a test seeds it | Verdict |
|---|---|---|---|---|---|---|
| `delfer/alpine-ftp-server` | **No licence file** in the repository [docs: GitHub API returns none]. vsftpd itself is GPL-2.0 [inferred] | Image built 14 Nov 2026, last commit 5 Dec 2026 [docs] | 4.3 MB | Banner in 1.6 to 2.8 s [run] | `USERS="testuser\|password"`; `TLS_CERT` and `TLS_KEY` turn on FTPS and force it for logins and data; any vsftpd option as `CONF_<option>` [source: `start_vsftpd.sh`, README]. Files by `STOR` or a mounted home | **Use**, for vsftpd's strict TLS. The missing licence matters only if scoot copies its scripts; running the published image in tests copies nothing [inferred]. If that is not acceptable, a ten-line Dockerfile on `alpine` with the `vsftpd` package does the same [inferred]. |
| `stilliard/pure-ftpd` | MIT [source: `LICENSE`] | last commit 15 Jul 2026, image built 15 Dec 2026 [docs] | 74.6 MB | Banner in 2.9 to 3.5 s [run] | `FTP_USER_NAME`, `FTP_USER_PASS`, `FTP_USER_HOME`; `ADDED_FLAGS=--tls=1` with a PEM at `/etc/ssl/private/pure-ftpd.pem` [docs: README] | **Use if the `MLSD` path is tested.** A PEM mounted where the image looks for it, owned by the host's user, made pure-ftpd exit 252 at start; copying it in first worked [run]. |
| `garethflowers/ftp-server` | MIT [docs] | pushed 21 Dec 2026 [docs] | not measured | not run | | vsftpd with no TLS settings in its config or entrypoint [source: `src/`]. Not run. |
| `fauria/vsftpd` | | last image Jan 2023, CentOS 7 [docs: Docker Hub] | | | | Unmaintained. |

### S3-compatible stores

| Image | Licence | Upkeep | Pull | Start | How a test seeds it | Verdict |
|---|---|---|---|---|---|---|
| `versity/versitygw` (posix backend) | Apache-2.0 [docs] | v1.12.0, 7 Dec 2026, pushed 25 Dec 2026 [docs] | 39.2 MB | 0.6 to 1.2 s [run] | Root keys by `ROOT_ACCESS_KEY_ID` and `ROOT_SECRET_ACCESS_KEY`, `VGW_REGION`, `--cert` and `--key` for HTTPS [source: `cmd/versitygw/main.go`, `docker-entrypoint.sh`]. Objects by `PutObject`, or a file written into the backend directory, which was listed at once [run] | **Use.** Also embeddable in a Go process (`embedgw`, one gateway a process) [source: `embedgw/embedgw.go`], not tried. |
| `chrislusf/seaweedfs` (`weed mini`) | Apache-2.0 [docs] | 4.59, 21 Dec 2026 [docs] | 300.8 MB | 4.9 to 5.2 s [run] | Admin keys by `AWS_ACCESS_KEY_ID` and `AWS_SECRET_ACCESS_KEY` [source: `weed/s3api/auth_credentials.go`] | Works [run]; too big for every pull request. A second store for an opt-in run. |
| `rustfs/rustfs` | Apache-2.0 [docs] | 1.1.0, 18 Dec 2026 [docs] | 286.4 MB | 1.2 to 2.1 s [run] | `RUSTFS_ACCESS_KEY`, `RUSTFS_SECRET_KEY`; runs as UID 10001, so a mounted data directory must be writable by it [docs: README] | Works [run]; big. Another candidate for an opt-in second store. |
| `adobe/s3mock` | Apache-2.0 [docs] | pushed 3 Dec 2026 [docs] | 85.0 MB | 13.8 to 24.7 s [run] | Any key works | **Turned down.** It accepted a wrong secret key [run]; its README says presigned URLs are not validated [docs]. A test of a refused login cannot run against it. Slowest to start. |
| MinIO | AGPL-3.0 | Repository archived, "no longer maintained" [docs: README]; `minio/minio` is gone from Docker Hub and `quay.io/minio/minio:latest` has no manifest [run: `docker manifest inspect`] | | | | **Not available.** |
| LocalStack | | Repository archived; the README says development moved to one image [docs] | | | | Not tried. |
| Garage | AGPL-3.0 [docs] | pushed 21 Dec 2026 [docs] | | | Needs a cluster layout made before use [inferred] | Not run. |

## Case 1: SFTP with the key's text in a variable and a checked host key

All against atmoz/sftp, with the keys' text put into environment variables by `run.sh` and read by `os.Getenv` [run].

**What worked.**

- An OpenSSH ed25519 key, an RSA key in the old PEM form (`BEGIN RSA PRIVATE KEY`) and an encrypted ed25519 key with its passphrase from a second variable all logged in [run].
- An encrypted key given without its passphrase is told apart by type: `ssh.ParsePrivateKey` returns `*ssh.PassphraseMissingError` [run; source: `ssh/keys.go`]. `validate` or `doctor` can say "the key needs `private_key_passphrase`".
- The key text survived CRLF line ends, blank lines and spaces around it, and a missing final newline [run].
- The host key as `ssh-keyscan` prints it (`[127.0.0.1]:23822 ssh-ed25519 AAAA…`, with the host in front) parses once the first field is dropped [run]. A list of two keys, one wrong, logged in [run]. A wrong key is refused, and the callback has the key the server presented to print in the same form, as ADR 0028 wants [run].
- A `known_hosts` file with the `[host]:port` form, through `knownhosts.New`, logged in [run].
- Listing gave whole-second UTC times, sorted by name [run]; whole seconds is what SFTP version 3 can carry (earlier research).

**What a spec has to say.**

1. **The host key type must be asked for.** With an ed25519 key pinned and `HostKeyAlgorithms` left empty, the handshake failed: OpenSSH presented its RSA key, because `x/crypto/ssh` asks for RSA before ed25519 [run; source: `defaultHostKeyAlgos` in `ssh/common.go`, where `KeyAlgoED25519` comes last]. The same failure came from a `known_hosts` file that holds only an ed25519 line [run]. Setting `ClientConfig.HostKeyAlgorithms` from the pinned keys' types (for RSA, `rsa-sha2-512`, `rsa-sha2-256`, `ssh-rsa`) fixed both [run]. `knownhosts` has no helper for this; `ssh.ParseKnownHosts` gives the types [source]. Scoot has to do this for `host_key` and `known_hosts`, and its error for a mismatch has to name the type the server presented, or an author who pasted a correct key is told it is wrong.
2. **A key flattened to one line does not parse**: with literal `\n` or with spaces in place of line ends, the error is `ssh: no key found` [run]. Whether Airflow or a secret store flattens a key is not established here; if it does, scoot should say so, not only "no key found". Undoing literal `\n` would be a choice for the spec [inferred].
3. **A connection lost mid-read wraps `io.EOF`.** After the watchdog closed the SSH connection under a fetch, `pkg/sftp` returned `connection lost: EOF`, which wraps both `sftp.ErrSSHFxConnectionLost` and `io.EOF` [run; source: `conn.go`, `fmt.Errorf("%w: %w", ErrSSHFxConnectionLost, err)`]. `io.Copy` and `File.WriteTo` pass it on as an error [run], but code that tests `errors.Is(err, io.EOF)` would take a cut-off file for a whole one. ADR 0020's check that the bytes received match the listed size catches it anyway [inferred].

**What a test suite has to know.** OpenSSH 9.8 and later penalise a source address whose connections end without a login [run: `sshd -T` shows `PerSourcePenalties … noauth:1 … min:15`]. Every connection from a test reaches the container from the one bridge address, so after 25 refused host keys a good login was dropped, the log saying `activating ipv4 penalty of 15.9 seconds` [run]. Even a readiness loop that hangs up without logging in counts. A drop-in `PerSourcePenalties no` in `/etc/ssh/sshd_config.d/` (the image's `sshd_config` includes that directory [source: `files/sshd_config`]) removed the penalty [run].

Not run: a key whose text passed through Airflow, as ADR 0028 notes; an OpenSSH user certificate; keyboard-interactive login.

## Case 2: FTPS, explicit and implicit, against a server that demands TLS session reuse

vsftpd's `require_ssl_reuse` is `YES` by default: every TLS data connection must resume the control connection's session [docs: vsftpd.conf(5)]. delfer's image keeps that default [source: `start_vsftpd.sh` sets other TLS options and not this one]. Explicit FTPS, implicit FTPS (`CONF_implicit_ssl=YES`, port 990) and plain FTP ran as three containers [run].

| Trial | Explicit | Implicit |
|---|---|---|
| `tls.Config` with no `ClientSessionCache` (what `jlaffaye/ftp` does if scoot sets nothing) | `522 SSL connection failed: session reuse required` on the first listing [run] | same [run] |
| `ClientSessionCache: tls.NewLRUClientSessionCache(…)`, `ServerName` set, TLS 1.3 | lists and fetches; vsftpd logs `TLSv1.3 … reused` [run] | lists and fetches [run] |
| Same, TLS 1.2 at most | lists and fetches [run] | lists and fetches [run] |
| `ServerName` is the IP `127.0.0.1`, certificate has it as a SAN | lists and fetches [run] | |
| Session cache, `InsecureSkipVerify`, no `ServerName` | `522 … session reuse required` [run] | |
| Session cache, no `ServerName` in the config | | the control connection works, the data connection fails: `tls: either ServerName or InsecureSkipVerify must be specified` [run] |

Why the last two fail [source]: `jlaffaye/ftp` opens every data connection with `tls.Client(conn, c.options.tlsConfig)`, the same config the author gave (`ftp.go`, `openDataConn`). Go's client keys its session cache by `config.ServerName`, or by the remote address with its port when that is empty (`crypto/tls/handshake_client.go`, `clientSessionCacheKey`). A data connection goes to another port, so with no `ServerName` it finds no session to resume. For implicit TLS, `tls.Dialer` fills in `ServerName` for the control connection only, on its own copy of the config, so the data connection has none.

**What this means for scoot's FTP client.** Three settings, always: a session cache on every `tls.Config` for FTP; `ServerName` set from `host_name_in_certificate` or else `host`, **even under `trust_server_certificate: true`**; and the same config for control and data. With those, both forms worked against a server that demands reuse, under TLS 1.2 and 1.3 [run]. ADR 0028's "data connections are encrypted whenever the control connection is" holds: the library sends `PBSZ 0` and `PROT P` [source], and vsftpd with `force_local_data_ssl` refused plain data [run: plain FTP against the TLS server is refused at login].

**Other things seen.**

- vsftpd has no `MLSD`. `IsTimePreciseInList()` was false and `LIST` gave times to the minute (`08:18:00` for a file whose `MDTM` was `08:18:35Z`) [run]. vsftpd lists in GMT unless `use_localtime` is set [docs]. pure-ftpd has `MLSD`: precise times, and the listing **includes `.` and `..`** as entries [run]. Scoot must keep only `EntryTypeFile` entries.
- Explicit TLS asked of a server with TLS off failed with `530 Please login with USER and PASS.`, vsftpd's answer to `AUTH TLS` [run]. Scoot's `doctor` should name the step ("the server refused `AUTH TLS`") rather than pass that on.
- An 8 MiB upload over FTPS under TLS 1.3 to vsftpd failed with `426 Failure reading network stream`; under TLS 1.2 it worked, and to pure-ftpd under TLS 1.3 it worked [run]. Scoot only downloads, so this touches tests that seed by upload: seed vsftpd under TLS 1.2, or through a mounted directory. Why it happens is not established; a guess is a TLS 1.3 session ticket the client never reads on the data connection, so closing it sends a reset [inferred].
- **Passive ports must be published unchanged**: the server tells the client a port, and the client dials it on the host [run: each container published `238NN:238NN`, with the server's range set to match]. Compose's `DATABASE_SET` (up to nine sets of containers side by side [source: `Makefile`]) needs a different range for each set, set in both the port list and the server's environment.

## Case 3: aws-sdk-go-v2 against S3-compatible stores

The client was built as ADR 0028 allows: `s3.New(s3.Options{…})` with `credentials.NewStaticCredentialsProvider`, `BaseEndpoint`, `Region` and `UsePathStyle: true`, and no `config.LoadDefaultConfig`, so no profile, variable or instance role was read [source: the spike's `s3.go`]. Against versitygw (HTTP and HTTPS), SeaweedFS, RustFS and S3Mock:

- `CreateBucket`, `PutObject`, a two-part multipart upload, `ListObjectsV2` in pages of two (8 keys, 4 pages), `HeadObject` and `GetObject` all worked [run].
- `GetObject` with `IfMatch` set to the listed ETag worked; with a stale ETag every store answered 412 `PreconditionFailed` [run]. ADR 0020's "the fetch asks for the ETag that was listed" works on all four.
- A wrong secret gave 403 `SignatureDoesNotMatch` on all but S3Mock, which let it through [run].
- A region other than the store's was refused by versitygw (`AuthorizationHeaderMalformed … expecting 'us-east-1'`) and accepted by the other three [run]. So `region` stays a key even with `endpoint`; ADR 0028 makes it optional when `endpoint` is set, and the store's own default has to be stated somewhere [inferred].
- HTTPS with the test CA in a custom `http.Client` worked; without it the error named the unknown authority [run]. The SDK retried that error three times first [run].

**Path style.** With an IP address as the endpoint the SDK sent a path-style URL (`http://127.0.0.1:23870/test-bucket/…`) even with `UsePathStyle: false` [run]; the S3 endpoint rules have a condition on whether the URL is an IP [source: `endpoints.go`, `c.url.IsIp`, not traced in full]. With `localhost` and `UsePathStyle: false` it sent `http://test-bucket.localhost:…/…`, and every store refused it (`InvalidBucketName` or `NoSuchBucket`), or under HTTPS the certificate did not name it [run]. A test must use a host name, not an IP, to show that `path_style: false` reaches a store that needs `true`.

**Checksums, the point ADR 0028 left open.** The SDK's default of validating response checksums ("when supported") is set by `config.LoadDefaultConfig` when no variable or profile says otherwise [source: `config/resolve.go`, `resolveResponseChecksumValidation`, `resolveRequestChecksumCalculation`]. `s3.New` with `Options` alone leaves both as `Unset` [source: `service/s3/api_client.go`: `New` resolves no checksum default, and `NewFromConfig` copies them from an `aws.Config`, which has them only if `LoadDefaultConfig` made it], and the output middleware sets `ChecksumMode: ENABLED` only for `WhenSupported` [source: `service/internal/checksum/middleware_setup_context.go`]. Run:

| | settings unset (what scoot's client is without more) | `ResponseChecksumValidation` and `RequestChecksumCalculation` set to `WhenSupported` |
|---|---|---|
| `GetObject`, object stored with a checksum | no checksum asked for or checked | checksum returned and checked, on all four stores |
| Same, after the stored bytes were changed in place under the stored checksum (versitygw) | the changed bytes returned with no error | `checksum did not match: algorithm CRC32, expect WJU6nA==, actual uOqkNQ==` |
| Object put with no checksum | nothing checked | versitygw and SeaweedFS had made a CRC64NVME themselves and the SDK checked it; RustFS and S3Mock had none, and the SDK logged at debug `Response has no supported checksum` and read it |
| Multipart object | nothing checked | not checked; the SDK logs a **WARN** `Skipped validation of multipart checksum` on every read [run; source: `IgnoreMultipartValidation: true`] |

No store failed a read because the SDK asked for checksums [run]. So ADR 0028's condition is met, with two changes to what it says: scoot should set `ResponseChecksumValidation: WhenSupported` itself, and should either set `DisableLogOutputChecksumValidationSkipped` or route the SDK's logger so that the multipart warning does not reach the run log [inferred from the run]. Request checksums do not matter to scoot, which only reads.

**Seen in passing.** RustFS and S3Mock gave `LastModified` in a listing to the millisecond (`08:12:05.875Z`) and to the second in `HeadObject`; the others gave seconds in both [run]. ADR 0020 compares size and modified time before and after a fetch; the two must come from the same call, or a file that did not change looks changed [inferred]. `feature/s3/manager`, which the earlier library research read, is now deprecated in favour of `feature/s3/transfermanager` [source: `go get` and `download.go`]. A plain `GetObject` written to a file with the hash taken on the way does what ADR 0020 asks without it [inferred].

## What a container can and cannot show

**Shown here [run]:** a server that stops sending mid-file. `docker pause` froze each server after the first bytes arrived. Each library's read blocked until a 3-second watchdog closed the connection under it, then returned at once with an error, holding part of the file. That stands in for ADR 0020's "a minute with no bytes". The partial counts were SFTP 32,768 bytes (Read loop) and 2,162,688 bytes (`WriteTo`) of 8 MiB; FTP 4.2 of 8 MiB; S3 3.5 to 8.3 of 64 MiB. Also shown: a changed object, caught by `IfMatch`; bytes changed under a stored checksum (versitygw only); and each of the errors an author can cause (wrong key, password, host key, certificate, name, region, path style, missing CA).

**Could be shown in a container, not tried:**

- A file that grows during a fetch, by writing slowly into the mounted directory of the SFTP or FTP container, or the backend directory of versitygw. That is ADR 0020's size-and-time check [inferred].
- A slow link: versitygw has `--egress-bandwidth-limit` [source: `cmd/versitygw/main.go`]. A proxy container between client and server would do it for all three [inferred].
- A wrong passive address (vsftpd's `ADDRESS`), for `DialWithTrustPasvIP` or its absence [inferred].

**Cannot be shown well in a container:**

- A drop at an exact byte, or a reply the server should never send. A frozen container stops where the socket buffers happen to be (the counts above differ from run to run).
- The servers scoot will really meet: an IIS or appliance FTP server, real S3 (virtual-host addressing, redirects between regions, KMS ETags, request-payer), latency and loss on a real WAN.
- A key's text after it has passed through Airflow.
- Clock skew between client and server.
- `docker pause` on the GitHub runner. It needs the cgroup freezer, which a hosted runner should have, but it was not tried there [inferred].

**Would an in-process fake in Go serve better?** For fault injection at exact points, yes, and the pieces exist.

- SFTP: `pkg/sftp` has `NewRequestServer` with pluggable handlers [source: `request-server.go`]. Over an `x/crypto/ssh` server in the test process, a handler can return a reader that stalls or fails at byte N, or a file that grows between list and fetch [inferred].
- S3: an `httptest.Server` that answers `ListObjectsV2` and `GetObject` can do the same. versitygw's `embedgw` runs the real gateway in process [source], at one gateway a process [docs: package comment].
- FTP: harder. `jlaffaye/ftp` tests against a hand-written mock [source: `conn_test.go`]. `fclairamb/ftpserverlib` (MIT, pushed 24 Dec 2026 [docs]) is a server library; whether it can demand session reuse was not checked.

A fake cannot show what a real server does that nobody predicted: OpenSSH's penalties, vsftpd's reuse rule and `530` to `AUTH TLS`, pure-ftpd's `.` entries, versitygw's region check. Each of those was found here only by running the real server. So: containers for the behaviour of real servers, and fakes for the faults ADR 0020 names (the stall, the cut connection, the file that changes, the size that does not match).

## What should change

**ADR 0028.**

- The S3 condition is met [run], with an addition. Scoot sets `ResponseChecksumValidation: WhenSupported` itself, because the default lives in `LoadDefaultConfig`, which the ADR rules out. It also keeps the SDK's multipart warning out of the log.
- `region` with `endpoint`: one store tried refuses a region it does not use. The ADR's "required unless `endpoint` is set" needs a stated default (for example `us-east-1`) or should stay required [run; the default is my suggestion].
- `ftp` under TLS: "data connections are encrypted whenever the control connection is" is right, but it holds against a strict server only if scoot sets a session cache and `ServerName`, including under `trust_server_certificate: true`. The ADR's "Not established" line about session reuse can go [run].
- `sftp`: the host key checks need `HostKeyAlgorithms` taken from the keys given, for `host_key` and `known_hosts` alike. The mismatch error should give the type of key the server presented [run].
- The "What is read and what is run" section can now point at this note for all three libraries.

**The spec's testing section.**

- Add compose services pinned by digest: atmoz/sftp (with the penalties drop-in, host keys and fixture files from `SCOOT_TEST_FIXTURES`); vsftpd explicit, implicit and plain; versitygw over HTTP and HTTPS, using a test CA as the SQL Server 2017 and Oracle TCPS services already do. Together about 51 MB more to pull, each up in under 4 s [run]. pure-ftpd (75 MB) only if the `MLSD` path is to be tested on every pull request.
- SeaweedFS or RustFS as a second store in an opt-in profile, like `oracle-codepage`.
- The faults ADR 0020 names should be tested with fakes in process, not containers.

**Other tickets.**

- The ticket on what identifies a file (#344) should know that listing and `HeadObject` times differ in precision on some stores.
- If any ticket counts on `feature/s3/manager`, it is deprecated.

## Not established

- Anything on the GitHub runner itself. Every run was on this machine.
- Why FTPS uploads under TLS 1.3 fail against vsftpd.
- Whether Airflow or a secret store flattens a private key's line ends.
- SFTPGo, linuxserver/openssh-server, Garage, Zenko CloudServer and LocalStack, which were read about only. Whether `fclairamb/ftpserverlib` can demand session reuse.
- Real AWS S3: nothing here touched it.
- `docker pause` timing. Where a stall cuts the file depends on buffers, not on the test.

## Sources

Code read at: atmoz/sftp `cfce779`, delfer/docker-alpine-ftp-server `7e6b8d9`, garethflowers/docker-ftp-server `a087424`, stilliard/docker-pure-ftpd `9a9d08c`, versity/versitygw `2543e02`, seaweedfs/seaweedfs `ac10c16`, drakkan/sftpgo `937f730`; the Go module cache for `pkg/sftp` v1.13.13, `jlaffaye/ftp` v0.2.4, `x/crypto` v0.62.0, `aws-sdk-go-v2` `service/s3` v1.119.3, `config` v1.34.3, `service/internal/checksum` v1.11.21, and Go 1.27.5's `crypto/tls`.

- vsftpd.conf(5): https://security.appspot.com/vsftpd/vsftpd_conf.html (`require_ssl_reuse`, `implicit_ssl`, `force_local_data_ssl`, `use_localtime`)
- atmoz/sftp: https://github.com/atmoz/sftp
- delfer/alpine-ftp-server: https://github.com/delfer/docker-alpine-ftp-server
- stilliard/pure-ftpd: https://github.com/stilliard/docker-pure-ftpd
- garethflowers/ftp-server: https://github.com/garethflowers/docker-ftp-server
- SFTPGo: https://github.com/drakkan/sftpgo
- versitygw: https://github.com/versity/versitygw
- SeaweedFS: https://github.com/seaweedfs/seaweedfs
- RustFS: https://github.com/rustfs/rustfs
- Adobe S3Mock: https://github.com/adobe/S3Mock (README, "Important Limitations")
- MinIO: https://github.com/minio/minio (README, archived)
- LocalStack: https://github.com/localstack/localstack (README, archived)
- Garage: https://github.com/deuxfleurs-org/garage
- fclairamb/ftpserverlib: https://github.com/fclairamb/ftpserverlib
- pkg/sftp, jlaffaye/ftp, aws-sdk-go-v2, x/crypto: as in `docs/research/file-location-libraries.md` on `research/file-location-libraries`
- scoot: `compose.yaml`, `Makefile`, `.github/workflows/pull-request.yml`, ADR 0020, ADR 0028
