# An SSAS source

For the person who writes a project's files: every key of a source file of type `ssas`, and the account it logs in with.

| Key | Rule |
|---|---|
| `host`, `database` | Required |
| `port`, `instance` | Optional, never both. With neither, the port is 2383 |
| `user` | One value, `DOMAIN\user` or `user@domain`. There is no `domain` key |
| `password` | Must be `{env: NAME}` |
| `chunk_connections` | How many chunks are read at once. Default 4 |
| `time_limit_minutes` | The time limit for one statement. Default 30, minimum 1, no off value |
| `response_encoding` | What scoot asks a statement's reply to come as: `binary` or `text`. Default `text`. A plain value, not `{env: NAME}` |

An SSAS source reads a DAX or MDX statement from SQL Server Analysis Services, Tabular or Multidimensional, over the native TCP binding with NTLM login. Every strategy works, chunked or not. Tested in part: [what is tested](what-is-tested.md#an-ssas-source).

```yaml
# sources/sales_cube.yaml
type: ssas
host: {env: SSAS_HOST}
instance: FINANCE            # or port: 2383; neither means 2383
database: Sales
user: {env: SSAS_USER}       # DOMAIN\user or user@domain
password: {env: SSAS_PASSWORD}
chunk_connections: 4         # optional, default 4
time_limit_minutes: 30       # optional, default 30
response_encoding: text      # optional; binary or text, default text
```

## The response encoding

- `response_encoding` says what scoot asks a statement's reply to come as: `binary` for binary XML, `text` for text XML. It is optional, and `text` when it is left out.
- It is a plain value and does not take `{env: NAME}`. `validate` refuses any value but `binary` or `text`, and refuses the key on a source of another type as an unknown key.
- It sets what is asked, not what is read. Scoot reads each reply as what the server sent: a server with binary XML switched off answers in text, and is read all the same.
- It is not a setting for compression. A reply in text is compressed too, and compression has no key.
- Every statement of a pipeline on the source asks for what the key says, each chunk's statement among them, and so does the statement `doctor` sends.
- Two statements ask for text whatever the key says: `plan`'s read of a statement's columns, and a values statement.
- With `binary`, a pipeline fails with `extract_failed`, before a row is read, when it overrides a column with no declared type, an MDX measure, to `nvarchar(n)` or to another type that reads each cell as the server printed it ([the types of an SSAS source](ssas-types.md)). Binary XML does not carry that text. The error names the column and its override:
  - "column Amount declares no type and its column override, nvarchar(30), reads each cell as the server printed it, which binary XML does not carry: set `response_encoding: text` on the source to read it as text"
- What an operator meets with `binary`: [operating an SSAS source](operating-an-ssas-source.md).

## The account

Use a read-only account that is not an SSAS administrator. The minimum grant is, on **Tabular**, a role with model permission `read` on the database; on **Multidimensional**, a role with database `Read` and `Read` on each cube queried. A plain read role on Multidimensional cannot run `DRILLTHROUGH` (`0xC118002A`) or query a dimension as a cube (`FROM [$Dimension]`, `0xC10A0004`). A login that succeeds says nothing about the database: an account with no role anywhere logs in and every statement fails with `0xC1180001`, the code the server also gives for a database that does not exist. `scoot doctor` runs a statement to find out.

**The read-only guard is no substitute for a read-only account.** `validate` refuses a statement that changes something, or a batch of more than one, reading the text as written. That catches a mistake, not an attacker or a clever statement. With a read-only account the server itself refused every lasting change tried; with an administrator account the guard is the only protection.
