# A connection probe for choosing the go-ora pin

A throwaway prototype for ticket #177 (map #152): which go-ora does scoot pin, v2 or v3, when production is a 19c neither has been run against?

**The owner's choice, 20 December 2026: v3 at master commit `827975e`.** The probe was not run against a 19c.

## What it is

`v2/` and `v3/` are the same program on each major version of go-ora; `probe/` is what they share. Each opens two connections one after the other, as a pool would, and on each reads the server's release, the session's network banners, the server's clock offset and time zones, the container id, the instance count and 2,000 generated rows from `DUAL`. It only reads, and prints no host, service or user name. A view the account cannot read is reported as "not readable" and is not a failure.

`go.mod` pins both drivers at master commit `827975e`. `go.released.mod` pins v2.9.0 and v3.0.1; build with `-modfile=go.released.mod`.

```sh
export PROBE_ORACLE_HOST=... PROBE_ORACLE_PORT=1521 PROBE_ORACLE_SERVICE=... PROBE_ORACLE_USER=...
read -rs PROBE_ORACLE_PASSWORD && export PROBE_ORACLE_PASSWORD
go run ./v3 FAST\ LOGIN=FALSE
go run ./v2
```

URL options are `key=value` arguments. A banner line naming an algorithm (`AES256 Encryption service adapter`) means native encryption is on for the session.

## What was run

Against a throwaway `gvenzl/oracle-xe:21-slim-faststart` container (21.3, a pluggable database, one instance), with `sqlnet.ora` set four ways. Reports are in `out/`. Not a 19c, not a cluster, no listener redirect.

| Server setting | v2 at `827975e` | v3 at `827975e` | v2.9.0 | v3.0.1 |
|---|---|---|---|---|
| Default (encryption and checksumming accepted, so off) | connects | connects | connects | connects |
| `ENCRYPTION_SERVER` and `CRYPTO_CHECKSUM_SERVER` `requested` | connects, AES256 and SHA1 | connects, AES256 and SHA1 | connects, AES256 and SHA1 | `EOF` |
| Both `required` | connects, AES256 and SHA1 | connects, AES256 and SHA1 | connects, AES256 and SHA1 | `EOF` |
| Both `required`, types `AES256` and `SHA256` | connects, AES256 and SHA256 | connects, AES256 and SHA256 | connects, AES256 and SHA256 | `EOF` |
| The same with `SQLNET.ALLOW_WEAK_CRYPTO_CLIENTS=FALSE` | `ora-12269` | connects, AES256 and SHA256 | `ora-12269` | `EOF` |

- Released v3.0.1 fails with a bare `EOF` whenever native encryption is negotiated. That is the failure of sijms/go-ora issue 795, whose reporter's 19c had AES256 and SHA256 on. v3 at the pinned commit does not have it.
- v2, at the pin and at v2.9.0, cannot connect to a server that refuses weak crypto clients (issue 729). v3 at the pin can.

## To check on a 19c

That v3 at the pin connects, with `FAST LOGIN=FALSE`; what the banners say of native encryption; whether it is a cluster. The owner runs it; an agent never holds the password.
