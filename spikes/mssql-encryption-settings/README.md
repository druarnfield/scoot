# Prototype: go-mssqldb's untested encryption settings

Throwaway, for the ticket [Run go-mssqldb's untested encryption settings on the compose SQL Servers and a 2022](https://github.com/druarnfield/scoot/issues/203). Never merged. The findings and the answer are on the ticket; this is the code and its output.

Run on 22 December 2026 with go-mssqldb v1.12.0, unpatched, and Go 1.27.5. Correctness only: nothing here is a timing.

## What is here

- `main.go`: the probe. Each case prints the settings sent (the driver's spelling), whether it connected, `sys.dm_exec_connections.encrypt_option`, the TLS version agreed, and the exact error text and type chain when refused. Settings are given to the driver as a value (`msdsn.Config`), not a URL. `go build -o probe . && ./probe -target NAME=HOST:PORT -groups modes,strict,tlsmin,certs,work [-ca certs/ca.pem]`; `sslcertfile` is run alone, in a process started with `SSL_CERT_FILE`.
- `server.sh`: starts one short-lived SQL Server by `docker run` with Force Encryption or with a certificate that has names, signed by a CA it makes. Compose is not touched. The owner agreed to each start; ask again before reusing it.
- The encoder loads were run with the harness of `spikes/go-bulk-write` on branch `prototype/encoder-type-round-trip` at `a42dc86`, unchanged: `./bulkwrite -path enc -shape fact|text -rows 300000 -conns 4 -packet 16383 -slicing scan -encrypt true|disable|optional`.

## Output

| File | Server | Groups |
|---|---|---|
| `out-shipped-modes.txt` | compose 2019 (15.0.4520.7) and 2017 (14.0.3580.5), as shipped | modes, strict, tlsmin |
| `out-shipped-certs-work.txt` | the same | certs, work |
| `out-encoder-2019.jsonl` | compose 2019 | encoder loads |
| `out-2019-force.txt`, `out-encoder-2019-force.txt` | 2019 with `forceencryption = 1`, its own self-signed certificate | modes, work, encoder loads |
| `out-2019-cert.txt`, `out-2019-cert-sslcertfile.txt` | 2019 with a CA-signed certificate naming `localhost` and `127.0.0.1` | modes, certs, SSL_CERT_FILE |
| `out-2017-cert.txt`, `out-2017-cert-sslcertfile.txt` | 2017 with the same certificate | the same; line for line as 2019's |
| `out-2022-cert.txt`, `out-2022-cert-server-log.txt` | 2022 (16.0.4335.5, `2022-latest` at digest `aa8b3d8c…`) with the same certificate | modes, strict, tlsmin, work; the server's log line for the strict refusals |

Not run: `strict` connecting. SQL Server 2022 on Linux refuses it (error 17821 in its log). The 2025 image crashed at startup on this machine before listening, with no configuration of ours, and the owner dropped it.
