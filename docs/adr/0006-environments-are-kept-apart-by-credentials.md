# Environments are kept apart by credentials

Scoot reads every credential from environment variables, which project files refer to by name (`password: {env: SCOOT_PROD_PASSWORD}`); a password can only be given that way. A run picks one environment by `--environment`, else `SCOOT_ENVIRONMENT`, else the project's `default_environment`. Nothing in scoot stops a developer naming `prod`. What stops a dev invocation writing to production is that the production variables are set only where Airflow runs the container, so a developer's run on the server fails before connecting, naming the unset variable.

Three alternatives were turned down. A write guard in the project (an `allow_writes` flag, a confirmation prompt, a hostname check) is configuration the same developer can change, and it adds a step to every legitimate production run. Requiring `--environment` on every command is safe but makes every interactive command longer. Mounted secret files would keep credentials out of `docker inspect`, but anyone who can run `docker inspect` already has root on the host, and Airflow can supply secrets to a container only through templated environment variables.

## Consequences

- Who can write to production is decided by who can read the production variables: Airflow's Connections and whatever holds the env file on the server. That is outside scoot and has to be managed there.
- A developer who has the production variables can write to production with `--environment prod`. Scoot does not notice.
- A pipeline with a three-part target writes to a database of that name on whichever instance the environment names. Dev and prod are kept apart for it only when they are separate instances.
- Passwords never appear in logs, `plan` output, error messages or the state schema; scoot scrubs them from errors relayed by the drivers and the servers ("by the extensions" until each extension goes; ADR 0018). Host, port, user, database and service name may be printed.
