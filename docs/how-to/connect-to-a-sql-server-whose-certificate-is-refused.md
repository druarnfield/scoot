# Connect to a SQL Server whose certificate is refused

For the operator whose connection to SQL Server fails over its certificate: what each refusal means, and how to supply a CA, a name or a pinned certificate. Words in **bold** are defined in the [glossary](../../GLOSSARY.md).

This is about SQL Server; for Oracle see [Connect to Oracle over TCPS](connect-to-oracle-over-tcps.md). SQL Server connections are encrypted by default; the keys that change it are in [Encrypting a SQL Server connection](../reference/sqlserver-encryption.md), the same on the environment and on a SQL Server source. `scoot doctor` tests every connection without a run. `environment_connects` and `source_connects` say which setting is in force when a session is not fully encrypted (`encrypt: disable` or `optional`); that is information, and the check passes.

A certificate that is refused fails the connection with Go's reason, starting `x509:`, and advice that names only what can help under the settings in force:

- `certificate signed by unknown authority`: supply the CA in the file `SSL_CERT_FILE` names or in `certificate`, or trust the certificate. With `certificate` set, check that the file holds the CA: one that holds no certificate is not an error of its own, and refuses every server this way.
- `certificate is valid for <names>, not <host>`: set `host_name_in_certificate`, or trust the certificate.
- `doesn't contain any IP SANs`: the server was reached by an address and the certificate names none. If it names a host, set `host_name_in_certificate` to that name; if it names none, it is the next case.
- `not valid for any names` or `relies on legacy Common Name field`: the certificate has no subject alternative name. `host_name_in_certificate` cannot help, because Go checks a name against the alternative names only and never against the common name. Set `server_certificate` to a file that holds that certificate, have it reissued with an alternative name, or set `trust_server_certificate: true`.

Four refusals have no `x509:` reason, and scoot words them by the setting in force:

- **The certificate is not the one `server_certificate` names.** If the server's certificate was replaced, put the new one in the file. SQL Server's self-signed fallback certificate is made afresh each time the server starts, so do not pin that one.
- **`encrypt: disable`** to a server that forces encryption: leave `encrypt` out.
- **`tls_min`** above what the server offers: set a lower one or leave it out.
- **`encrypt: strict`** to a server that has no TDS 8, or no certificate set up for it: leave `encrypt` out.

`environment_connects`, and every command that connects, fails with that reason after `could not connect to the SQL Server at`, or says that the server refused the login.

**`encrypt: strict`** to SQL Server 2022 as first released, build 16.0.1000.6, is not refused when connecting, and scoot does not word it: the connection is made and the run then fails with `state_unwritable` and SQL Server error 8005, "The incoming tabular data stream (TDS) remote procedure call (RPC) protocol stream is incorrect". That build refuses every procedure call under TDS 8, and a run starts with one. It is Microsoft's known issue "RPC calls fail with `Encrypt=Strict`", fixed from build 16.0.1050.5 (KB5021522) and in every cumulative update: update the server, or leave `encrypt` out until it is.

## Supplying a CA bundle

The image ships only public CAs. For a server whose certificate a private CA signed, mount the CA bundle, **readable by user 65532**, and set `SSL_CERT_FILE`:

```sh
docker run --rm --env-file prod.env \
  -v /etc/pki/corp-ca.pem:/certs/ca.pem:ro -e SSL_CERT_FILE=/certs/ca.pem \
  -v /srv/finance_dw:/project:ro scoot:0.3.0 doctor
```

`SSL_CERT_FILE` names the CA file scoot reads in place of the system's bundle file. Scoot also reads the system's certificate directories, so in the image the public CAs stay trusted beside the CAs in your file. `SSL_CERT_DIR` names directories to read in place of the system's. Alternatively, build a derived image that carries the bundle, or name the CA file in one connection's `certificate`: mount it readable by user 65532, too. It is then the only CA file that connection is checked against. The `ca_bundle` check in `doctor` fails when the path does not exist, is unreadable by the user scoot runs as, or the file holds no certificate.

With the Linux binary the same two variables work, the file needs to be readable only by the user who runs scoot, and a CA already in the system's trust store needs no variable.

On Windows a private CA goes in the Windows certificate store, among the trusted root certificates, and scoot then needs no variable. `SSL_CERT_FILE` and `SSL_CERT_DIR` work there too, and are read in place of the store: with either one set, a CA that only the store holds is not trusted.

## Names, pinned certificates and trust

- A server reached by an alias or an address, whose certificate names it otherwise, needs `host_name_in_certificate: <the name on the certificate>` in the environment (or SQL Server source).
- A server presenting SQL Server's self-signed fallback certificate is reached with `trust_server_certificate: true`, which accepts any certificate, or, until the server next starts, with `server_certificate`.
- A server with a lasting certificate that has no names is reached with `server_certificate`, which still proves it is that server.

The lowest TLS version is Go's default, 1.2, unless `tls_min` says otherwise; an old instance that cannot speak it needs `tls_min: 1.0` or `1.1`. To the environment and to a SQL Server source scoot always gives the driver `encrypt` and `trustservercertificate` written out, as your settings or scoot's defaults (`mandatory`, `false`) have them, since the driver's own defaults encrypt only the login and check no certificate. It never sets the driver's `connection timeout`.

Tested in part: [what is tested](../reference/what-is-tested.md#a-connection-to-sql-server-over-tls).

A SQL Server 2017 can make itself a certificate with a negative serial number, which Go refuses by default; scoot is built to accept one, so such a server is reached as before, with `trust_server_certificate: true`.
