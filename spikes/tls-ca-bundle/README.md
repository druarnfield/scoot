# Spike: SQL Server certificate verification with a supplied CA bundle

Does the `mssql` extension, running in the distroless image, verify a SQL
Server certificate issued by a private CA when the CA is supplied as a mounted
bundle?

## What was run

- `probe`, a Go binary embedding DuckDB v2.0.1 with `mssql` v0.3.0, in the
  same distroless image as `spikes/go-duckdb-image` (167 MB with one
  extension). It attaches a server, reads one row and prints `OK` or the error.
- Two throwaway SQL Server 2019 containers (15.0.4520.7) on a private docker
  network:
  - one with a certificate for `sql.scoot.test` issued by a CA generated for
    the run, also reachable as `alias.scoot.test` and by address;
  - one with no certificate configured, so it presents SQL Server's
    self-signed fallback certificate.
- `./run.sh` generates the CA and certificates, starts the servers, runs every
  case below and removes everything. It needs only docker and openssl. Nothing
  outside the private network is contacted and the dev servers are not used.

## Results

Every case was run twice with the same outcome, except B8 and B9, run once. "No bundle" means the image as
built: it holds only public CAs.

### A. CA-issued certificate, nothing supplied

| Case | Connection | Result |
|---|---|---|
| A1 | No certificate option given | Refused: `unable to get local issuer certificate` |
| A2 | `TrustServerCertificate=no` | Refused, same text |
| A3 | `TrustServerCertificate=yes` | Connects |
| A4 | `Encrypt=no` | Connects. Nothing is verified |

Verification is the default. The full error text is:

```
Invalid Input Error: MSSQL connection validation failed: TLS negotiation failed
to sql.scoot.test:1433 - check TLS configuration. Details: TLS handshake failed:
certificate verification failed for sql.scoot.test: unable to get local issuer
certificate. Set TrustServerCertificate=yes to accept this server's certificate
without verification, or HostNameInCertificate=<name> if the certificate is
valid but issued for a different name
```

### B. Ways of supplying the CA

| Case | How the CA is supplied | Result |
|---|---|---|
| B1 | Bundle mounted, `SSL_CERT_FILE` set to it | Connects |
| B2 | Hashed directory mounted, `SSL_CERT_DIR` set to it | Connects |
| B4 | Bundle mounted over `/etc/ssl/certs/ca-certificates.crt`, no variable set | Connects |
| B9 | Hashed directory mounted over `/etc/ssl/certs`, no variable set | Connects |
| B3 | Bundle mounted at `/etc/ssl/cert.pem`, no variable set | Refused |
| B8 | Bundle mounted at `/etc/ssl/cert.pem`, `SSL_CERT_FILE` set to empty | Refused |
| B5 | `SSL_CERT_FILE` set to an unrelated CA | Refused |
| B6 | `SSL_CERT_FILE` set to a file that does not exist | Refused |

All refusals read `unable to get local issuer certificate`.

**`SSL_CERT_FILE` is what the extension reads**, and `SSL_CERT_DIR` beside it.
The extension links its own OpenSSL 3.5.4 and calls
`SSL_CTX_set_default_verify_paths`, so these are OpenSSL's standard variables.

B3 and B4 look backwards until one fact is known: **the distroless base image
already sets `SSL_CERT_FILE=/etc/ssl/certs/ca-certificates.crt`.** So:

- OpenSSL's built-in file path (`/etc/ssl/cert.pem`) is never consulted in this
  image (B3), and an empty variable does not bring it back (B8).
- Replacing the file the variable already points at works with no variable
  set (B4).
- Setting `SSL_CERT_FILE` to a site bundle *replaces* the public CAs for this
  process. Nothing in step 1 needs public CAs at run time. A site that wants
  both uses `SSL_CERT_DIR` (B2), which is read in addition, or a combined
  bundle.

A hashed directory holds each certificate under the name
`<openssl x509 -hash>.0`. A bundle is a plain PEM file and is simpler.

The container runs as a non-root user (65532), so the mounted file must be
readable by others.

### C. Host name

All with the CA supplied as in B1.

| Case | Connection | Result |
|---|---|---|
| C1 | By a name the certificate does not carry | Refused: `hostname mismatch` |
| C3 | By address | Refused: `IP address mismatch` |
| C2 | By the other name, with `HostNameInCertificate=sql.scoot.test` | Connects |
| C4 | By the right name, with `HostNameInCertificate` set to a wrong one | Refused: `hostname mismatch` |
| C5 | By the other name, with `TrustServerCertificate=yes` | Connects |

A wrong host name is refused. The name checked is the host in the connection,
unless `HostNameInCertificate` names another.

### D. SQL Server's self-signed fallback certificate

| Case | Connection | Result |
|---|---|---|
| D1 | Verifying, nothing supplied | Refused: `self-signed certificate` |
| D2 | Verifying, an unrelated CA supplied | Refused, same text |
| D3 | `TrustServerCertificate=yes` | Connects |

A server with no certificate configured can only be reached with
`TrustServerCertificate=yes`. Its fallback certificate is regenerated at every
start and is not issued for the server's name, so there is nothing stable to
put in a bundle.

### E. The same options in a secret

`CREATE SECRET (TYPE mssql, …)` with `trust_server_certificate` and
`host_name_in_certificate` behaved exactly as the connection-string keys did:
refused without the bundle (E1), connected with it (E2), connected with
`trust_server_certificate true` (E3), refused under the other name (E4), and
connected under it with `host_name_in_certificate` (E5).

## Not tested

- A chain with an intermediate CA, an expired certificate, a wildcard
  certificate, and a certificate carrying an address.
- SQL Server 2016 and 2017, and their older TLS defaults.
- A real network; both ends were containers on one host.
- The dev server, which presents the fallback certificate and so matches D.
- The `oracle_scanner` extension. Oracle over TCPS has its own wallet
  mechanism and is not covered here.

## Verdict

**Works.** The `mssql` extension in the distroless image verifies the
certificate chain and the host name by default, and a private CA supplied as a
mounted bundle with `SSL_CERT_FILE` is honoured. Three things to carry into the
spec:

1. Setting `SSL_CERT_FILE` replaces the image's public CAs, because the base
   image presets that variable. `SSL_CERT_DIR` adds instead.
2. A server reached by an alias or an address needs `HostNameInCertificate`
   (`host_name_in_certificate` in a secret), or it is refused.
3. `Encrypt=no` connects with no verification at all, whatever
   `TrustServerCertificate` says.
