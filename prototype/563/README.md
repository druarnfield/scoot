# The run of #563

A prototype, never merged: `scoot.exe` whose SSAS source takes
`authentication: windows`, a project that reads both SSAS instances of the
test VM and loads the dev target SQL Server, and a script that runs it case
by case on the domain's client.

The kit is the artifact `scoot-563` of this branch's `SSAS` workflow:
`scoot.exe`, `project/` and `run.ps1`.

## What the prototype does

- `authentication: windows` on an SSAS source logs in as the account scoot
  runs as, through SSPI (package Negotiate), with `user` and `password`
  refused beside it, as on a SQL Server source. The Linux binary refuses at
  connect.
- It asks Windows for the target name `MSOLAPSvc.3/<host as written>`, with
  `:<instance>` when the source names an instance. A source that gives a
  named instance by its port asks for the default instance's name.
- `doctor` says `Windows authentication as <account>, by <package>`.
- Five environment variables are switches of the trace: `SCOOT_SSPI_LOG`,
  `SCOOT_SSPI_TARGET`, `SCOOT_SSPI_CHUNK`, `SCOOT_SSPI_PADDING` and
  `SCOOT_SSPI_TAMPER` (`internal/ssas/windowsauth.go`).

## The owner's steps

Every start, every `domain.sh` step and the remote desktop are the owner's.
No password goes on a command line or in a file on the client.

1. **Start** the domain controller, wait three minutes, then the client, the
   SSAS VM and the dev `target` (`docs/agents/ssas-vm.md`,
   `docs/agents/dev-servers.md`). The two networks must be joined
   (`infra/ssas-domain/README.md`, "Reaching the dev servers").
2. **Have at hand** the target's private address
   (`terraform output -json private_ips` in `infra/dev-servers`) and its
   login and password (`~/dev-servers/connection.env`). The database
   `scoot_563` is made on the target beforehand, from the dev machine.
3. **Open the remote desktop** on the client as `SCOOTAD\scootreader`
   (`./domain.sh rdp` in `infra/ssas-domain` prints how).
4. **Copy the kit** into `C:\scoot\run\scoot-563` through the session (copy
   and paste the zip, then extract it).
5. In **Windows PowerShell** on the client:

   ```
   cd C:\scoot\run\scoot-563
   powershell -ExecutionPolicy Bypass -File .\run.ps1 -Phase registered
   ```

   It asks for the target's address, login and password, and takes about
   five minutes.
6. On the dev machine, in `infra/ssas-domain`: `./domain.sh spns remove`.
   On the client: `powershell -ExecutionPolicy Bypass -File .\run.ps1 -Phase removed`.
7. On the dev machine: `./domain.sh spns add`. On the client:
   `powershell -ExecutionPolicy Bypass -File .\run.ps1 -Phase restored`.
8. **Copy the three `out-*.zip` files** from `C:\scoot\run\scoot-563` back
   through the session to the dev machine, outside the repository. They name
   the servers and hold no password and no token.

## The cases

The `load` phase is the runs alone: it checks that the target takes the login
first, and asks for the password again until it does.

| Phase | Case | What it is |
|---|---|---|
| registered | witness | `Invoke-ASCmd` with integrated security, both instances, then `klist` |
| | 01 | `doctor`, the server by its short name |
| | 02 | `run`, all three pipelines |
| | 03 | `doctor`, the server by its full name |
| | 04 | `doctor`, no target name |
| | 05 | `doctor`, a target name no account has |
| | 06 | `doctor`, a target name another machine has |
| | 07, 08 | `doctor`, then `run` of one pipeline, the server by its address |
| | 09, 10 | `doctor` with the first received frame spoiled: one bit, the halves swapped |
| | 11 | `doctor` with frames of 2888 bytes |
| removed | witness, 21, 22, 23 | the witness, `doctor`, `run`, `doctor` by the full name, with no SPN |
| restored | witness, 31 | the witness and `doctor`, with the SPNs back |
| load | 41, 42 | `run`, all three pipelines, twice |
| | 43 | `run` of one pipeline with frames of 2888 bytes |
| | 44, 45 | `run` with no target name, and of one pipeline by the server's address |
| | 46 | `doctor` |

The tickets are purged before every case, and listed after it.
