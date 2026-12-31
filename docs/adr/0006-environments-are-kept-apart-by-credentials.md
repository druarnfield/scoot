# Environments are kept apart by credentials

Scoot reads every credential from environment variables, which project files refer to by name (`password: {env: SCOOT_PROD_PASSWORD}`); a password can only be given that way. A run picks one environment by `--environment`, else `SCOOT_ENVIRONMENT`, else the project's `default_environment`. Nothing in scoot stops a developer naming `prod`. What stops a dev invocation writing to production is that the production variables are set only where Airflow runs the container, so a developer's run on the server fails before connecting, naming the unset variable.

Three alternatives were turned down. A write guard in the project (an `allow_writes` flag, a confirmation prompt, a hostname check) is configuration the same developer can change, and it adds a step to every legitimate production run. Requiring `--environment` on every command is safe but makes every interactive command longer. Mounted secret files would keep credentials out of `docker inspect`, but anyone who can run `docker inspect` already has root on the host, and Airflow can supply secrets to a container only through templated environment variables.

## Consequences

- Who can write to production is decided by who can read the production variables: Airflow's Connections and whatever holds the env file on the server. That is outside scoot and has to be managed there.
- A developer who has the production variables can write to production with `--environment prod`. Scoot does not notice.
- A pipeline with a three-part target writes to a database of that name on whichever instance the environment names. Dev and prod are kept apart for it only when they are separate instances.
- Passwords never appear in logs, `plan` output, error messages or the state schema; scoot scrubs them from errors relayed by the drivers and the servers ("by the extensions" until each extension goes; ADR 0018). Host, port, user, database and service name may be printed.

## Amendment: a developer's env file

*Added 30 December 2026.*

Setting every variable by hand in each shell is tedious on a developer's machine, where the binary is run directly and Docker's `--env-file` is not there to help. So scoot reads an env file: `scoot.env` in the project directory when one is there, or the file `--env-file` names. It holds `NAME=value` lines as Docker's `--env-file` takes them, so one file serves the image and the binary. Project files are unchanged and still refer to variables by name.

Mounted secret files were turned down above because Airflow can give a container its secrets only as variables. That reason is Airflow's and does not reach a developer's machine. Nothing changes where Airflow runs scoot: a variable set in the shell wins over the file, so no file can replace what Airflow sets, and a deployed project has no `scoot.env` because the file is never committed.

Scoot does not look at what the file holds. A developer who puts the production password in it can write to production, as one who exports it in a shell can today. The file changes how a variable gets set, not who is able to set it. A switch that refused the file for some environments was turned down for the reason the write guard was: it is configuration the same developer can change.

The file is never read silently. A command that reads it says so in one INFO line, naming the file and how many variables it took from it. `validate` reads no variables and so does not read it.

## Amendment: a variable set to nothing, and the log's level

*Added 31 December 2026, decided with the owner (#507).*

Two sentences of the amendment above say more than scoot does.

- **"No file can replace what Airflow sets" is true only of a variable set to a value.** One set to nothing counts as unset, so it takes the file's value. The image reads a `scoot.env` in the mounted project, so a Connection with an empty field would there take the file's host, user or password, where without the file the run stops and names the variable. That a deployed project has no `scoot.env` is a custom that nothing enforces. The image goes on reading the file, and the page on Airflow says to mount none.
- **"The file is never read silently" holds at `info`.** The line is an INFO line, so `--log-level warn` or `error` hides it, as it does every other.
