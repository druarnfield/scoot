# The code-page Oracle

An Oracle Free 26ai on the dev machine whose pluggable database has a character set that is not UTF-8. It exists for the cases where Oracle text is stored in a Windows code page. It is opt-in: `make databases` does not start it and CI never runs it.

- **Service**: `oracle-codepage` in `compose.yaml`, under the compose profile `oracle-codepage`, in the same compose project (`scoot-test`) as the other test databases.
- **Image**: Oracle's full Free image, `container-registry.oracle.com/database/free`, pinned by digest; it reports release 23.26.4. The Lite image cannot change its character set.
- **Character set**: `WE8MSWIN1252` in the pluggable database `FREEPDB1`, which is where the tests work. The container database around it stays `AL32UTF8`, and the national character set is `AL16UTF16`.
- **Listens on**: `127.0.0.1:11522` (`SCOOT_TEST_ORACLE_CODEPAGE_PORT`), service name `FREEPDB1`.
- **Data**: the volume `scoot-test_oracle-codepage-data`.

The `oracle` service (`gvenzl/oracle-xe`) cannot do this job: its database is built into the image as `AL32UTF8`. This one is release 23, not 21, so `o.Version()` answers 23 here and the cells that need 23ai run.

## Credentials

User `system`, with the same throwaway password as the other compose databases (`SCOOT_TEST_DB_PASSWORD` in the Makefile). It guards nothing: the database holds only what the tests create.

## Starting and stopping

```
make database-codepage        # start it and wait until it answers
make database-codepage-stop   # stop it and keep its container and data
make database-codepage-down   # remove its container and delete its data: the owner's yes first
```

The container and the volume (about 5 GB) stay after a stop, and after the container exits by itself, on purpose: the next start then takes seconds and not two minutes. `make database-codepage-down` removes both, and no other service's. On the shared set it deletes the volume, so ask the owner first; on a set of your own (`DATABASE_SET`) it is how you clean up.

The first start on an empty volume converts the pluggable database to the character set and takes about two minutes. Compose can report the container healthy a little before that finishes: if a login is refused just after a first start, wait for `DATABASE IS READY TO USE!` in `docker logs scoot-test-oracle-codepage-1`. Stop it when your task is done: it holds about 2.5 GB of memory while it runs.

## Running tests against it

```
make test-one-codepage RUN='^TestName$' PKG=./internal/<package>
```

This is `make test-one` with the Oracle tests reading this database in place of the `oracle` service: it sets the port and the service name. Do not pass `SCOOT_TEST_ORACLE_PORT=11522` to `make` yourself: `make` also gives that variable to compose, which would move the `oracle` service onto this one's port.

## Changing the character set

The character set is read once, on the first start with an empty volume. To get another, the volume has to be deleted (`make database-codepage-down`) and the service started again with `SCOOT_TEST_ORACLE_CODEPAGE_CHARSET` set. Ask the owner first: deleting the volume is theirs to approve.

## Why not Oracle's XE 21c image

`container-registry.oracle.com/database/express:21.3.0-xe` would match the `oracle` service's release, and was tried on 20 December 2026. It carries a database already built as `AL32UTF8`, and it runs as the user `oracle` while its own scripts call `su`, so it neither started that database on a volume nor created another. Run as root on an empty volume it created a `WE8MSWIN1252` database and then failed its own set-up. Do not go back to it without a reason.

## Never

- Add this service, or any Oracle 19c, to a CI workflow.
- Delete the volume without asking the owner. `make databases-down` leaves this service and its volume alone.
- Touch a container or volume outside the `scoot-test` compose project. The dev machine runs other databases that are not scoot's.
- Push the image anywhere, or pull an Oracle image that needs a sign-in. The owner does those.

## There is no 19c

Production is 19c, but no test 19c exists, by decision. Oracle publishes no free 19c. Its registry's 19c image is, without a paid licence, a 30-day trial on one computer (the Oracle Trial License Agreement, read by the owner on 20 December 2026). XE 21c and Oracle Free are under the Oracle Free Use Terms, so XE 21c, the `oracle` service, is the closest release the tests can keep. Do not pull a 19c image.
