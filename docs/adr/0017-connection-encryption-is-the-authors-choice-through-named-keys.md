# Connection encryption is the author's choice, through named keys

Until the Go drivers, scoot always encrypted a SQL Server connection and had no key to say otherwise, and an Oracle connection was whatever the extension made it. The owner's direction on 21 December 2026 is that scoot makes no assumption about encryption and allows what each driver allows. So every encryption setting of `microsoft/go-mssqldb` and of `sijms/go-ora` at the pinned versions becomes a named key of scoot's, and a project that sets none of them connects exactly as it does today.

For SQL Server that default is the whole session encrypted and the certificate checked against the host's name. For Oracle it is plain TCP with native network encryption and integrity accepted when the server asks for them. Scoot therefore encrypts SQL Server by default and says so; of Oracle it says that a connection is as the server and the author's settings make it. Making Oracle encrypted by default would stop every existing project from connecting.

The alternative was to pass driver options through as written. It was turned down because an author could then set what scoot fixes for correctness: the packet size and `connection timeout` on SQL Server (ADR 0014), and the session time zone, `SERVER LOCATION`, `FAST LOGIN` and `PREFETCH_ROWS` on Oracle. A third course, scoot building TLS settings a driver lacks, was turned down as well: scoot offers what the driver has and nothing on top.

## The keys

**SQL Server**, on an environment and on a SQL Server source, beside `trust_server_certificate` and `host_name_in_certificate`, which keep their meaning and defaults:

- `encrypt`: `mandatory` (the default: the whole session is encrypted, and the connection fails if the server cannot), `optional` (only the login is encrypted unless the server forces more), `disable` (no TLS), `strict` (TDS 8, SQL Server 2022 or later; the certificate is always checked). The words are the driver's; `true` and `false` are not used because `false` still encrypts the login.
- `certificate`: the path of a CA file, PEM or DER. It replaces the system CAs and `SSL_CERT_FILE` for that connection.
- `server_certificate`: the path of the one certificate the server must present, compared byte for byte, with no check of chain, expiry or name.
- `tls_min`: `1.0`, `1.1`, `1.2` or `1.3`. Unset is Go's default, 1.2.

**Oracle**, on an Oracle source:

- `tcps`: `true` or `false` (the default). The author gives the TCPS port.
- `trust_server_certificate`: `false` (the default) or `true`, which skips the check of a TCPS certificate.
- `wallet`: the path of a directory holding an auto-login `cwallet.sso`, used only to trust a TCPS certificate. Its certificates replace the system CAs. A wallet that needs a password is not supported, so there is no new secret.
- `native_encryption` and `data_integrity`: each `accepted` (the default), `rejected`, `requested` or `required`.

A path is a string value like `host`: a literal or a reference to an environment variable.

## Consequences

- No pass-through of driver options exists, and none is to be added for encryption.
- `validate` refuses a key that can have no effect, as it does today for `trust_server_certificate: true` with `host_name_in_certificate`. For SQL Server: `server_certificate` with `certificate` or `host_name_in_certificate`; `trust_server_certificate: true` with `certificate`, `server_certificate` or `encrypt: strict`; any certificate key or `tls_min` with `encrypt: disable`. For Oracle: `trust_server_certificate` or `wallet` without `tcps: true`; `trust_server_certificate: true` with `wallet`. A `certificate` or `server_certificate` written as a literal path must end `.pem` or `.der`, in either case, and `validate` refuses any other: the driver goes by the name and takes no other. That is all `validate` checks of a path. The ending of a path from an environment variable, and whether a file or directory exists, are found when connecting, since `validate` may run on another machine.
- `doctor` gains no check and no failure. `environment_connects` and `source_connects` say in their message which setting is in force when a connection is not fully encrypted. That is information, not a warning.
- Certificate advice names only what can help under the setting in force: no `SSL_CERT_FILE` when `certificate` is set, no certificate advice under `disable`, and for Oracle over TCPS `SSL_CERT_FILE`, `wallet` or `trust_server_certificate`.
- Oracle has no `host_name_in_certificate`, CA file key or TLS minimum, because go-ora has none. A private CA is given through `SSL_CERT_FILE` or a wallet.
- A wallet is never the login: scoot always sends a password, and go-ora takes a password from a wallet only when none is given. A client key in the wallet would be presented to the server; that is not tested and not supported.
- The Oracle keys arrive with the Oracle read cutover. The SQL Server keys arrive together at the SQL Server target cutover, for sources and environments alike, so that no key works on a source and not on an environment.
- The integration suite holds one connect-and-load test for each setting shown to work on the compose servers. What cannot be reached there is named in the docs as untested.
- SSAS is untouched: it is reached over HTTP or HTTPS as its URL says.

## What is read and what is run

Every setting above was read in the drivers' sources (go-mssqldb v1.12.0; go-ora v3 at commit `827975e`). Run so far, on earlier tickets: SQL Server with `mandatory`, with and without trust and with `host_name_in_certificate` (#184); Oracle native encryption off, requested and required on XE 21, where the pinned driver connects, and on one unpatched 19c, where it fails once the server turns native encryption on (#177). `native_encryption: rejected` may be the way to reach a 19c that only requests it; nobody has tried.

Not run: TCPS in any form (#202); `optional`, `disable`, `strict`, `certificate`, `server_certificate` and `tls_min` (#203); whether TCPS and native encryption can be asked for together (#202). The keys and the refusals above are conditional on those two runs.

## Amendment: `SERVER LOCATION` is no longer fixed

*Added 22 December 2026, with the Oracle read cutover (#218).*

The decision names `SERVER LOCATION` among what scoot fixes on an Oracle connection. Scoot sets none. Every session is put at +00:00 and scoot's own decoders read a date's bytes, so nothing on the read path uses the driver's idea of where the server is. What scoot fixes on Oracle is the session time zone, `FAST LOGIN` off, `PREFETCH_ROWS` at 1,000 (25,000 since 27 December 2026, ADR 0015) and LOBs read inline. The reason against passing driver options through is unchanged.

## Amendment: the SQL Server keys as run

*Added 23 December 2026, with the SQL Server keys (#225).*

The run this record was conditional on (#203) upheld every key. `strict` is kept. SQL Server 2017, 2019 and 2022 on Linux refuse it; SQL Server 2022 on Windows takes it, and the Windows job runs a pipeline under it there (#227). The rule on `.pem` and `.der`, above, came from that run.

Under `encrypt: disable` the other five keys are refused whatever their value, `trust_server_certificate: false` included, as the Oracle keys are without `tcps`.

One thing is set around the driver, not on top of it. Given a certificate name with a colon in it, which an IPv6 address is, go-mssqldb puts a check of the common name in place of the CA file's. Scoot gives it the name after the file, so that `certificate` means the same for every host.
