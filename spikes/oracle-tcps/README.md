# TCPS and the native encryption levels through the go-ora copy

A throwaway prototype for ticket 202 (map 152). Nothing here is merged. Run on 22 December 2026 on the dev machine.

**It works.** Every Oracle key ADR 0017 offers does what the ADR says, over TCPS and over TCP, and a read through the raw sink returns the same bytes under every setting that connects. Every refusal comes at connect, never at the first statement.

## What ran

- **Driver**: the go-ora copy of the fork ticket's branch (`spikes/read-rate/go-ora-v3`, v3 at `827975e` with scoot's four changes), through `database/sql`.
- **Server**: a throwaway `gvenzl/oracle-xe:21-slim-faststart` in a compose project of its own (`compose.yaml` here), with a TCPS address added to its listener and an auto-login server wallet (`server-config.sh`). The server negotiates TLS 1.2. Not a 19c, not the code-page Oracle.
- **Certificates**: a throwaway CA, and a server certificate naming `localhost` as an alternative name. Wallets were built with `orapki` from the Oracle Free image compose pins, in a container with no network (`make-certs.sh`): the slim XE image has `orapki` but no Java to run it. XE 21 reads a wallet built by release 23's `orapki`.
- **Probe**: `main.go` makes one connection with scoot's guards (`SERVER LOCATION=UTC`, `FAST LOGIN=FALSE`, `PREFETCH_ROWS=1000`, the session time zone set to +00:00), reports the session's protocol (`SYS_CONTEXT('USERENV','NETWORK_PROTOCOL')`) and its native services (`V$SESSION_CONNECT_INFO`), reads a date and two timestamps by the driver's own decoding, and reads a 5,000-row, 7-column table through the raw sink, hashing every byte. `run.sh` runs every case; the reports are in `out/`.

## Certificates and wallets (server at its defaults)

| Case | Result |
|---|---|
| `tcps`, CA in `SSL_CERT_FILE`, host `localhost` | connects, session is `tcps` |
| `tcps`, CA not trusted (another CA in `SSL_CERT_FILE`, or the system CAs) | refused: `tls: failed to verify certificate: x509: certificate signed by unknown authority` |
| `tcps`, CA trusted, host written `127.0.0.1` | refused: `tls: failed to verify certificate: x509: cannot validate certificate for 127.0.0.1 because it doesn't contain any IP SANs` |
| `trust_server_certificate`, CA not trusted, either host | connects, `tcps` |
| `wallet` holding only the CA, the CA not in `SSL_CERT_FILE` | connects, `tcps` |
| the same, host `127.0.0.1` | refused, the IP SANs text: a wallet does not skip the name check |
| `wallet` holding another CA, the right CA in `SSL_CERT_FILE` | refused, unknown authority: the wallet's certificates replace the system CAs |
| `wallet` holding no certificate | the system CAs and `SSL_CERT_FILE` are used: connects if they hold the CA, unknown authority if not |
| wallet directory missing, or with no `cwallet.sso` | refused: `open <dir>/cwallet.sso: no such file or directory` |
| `cwallet.sso` unreadable | refused: `open <dir>/cwallet.sso: permission denied` |
| `cwallet.sso` is not a wallet | refused: `TCPS: Invalid SSL Wallet (Magic)` |
| `wallet` without `tcps`, on the TCP port | connects over `tcp`; the wallet is read and has no effect |
| `trust_server_certificate` with a wallet holding another CA | connects: the wallet has no effect |
| `tcps` asked of the plain TCP port | refused: `EOF` |
| plain TCP asked of the TCPS port | refused: `read tcp <addr>-><addr>: read: connection reset by peer` |
| `tcps` asked of a port nothing listens on | refused: `dial tcp [::1]:11539: connect: connection refused` |
| `tcps`, the listener's own wallet missing (a slip in set-up, kept) | refused: `EOF`, whatever the client's setting |

**A server certificate with only a common name** (`CN=localhost`, no alternative names): refused with the CA trusted and with a wallet holding the CA, `tls: failed to verify certificate: x509: certificate relies on legacy Common Name field, use SANs instead`. Only `trust_server_certificate: true` connects to it.

Go types, for recognising a refusal without its text: a certificate refusal is a `*tls.CertificateVerificationError` wrapping `x509.UnknownAuthorityError` or `x509.HostnameError` (no IP SANs and the legacy common name are both `HostnameError`). A wallet file error is a `*fs.PathError`. A bad wallet, and the `EOF`, are bare `*errors.errorString`. A wrong port is a `*net.OpError` or that `EOF`.

## TCPS with native encryption, and the levels over TCP

The same in every cell over TCPS and over TCP: TCPS changes nothing about the native negotiation, and native encryption runs inside TLS when both are on.

| Client `native_encryption` and `data_integrity` | Server `rejected` | Server `accepted` (default) | Server `requested` | Server `required` |
|---|---|---|---|---|
| `accepted` (default) | off | off | on | on |
| `rejected` | off | off | off | **refused** |
| `requested` | off | on | on | on |
| `required` | **refused** | on | on | on |

"On" is `AES256 Encryption service adapter` and `SHA1 Crypto-checksumming service adapter` in the session's banners. The two keys are independent: one `required` and the other `rejected` turns on just the one where the server allows it, and is refused where the server rejects or requires both.

**A refusal here is misreported by the driver**: `ORA-00001: Unique constraint violation`, a `*network.OracleError` with `ErrCode` 1. The server sends ORA-12660 in the service's header (seen in the driver's trace of one refusal: `00 00 31 74`); the driver reads the packet header's error flag, 1, as an error code first (`advanced_nego/advanced_nego.go`, `readHeader`) and never gets to it.

**Decided by the owner, 22 December 2026: fixed in the fork.** A fifth change to the copy (+7 -1 in `advanced_nego.go`, `Read`): the header's flag no longer ends the read, so the service's own code is returned. Run after it (`out/after-fork-change.txt`): every refusal is a `*network.OracleError` with `ErrCode` 12660 and the text `ORA-12660` alone (the driver has no message for it), over TCP and TCPS, and every pairing that connected before still connects and reads the same bytes.

## The guards and the raw sink

All 43 connections that succeeded in `run.sh`, over `tcp` and `tcps`, with native services off, on, or one of the two: the session time zone reads `+00:00` after the guard, the driver's own read returns the same date and timestamps, and the raw sink read is 5,000 rows and 35,000 values with the same SHA-256.

## When a failure is reported

Always at connect (`db.Conn`), never at the first statement. The driver does not call the handshake itself, but its first write does.

## What a compose service for the suite would need

- No new image and no new service: the `oracle` service can carry it. A second address on the listener (`PROTOCOL = TCPS`, a port of its own, published on loopback), and `WALLET_LOCATION` and `SSL_CLIENT_AUTHENTICATION = FALSE` in `listener.ora` and `sqlnet.ora`, which this image keeps under `/opt/oracle/oradata/dbconfig/XE/`. The listener must be restarted once after; a script in `/container-entrypoint-initdb.d` is the image's place for that. Not tried as such: here it was done by hand with `docker exec`.
- A server wallet mounted read-only (that works), a CA file, and a client wallet holding the CA. The image cannot build them, so either they are committed as test fixtures (throwaway keys, a long expiry, a certificate with `localhost` as an alternative name), or CI builds them with another image's `orapki`.
- With the server left at its defaults, one service covers a connect-and-load test for each of: `tcps` with `SSL_CERT_FILE`, `trust_server_certificate`, `wallet`, and each native level (`requested`, `required`, `rejected`), over TCP and over TCPS. The two refused cells need a server set to `required` or `rejected`, so a second service or none.

## Not run

Mutual TLS from a client key in a wallet, a 19c, the code-page Oracle (release 23), a wallet as the login, an expired certificate, a TLS version other than the 1.2 this server chose, native algorithms other than the defaults, a listener that redirects.
