# Connect to Oracle over TCPS

For the operator whose Oracle source is reached over TCPS: how to turn it on, where the CA that signed the server's certificate goes, and what each refusal means.

You'll need:

- An Oracle whose listener has a TCPS address, and that address's port. It is not the port of the TCP address.
- The name on the server's certificate, and the CA that signed it, as a PEM file or in an auto-login wallet. Ask the database's administrator for both.
- A login that can read the table.

The commands here are written as the binary takes them, `scoot run`. [Install scoot](install-scoot.md) has how to get scoot, what a project needs before its first command, and how to give the image these commands.

An Oracle connection is as the server and your settings make it. With no encryption key on the source it is plain TCP, and native network encryption and data integrity are on only if the server asks for them. The keys are in [Encrypting an Oracle connection](../reference/oracle-source.md#encrypting-an-oracle-connection).

## The project

The examples read `ADVENTUREWORKS.SALES_TERRITORY`, a table of Microsoft's Adventure Works loaded into Oracle with upper-case names. The source already has the two keys that step 1 sets.

```yaml
# sources/aw_oracle.yaml
type: oracle
host: {env: AW_ORACLE_HOST}
port: 2484
service_name: ERPPDB
user: {env: AW_ORACLE_USER}
password: {env: AW_ORACLE_PASSWORD}
tcps: true
```

```yaml
# pipelines/sales/sales_territory.yaml
source: aw_oracle
table: ADVENTUREWORKS.SALES_TERRITORY
target: sales.sales_territory
strategy: full
```

## Connect

1. Set `tcps: true` on the source, and set `port` to the listener's TCPS port. The file above uses 2484, a common choice; yours is whatever the listener has.

2. Write `host` as the certificate names it: with the file above, that name is what `AW_ORACLE_HOST` holds. The certificate needs an alternative name equal to `host`, and Oracle has no `host_name_in_certificate`.

3. Give scoot the CA, in one of the two ways under [Supply the CA](#supply-the-ca). One is enough. With both, a source that names a wallet is checked against the wallet's certificates.

4. Run `scoot doctor` in the project's folder. It connects without a run, and `source_connects` passes:

   ```
   ok       source_connects aw_oracle: connected and answered a query
   ```

5. Run the pipeline. Its last line says that the run succeeded:

   ```
   scoot run
   ```

With `tcps: true` the server's certificate is checked against the CAs scoot trusts and against the source's `host`. When the check fails, `doctor` and a run give the same reason: find it under [When the connection is refused](#when-the-connection-is-refused).

## Supply the CA

**In a file.** A private CA goes in the file `SSL_CERT_FILE` names, as in [Supply a CA bundle](connect-to-a-sql-server-whose-certificate-is-refused.md#supply-a-ca-bundle). The same file then serves every connection scoot makes.

**In a wallet.** Mount a directory that holds an auto-login `cwallet.sso`, **readable by user 65532**, and name it in `wallet`. That is the user the image runs as, and it is neither you nor root: if the refusal says `permission denied`, `chmod o+rx` the directory and `chmod o+r` the file.

With the image the mount is one more `-v`, such as `-v /etc/scoot/oracle-wallet:/certs/oracle-wallet:ro`:

```yaml
# part of a source file
tcps: true
wallet: /certs/oracle-wallet
```

- The wallet's certificates replace the system's CAs and `SSL_CERT_FILE` for that source.
- A wallet that holds no certificate changes nothing: the system's CAs are used.
- The wallet is used only to trust the server's certificate. It is never the login, and a wallet that needs a password is not supported.

## When the connection is refused

Each refusal starts `could not connect to the Oracle server at`, and then gives its reason:

| The reason says | What it means, and what to do |
|---|---|
| `x509: certificate signed by unknown authority` | Scoot has no CA that signed the certificate. [Supply the CA](#supply-the-ca), or add it to the wallet you named |
| `x509: certificate is valid for <names>, not <host>`, or `doesn't contain any IP SANs` | **The name must match.** Write `host` as the certificate names it, with a wallet too |
| `the server closed the connection during the handshake` | With `tcps: true`, most often `port` is the listener's TCP port. Set the TCPS port |
| `read: connection reset by peer`, with `tcps` left out | `port` may be the listener's TCPS port: if it is, set `tcps: true`. If it isn't, look for what else resets the connection, such as a firewall. On Windows the reason says instead, in Windows' own words, that the connection was forcibly closed |
| `the server did not answer within 30s`, after 30 seconds | Nothing answers at `port`: the host does not answer, or a firewall is in the way. Or something there takes the connection and says nothing, such as a listener that hangs |
| `connect: connection refused`, at once | The host answers and nothing listens at `port`: the listener has no address there |
| `wallet: open ... no such file or directory` | `wallet` must be a directory that holds an auto-login `cwallet.sso` |

A refused certificate looks like this:

```
FAILED   source_connects aw_oracle: could not connect to the Oracle server at erp-ora.example.internal:2484: its certificate was refused: x509: certificate signed by unknown authority; give the CA that signed it in the file SSL_CERT_FILE names or in a wallet, or set trust_server_certificate: true to accept the certificate without checking it
```

**A certificate with only a common name** and no alternative names is refused. Only `trust_server_certificate: true` reaches that server, and it skips the check of the certificate altogether:

```yaml
# part of a source file
tcps: true
trust_server_certificate: true
```

## Native encryption, with or without TCPS

`native_encryption` and `data_integrity` ask for Oracle's own encryption and checksums. They are independent of `tcps`, and a server may require them over plain TCP.

`ORA-12660` is the server refusing the level `native_encryption` or `data_integrity` asked for. Scoot reports it as could not connect and names both keys' values, here for a source without `tcps`, at the listener's TCP port:

```
FAILED   source_connects aw_oracle: could not connect to the Oracle server at erp-ora.example.internal:1521: the server refused the connection's native encryption or data integrity level (native_encryption: rejected, data_integrity: accepted): ORA-12660
```

A server that requires native encryption takes scoot's default, `accepted`. Leave both keys out for it.

When a connection is not sure to be encrypted, `doctor`'s `source_connects` says which setting is in force. That is information, and the check passes:

```
ok       source_connects aw_oracle: connected and answered a query; tcps is false, so whether it is encrypted is up to the server and the levels in force: native_encryption: accepted, data_integrity: accepted
```

## Related

- [An Oracle source](../reference/oracle-source.md): every key of the source file, and what `validate` refuses.
- [Operating an Oracle source](../reference/operating-an-oracle-source.md): what scoot sets on every Oracle connection.
- [What is tested](../reference/what-is-tested.md#operating-an-oracle-source): which Oracle versions and settings this was tested against.
