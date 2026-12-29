# An Oracle source

For the person who writes a project's files: every key of a source file of type `oracle`, and the keys that encrypt its connection.

| Key | Described |
|---|---|
| `type` | [A source file](project-layout.md#a-source-file) |
| `host`, `port`, `service_name`, `user`, `password` | [The connection](#the-connection) |
| `tcps`, `trust_server_certificate`, `wallet`, `native_encryption`, `data_integrity` | [Encrypting an Oracle connection](#encrypting-an-oracle-connection) |

## The connection

```yaml
# sources/oracle_prod.yaml
type: oracle
host: {env: ORACLE_PROD_HOST}
service_name: PRODPDB
user: {env: ORACLE_PROD_USER}
password: {env: ORACLE_PROD_PASSWORD}
```

Oracle takes `host`, `port` (default 1521), `service_name`, `user`, `password` and the encryption keys below. There are no Oracle TNS aliases or SIDs.

## Encrypting an Oracle connection

Five optional keys. A source that sets none connects over plain TCP, with native encryption and integrity as the server asks.

| Key | Values | Rule |
|---|---|---|
| `tcps` | `true`, `false` (default) | Connects over TCPS. `port` must then be the listener's TCPS port |
| `trust_server_certificate` | `true`, `false` (default) | `true` skips the check of the TCPS certificate |
| `wallet` | a directory | Holds an auto-login `cwallet.sso`, used only to trust a TCPS certificate. Its certificates replace the system's CAs. It is never the login, and a wallet that needs a password is not supported |
| `native_encryption` | `accepted` (default), `rejected`, `requested`, `required` | Oracle's native network encryption |
| `data_integrity` | the same four | Oracle's native checksums |

```yaml
# part of a source file
# over TCPS, trusting the CA in a wallet
port: 2484
tcps: true
wallet: /certs/oracle-wallet
```

- `validate` refuses `trust_server_certificate` (at either value) or `wallet` without `tcps: true`, and `wallet` with `trust_server_certificate: true`.
- When it turns on what an `{env: NAME}` holds, the refusal comes when the value is read.
- The two native keys are independent of each other and of `tcps`, and no pairing of them is refused.
- `validate` does not look for the wallet: a directory that is not there, a certificate that is not trusted and a level the server refuses are all found when scoot connects.
- `scoot doctor` connects without a run.

[Connect to Oracle over TCPS](../how-to/connect-to-oracle-over-tcps.md) says how to supply a CA.

Tested in part: [what is tested](what-is-tested.md#operating-an-oracle-source).
