# Log in to SQL Server with Windows authentication

For the operator who runs scoot on Windows and wants no SQL Server password in a variable: how to have scoot log in as the Windows account it runs as, on the environment, on a SQL Server source, or on both.

You'll need:

- The Windows binary, `scoot.exe`. The Linux binary and the image can't log in this way, and say so when they connect.
- The Windows account scoot will run as: your own, or the one a scheduled task or a service is set to run as.
- A login on each SQL Server for that account, which the server's administrator makes.

The commands here are written as the binary takes them, `scoot run`. [Install scoot](install-scoot.md) has how to get the binary and what a project needs before its first command.

If you run scoot on Linux and have a Windows account with its password, go to [Use a Windows account from Linux](#use-a-windows-account-from-linux): that needs neither `scoot.exe` nor the key described here.

Scoot logs in this way only where a file asks for it by name. It doesn't try the account when a password fails, and it doesn't try a password when the account is refused, so you always know which login a run used.

## The project

The examples use this project, which reads `Sales.SalesTerritory` from Microsoft's Adventure Works database. Both connections log in with a SQL login to begin with.

```yaml
# scoot_project.yaml
name: adventure_works
engine: 0.3.2
default_environment: prod
environments:
  prod:
    host: {env: WAREHOUSE_HOST}
    database: landing_zone
    user: {env: WAREHOUSE_USER}
    password: {env: WAREHOUSE_PASSWORD}
```

```yaml
# sources/aw_sqlserver.yaml
type: sqlserver
host: {env: AW_SQLSERVER_HOST}
database: AdventureWorks2022
user: {env: AW_SQLSERVER_USER}
password: {env: AW_SQLSERVER_PASSWORD}
```

```yaml
# pipelines/sales/sales_territory.yaml
source: aw_sqlserver
table: Sales.SalesTerritory
target: sales.sales_territory
strategy: full
```

## Give the account a login

Ask the server's administrator for a login for the account, with the rights the SQL login had. On the server that is one statement, and then the same grants as before:

```sql
CREATE LOGIN [CORP\svc_scoot] FROM WINDOWS;
```

A Windows group the account belongs to works as well: SQL Server then knows the account through the group.

## Ask for it in the files

In the environment, take out `user` and `password` and say how to log in instead:

```yaml
# part of an environment
host: {env: WAREHOUSE_HOST}
database: landing_zone
authentication: windows
```

Do the same in the source's file, if that server is to take the account too:

```yaml
# part of a source file
host: {env: AW_SQLSERVER_HOST}
database: AdventureWorks2022
authentication: windows
```

Then check the files. `validate` connects to nothing, so it works on any machine, Linux included:

```
scoot validate
```

It refuses a `user` or a `password` left beside `authentication: windows`, since neither would be used.

Each connection chooses for itself. An environment under Windows authentication can read a source that still has a password, and the other way round.

## Check that scoot logs in as the account

1. Run `scoot doctor` as the account that will run scoot. For a scheduled task, that means a console opened as that account, not as you.

   ```
   scoot doctor
   ```

2. Find the lines of `environment_connects` and `source_connects`. Each names the account, and the name comes from the server after the login, so it is the login the server took:

   ```
   ok       environment_connects prod: connected to warehouse.example.internal:1433 with Windows authentication as CORP\svc_scoot, database landing_zone
   ok       source_connects aw_sqlserver: connected and answered a query; Windows authentication as CORP\svc_scoot
   ```

3. Run the pipeline:

   ```
   scoot run
   ```

`WAREHOUSE_USER`, `WAREHOUSE_PASSWORD` and the source's two are no longer read. Take them out of wherever you set them.

## When the login fails

The message names the account Windows reports for scoot's process. Check that first: it's often not the account you meant, because a scheduled task or a service runs as its own.

```
FAILED   environment_connects prod: the SQL Server at warehouse.example.internal:1433 refused the login of the Windows account CORP\svc_scoot: Login failed for user 'CORP\svc_scoot'. (SQL Server error 18456, state 1)
```

| The message says | Do this |
|---|---|
| `refused the login of the Windows account`, with the account you meant | The account has no login on that server. Ask the administrator, who can read the reason in the server's error log |
| `refused the login of the Windows account`, with another account | Run scoot as the account you meant, or give this one a login |
| `could not connect to the SQL Server at … as the Windows account`, with `Cannot open database` | The server took the login. The database isn't there, or the account may not open it: check `database`, then ask the administrator for a user in it for the account |
| `refused the login of the Windows account`, with `untrusted domain` | The server couldn't check the account, most likely because it doesn't know the account's domain. That is for the two domains' administrators: scoot offers no key for it |
| `could not connect to the SQL Server at … as the Windows account`, with `InitializeSecurityContext failed` or `AcquireCredentialsHandle failed` | Windows itself couldn't make the login, so the server refused nothing. The number at the end is Windows' own code for the reason, in hexadecimal: look it up, or give it to whoever runs the account's domain |
| `Windows authentication needs the Windows binary, scoot.exe` | This is the Linux binary or the image. Run `scoot.exe`, or give that connection a `user` and a `password` |

A run that can't log in to the environment ends with `environment_unreachable` and the same message, so you can read it from a failed run's log as well.

## Keep a password on another machine

A project that runs under Windows authentication on its server may still be run from a laptop, or from the image, with a SQL login. Give `authentication` a variable, and keep `user` and `password` in the file:

```yaml
# part of an environment
host: {env: WAREHOUSE_HOST}
database: landing_zone
authentication: {env: WAREHOUSE_AUTHENTICATION}
user: {env: WAREHOUSE_USER}
password: {env: WAREHOUSE_PASSWORD}
```

Set `WAREHOUSE_AUTHENTICATION` to `windows` on the server and to `password` elsewhere. The user's and the password's variables are read only where it says `password`. The variable has no default: unset, scoot stops with `missing_env_var` and names it.

## Use a Windows account from Linux

Some servers take Windows accounts alone. For one of those, give the Linux binary or the image the account and its password, as you would a SQL login, and it logs in as that account. Nobody has tried it from a Linux machine yet, nor with a real domain account, so try it with `scoot doctor` before you plan on it: [What is tested](../reference/what-is-tested.md#a-windows-account-given-with-its-password) says what was tried.

1. Have the server's administrator [give the account a login](#give-the-account-a-login).
2. Keep `user` and `password` in the file, as [the project](#the-project) above has them, and leave `authentication` out.
3. Give the user as `DOMAIN\name`. The backslash is what makes it a Windows account, so quote it in a shell, which would otherwise drop it:

   ```sh
   export WAREHOUSE_USER='CORP\svc_scoot'
   ```

   In a `scoot.env`, or a file for `docker run --env-file`, write it with no quotes: there they'd be part of the name.

4. Run `scoot doctor`. The environment's line names the account:

   ```
   ok       environment_connects prod: connected to warehouse.example.internal:1433 as CORP\svc_scoot, database landing_zone
   ```

A SQL Server source takes a Windows account the same way. Its line in `doctor` says `connected and answered a query`, and names no account.

This login is NTLM. A domain with NTLM switched off refuses it, and scoot has no other way to log in as a Windows account from Linux, so ask the domain's administrator whether yours has.

If the login fails, find the server's words:

| The message says | Do this |
|---|---|
| `The login is from an untrusted domain and cannot be used with Integrated authentication` | The server couldn't check the account, and its domain may have nothing to do with it: the server says the same of a wrong password. Check the password first, then the domain's name, then whether the domain has NTLM switched off. Don't repeat it often, since each run is another bad login, and a domain may lock the account |
| `Login failed for user`, with the account's name | The account has no login on that server. Ask the administrator, who can read the reason in the server's error log |
| `Login failed for user`, with a name that has no backslash | The shell dropped the backslash, so the server was asked for a SQL login. Quote the user |

## What scoot doesn't do

- Under `authentication: windows` it logs in as the account it runs as, and no other. To log in as another Windows account, take the key out and give that account as `user`, with its password, as [from Linux](#use-a-windows-account-from-linux). `scoot.exe` does that too.
- It has no key for the server's SPN.
- It offers no Kerberos from Linux.
- An SSAS source is separate: it has a `user` and a `password` of its own ([An SSAS source](../reference/ssas-source.md)).

One thing changes in how environments are kept apart. With passwords, a machine that lacks `prod`'s variables can't write to `prod`; under Windows authentication there's no such variable, so what protects `prod` is what the account may do on that server. Give the account that runs your development work no rights there.

## Related

- [The project file](../reference/project-file.md#how-scoot-logs-in): the key, its values and what `validate` refuses.
- [A SQL Server source](../reference/sqlserver-source.md): the same key on a source.
- [The environment's connections](../reference/environment-connections.md): what scoot sets on each connection.
- [What is tested](../reference/what-is-tested.md#windows-authentication): which accounts and servers this was tested with.
