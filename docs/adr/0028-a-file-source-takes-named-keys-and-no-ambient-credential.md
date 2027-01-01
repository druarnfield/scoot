# A file source takes named keys, and no credential scoot was not pointed at

A file source is declared in a source file like any other source. Its `type` is `local`, `sftp`, `ftp` or `s3`, and every setting is a named key of scoot's own. Every secret is a reference to an environment variable the source file names (ADR 0006). Scoot reads no credential it was not pointed at: no AWS profile, single sign-on or instance role, no SSH agent, no key file on disk. Encryption follows ADR 0017 in spirit: each kind has a stated default, and anything weaker is a key the author writes.

Three alternatives were turned down.

- **The AWS SDK's default chain for S3.** It finds ambient variables, shared profiles, single sign-on and the role of the machine it runs on. ADR 0006 keeps environments apart by which named variables are set where; a credential found by a chain is one no project file names, and a run on a developer's machine could reach a production bucket through a profile nobody chose. What reopens this: scoot running on AWS compute where a role is the only credential allowed.
- **A private key file, or the SSH agent, for SFTP.** ADR 0006 turned mounted secret files down because Airflow gives a container its secrets only as environment variables. The key's text in a variable is the same mechanism as a password. A key file path is the first thing to add if developers ask for it.
- **A block of settings for each environment inside a source file.** A source has one connection, the same in every environment, and an author who wants dev and prod to differ gives a key as a reference and sets the variable differently on each machine. A file source keeps that rule. The list of loaded files (ADR 0021) is load state, held for each environment already, so roots that differ between environments confuse nothing.

## The keys

Every address key is a literal or a reference: `host`, `port`, `user`, `root`, `bucket`, `region`, `endpoint`. A key that belongs to another type is refused as an unknown key, as today.

**`local`**

- `root`: required, an absolute path. A share is mounted by the operating system and scoot holds no credential for it.

**`sftp`**

- `host`; `port` (default 22); `user`; `root`, required.
- Exactly one login: `password`, or `private_key`, whose variable holds the key's text, with an optional `private_key_passphrase`.
- Exactly one way to check the host key, and `validate` refuses a source with none, because there is nothing to check against by default:
  - `host_key`: the server's public key as `ssh-keyscan` prints it (`ssh-ed25519 AAAA…`), a literal, or a list of them for a server that is changing keys;
  - `known_hosts`: the path of an OpenSSH `known_hosts` file;
  - `trust_host_key: true`, which skips the check.
- When the host key does not match, the error gives the key the server presented and its type, so an author can check it and copy it.
- Scoot asks the server for the key types of the keys it was given, for `host_key` and `known_hosts` alike. Left to the library's own order, a server presented its RSA key and a correctly pinned ed25519 key was refused.

**`ftp`**

- `host`; `port` (default 21, or 990 under `encrypt: implicit`); `user`; `password`; `root`, required. An anonymous server is `user: anonymous` with any password.
- `encrypt`: `explicit` (the default: `AUTH TLS` on the control connection, and the connection fails if the server has none), `implicit` (TLS from the first byte) or `disable` (plain FTP). Data connections are encrypted whenever the control connection is. For that to hold against a server that demands the data connection reuse the control connection's TLS session, scoot always sets a TLS session cache and a server name (from `host_name_in_certificate`, else `host`), under `trust_server_certificate: true` too, and uses one TLS configuration for both connections.
- Passive mode only.
- No time zone key. A server without `MLSD` lists times to the minute in a zone it does not state. Finding loaded files is not harmed, since a listing that moves leads to a fetch and a hash (ADR 0021), but a pipeline that declares `settled_for` (ADR 0023) against such a server fails, saying why.

**`s3`**

- `bucket`, required; `root`, an optional folder in the bucket. The source's root is the bucket, or that folder in it.
- `region`, required always. An S3-compatible store may refuse a region it does not use, and scoot does not pick one for the author.
- `endpoint`: the URL of an S3-compatible store. `https://` or `http://` says whether the connection is encrypted.
- `path_style`: `true` or `false` (the default). It is never guessed from `endpoint`.
- `access_key_id`, `secret_access_key` and, optionally, `session_token`. Nothing else is a credential.

**Certificates, for `ftp` under TLS and `s3` over HTTPS.** Four of ADR 0017's SQL Server keys, with the same meanings: `trust_server_certificate`, `host_name_in_certificate`, `certificate` (a CA file that replaces the system CAs) and `tls_min`. Here scoot builds the TLS settings itself, so the rule "what the driver has and nothing on top" does not limit them; the names are kept so one word means one thing across source types. `server_certificate`, which pins one certificate, is left out until someone needs it. `validate` refuses any of the four under `encrypt: disable` or an `http://` endpoint.

## Consequences

- **The secrets** are `password`, `private_key`, `private_key_passphrase`, `secret_access_key` and `session_token`. Each must be a reference; a literal is refused as a literal password is today. Each is redacted wherever a password is. A private key is many lines, so its whole text and each line of it are scrubbed. `access_key_id` is treated as `user` is: a literal or a reference, and it may be printed. `doctor`'s warning that a secret under six characters is not redacted covers the new keys.
- **The redactor has to be widened** before any of these kinds ships. Today it knows `password` keys only.
- **Time limits and retries are not settings.** Reaching the host and logging in is given 30 seconds, as for SSAS. Retries and the minute without bytes are fixed by ADR 0020.
- **`doctor` gains no check name.** `source_connects` connects, logs in and lists the root once, and fetches nothing; for `local` it checks that the root exists, is a folder and can be listed. A failure says which step failed: reaching the host, the host key or certificate, the login, or the root. On success the message names the setting in force when the connection is not fully checked (`trust_host_key: true`, `encrypt: disable`, `trust_server_certificate: true`, an `http://` endpoint), as information and not a warning. For `ftp` it says whether the server offers `MLSD`.
- **The S3 library is `aws-sdk-go-v2`,** given static credentials only. The condition it was chosen on, that it is shown to read from the S3-compatible store the tests use, is met: it listed, read and checked ETags against four such stores. Scoot switches response checksum validation on (`WhenSupported`) itself, because that default is filled in by the SDK's configuration loader, which reads ambient credentials and which scoot therefore never calls; without it, bytes changed under a stored checksum were returned with no error. The SDK's warning on every read of a multipart object is kept out of the run log. `minio-go` is easier to point at such a store, but its server project is archived and what becomes of the client was not established. With static keys alone, the choice changes nothing an author writes.
- **A new `type` needs every switch** that today falls through to SQL Server: the variables a source needs, the problems of resolving them, the redactor's list, `validate`, the connection, and the generated schema.
- ADR 0017 says SSAS is reached "over HTTP or HTTPS as its URL says". An SSAS source has no URL and no TLS key; it is `host` and `port` over native TCP. That line is wrong and is not a precedent for `endpoint`.

## What is read and what is run

When this was decided nothing had been run against an SFTP, FTP or S3 server. What each library allows was read in its source (`pkg/sftp` v1.13.13 on `x/crypto/ssh`, `jlaffaye/ftp` v0.2.4, `aws-sdk-go-v2` `service/s3` v1.119.3). How sources, secrets, redaction and `doctor` work today was read in scoot's code.

The three cases left untried were then run against servers in containers (issue #386; `docs/research/location-test-servers.md` on branch `research/location-test-servers`), and this record was amended on 27 December 2026 with what they showed: the host key types scoot asks for, the session cache and server name for FTPS, the checksum setting for S3, and `region` required always, since one store refused a region it does not use. Each works only with a setting scoot adds itself, and none changes a key an author writes but `region`.

Not established: anything in GitHub Actions; real AWS S3; a private key's text carried in an environment variable through Airflow.

## Amendment: Windows authentication is pointed at, not found

*Added 30 December 2026.*

An environment or a SQL Server source may ask for Windows authentication, and scoot then logs in as the Windows account it is running as. That account is a credential no variable holds, which is what this record refused for S3 and SFTP. It is allowed because the project file asks for it by name: scoot never tries it when a password fails or is missing, and no chain looks for it. What was refused above is a credential nobody chose.

ADR 0006 keeps environments apart by which variables are set where. An environment under Windows authentication has no such variable, so what guards it is what that account may do on the server. That is outside scoot and has to be managed there.

Only the Windows binary can do it. Kerberos from Linux is not offered.

### An SSAS source may ask for it too

*Added 1 January 2027. Decided, and not yet built.*

An SSAS source asks with the same key and the same words, `authentication: windows`, under the same rules: `user` and `password` are refused beside it, and scoot never falls back in either direction. It is one idea across source types, so it keeps one name. The Windows binary reaches Windows' own security interface by its own declarations, with no new dependency, and the Linux binary refuses when it connects, as it does for SQL Server.

When this was decided, a login so had been seen only against an SSAS on the same machine as scoot (issue #558). A server on another machine, a domain account and Kerberos had not been seen.
