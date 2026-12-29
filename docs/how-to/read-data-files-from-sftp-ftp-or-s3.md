# Read data files from SFTP, FTP or S3

For the author whose data files are on someone else's server: a source for an SFTP server, an FTP server or an S3 store, checked with `scoot doctor` before a pipeline reads from it.

You'll need:

- A scoot project whose [environment](../reference/project-file.md) connects to your SQL Server.
- The server's address, a login for it, and the folder the files are under.
- For SFTP, the server's host key, from whoever runs the server.
- For S3, the bucket's name, its region and an access key.

The commands here are written as the binary takes them, `scoot run`. [Install scoot](install-scoot.md) has how to get scoot, what a project needs before its first command, and how to give the image these commands.

The files here are Adventure Works' sales orders, one CSV file for each order date, in a folder `sales-orders` under the source's root.

One limit before you start. **Amazon's S3 itself is untested:** every test that reads a file from an `s3` source runs against an S3-compatible store in a container. [Or write an S3 source](#or-write-an-s3-source) says what that means for you.

## Write an SFTP source

```yaml
# sources/supplier_sftp.yaml
type: sftp
host: {env: SUPPLIER_SFTP_HOST}
user: {env: SUPPLIER_SFTP_USER}
password: {env: SUPPLIER_SFTP_PASSWORD}
root: /outgoing/adventure-works
host_key: ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIMadeUpForTheGuideAndNoServersKeyAtAll00000
```

`host_key` is the server's public key, as `ssh-keyscan` and a `known_hosts` file write it without the host: its type, then the key. It isn't a secret, so it's written in the file. To log in with a private key and not a password, give `private_key` as a reference to a variable that holds the key's text: [An sftp source](../reference/sftp-source.md).

## Or write an FTP source

```yaml
# sources/supplier_ftp.yaml
type: ftp
host: {env: SUPPLIER_FTP_HOST}
user: {env: SUPPLIER_FTP_USER}
password: {env: SUPPLIER_FTP_PASSWORD}
root: /outgoing/adventure-works
```

With nothing more said, scoot asks the server for TLS and fails if it has none, so the password and the files are encrypted. A server whose certificate comes from a CA of your own needs `certificate`, and one with no TLS at all needs `encrypt: disable`: [An ftp source](../reference/ftp-source.md).

## Or write an S3 source

```yaml
# sources/supplier_store.yaml
type: s3
bucket: adventure-works-exports
root: exports
region: us-east-1
endpoint: {env: SUPPLIER_STORE_ENDPOINT}
path_style: true
access_key_id: {env: SUPPLIER_STORE_KEY_ID}
secret_access_key: {env: SUPPLIER_STORE_SECRET}
```

This is the form that is tested: a store of your own that speaks S3's protocol, named by its URL in `endpoint`, with the bucket in the URL's path. The keys in this file are the only credential scoot uses. It reads no AWS profile and no `AWS_` variable.

For Amazon's S3, leave out `endpoint` and `path_style`. That form has never read a file, so prove yours with `scoot doctor` and a preview, as below, before you rely on it: [what is tested of file sources](../reference/what-is-tested.md#what-is-tested-of-file-sources).

## Check that the source connects

```sh
scoot doctor
```

`doctor` connects to each source, logs in and lists its root. It fetches no file and writes nothing. You're looking for a line that starts `ok` for your source:

```text
ok       source_connects supplier_ftp: connected, logged in and listed the root; the server does not offer MLSD
ok       source_connects supplier_sftp: connected, logged in and listed the root
ok       source_connects supplier_store: reached the store with the access key and listed the root
```

A line that starts `FAILED` names the step that failed. [If doctor fails](#if-doctor-fails) has the ones you're most likely to meet.

## Point a pipeline at the source

A pipeline reads data files the same way wherever they are, so only its `source` says which server:

```yaml
# pipelines/sales/sales_orders.yaml
source: supplier_sftp
files: sales-orders/sales-orders-*.csv
format: csv
target: staging.sales_orders
strategy: append
columns:
  sales_order_id: int
  order_date: date
  due_date: date
  ship_date: date
  status: tinyint
  online_order_flag: bit
  sales_order_number: nvarchar(25)
  customer_id: int
  territory_id: int
  sub_total: "decimal(19,4)"
  tax_amt: "decimal(19,4)"
  freight: "decimal(19,4)"
  total_due: "decimal(19,4)"
  modified_date: datetime2(3)
  source_file: {from: file_name}
```

`files` is written from the source's root, with `/` between folders. [Load a folder of CSV files, each once](load-a-folder-of-csv-files-each-once.md) goes through this pipeline line by line.

## Preview it, then run it

```sh
scoot preview sales_orders
scoot run --select sales_orders
```

`preview` fetches the newest matching file and shows what a run would read from it. The run fetches every file it's about to read before it reads any, and says so:

```text
sales_orders fetched 3 files, 14,659 bytes in 0.1 s
```

The copies go to a folder under `SCOOT_TEMP_DIR` and are deleted when the read ends, so that disk needs room for one run's files. A second run fetches nothing: the files are on the list of loaded files, and the listing says they haven't changed.

## If doctor fails

- **`could not check the host key`** (SFTP). The message shows the key the server presented. Compare it with what the server's owner gave you before you write it into `host_key`, because a machine standing in for the server looks the same from here.
- **`could not log in`.** The server refused the user or the password, and an FTP server's own reply is quoted. Check the two variables.
- **`could not sign in with the access key`** (S3). The store refused the key's id or its secret.
- **`could not encrypt the connection`** (FTP). The server has no TLS. Ask for it, or declare `encrypt: disable` and accept that the password crosses the network in the clear.
- **`could not list the root`.** The login worked and the folder didn't. On FTP this is also what a firewall that blocks the server's passive ports looks like.

[Operating file sources](../reference/operating-file-sources.md) has every step `doctor` names and what a fetch does when a connection is lost.

## If your server isn't quite like this

- **It listens on another port.** Add `port` to an `sftp` or `ftp` source. A store's port is part of its `endpoint`.
- **An FTP server without `MLSD`** loads files all the same, and `doctor` tells you which yours is. [`settled_for`](../reference/file-patterns.md#a-file-still-being-written) needs it. Without it a file's time is to the minute at best, so a file written again within the minute at the same size isn't noticed: [Operating file sources](../reference/operating-file-sources.md).
- **The files are Parquet files or workbooks.** Change the pipeline and not the source: [A pipeline that reads data files](../reference/data-files.md).
