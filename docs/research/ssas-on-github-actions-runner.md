# Can a GitHub Actions Windows runner host SSAS Tabular for a login-and-query test?

Research for issue #97 (map #96). Read on 2026-12-19. Nothing here was run on a runner. Each finding is marked **Source** (a named document says so), **Prior art** (another public repo's workflow and its own written record, which I read but did not re-run) or **Inference** (my reading, not checked).

## Answer

**Yes, it looks practical.** A public repository already does this. `DbDataSync/DbDataKit` installs SQL Server 2022 Developer edition with only Analysis Services in Tabular mode on `windows-2022`, using Chocolatey, in one job. It deploys a TMSL model that carries its own data and runs DAX against it. Its record says the install takes about 2.5 to 3.5 minutes and the whole job about 6 minutes. Its client is ADOMD.NET with the runner's own Windows identity, not a Go program and not explicit NTLM. So the NTLM login from a Go process is the one part with no prior art. The plan below covers it: create a local account in the job with a known password, make it an Analysis Services administrator, and connect to `localhost:2383`.

## The install

| Question | Finding | Status |
| --- | --- | --- |
| Runner | `windows-2022` and `windows-2025` are current labels. A public repo gets 4 CPU, 16 GB RAM and 14 GB SSD; a private repo gets 2 CPU, 8 GB and 14 GB. Windows VMs run as administrator with UAC disabled. A job may run up to 6 hours. scoot is public. | Source: GitHub "GitHub-hosted runners" reference; "Actions limits" |
| Is SSAS already on the image? | No. The Windows 2025 image readme lists the SqlServer PowerShell module 22.4.5.1, SQL OLE DB drivers, LocalDB and the Visual Studio Analysis Services *projects* component, but no SQL Server engine and no Analysis Services service. Prior art found the same on `windows-2022`. | Source: `actions/runner-images` `Windows2025-Readme.md` (image 20261213.363.1); Prior art: DbDataKit `docs/semantic/ssas.md` |
| Unattended setup | `Setup.exe /q /IAcceptSQLServerLicenseTerms /ACTION=install /FEATURES=AS /ASSERVERMODE=TABULAR /INSTANCENAME=... /ASSVCACCOUNT=... /ASSYSADMINACCOUNTS=...`. `ASSERVERMODE` is case-sensitive and defaults to `TABULAR`. `INSTANCENAME` must be under 17 characters. `/ASSYSADMINACCOUNTS` is required. `/ASCOLLATION` defaults to `Latin1_General_CI_AS`. `/SUPPRESSPRIVACYSTATEMENTNOTICE` is also required with `/Q`. | Source: "Install SQL Server Analysis Services" (command-line section); "Install SQL Server from the command prompt" |
| Getting the media | The Chocolatey package `sql-server-2022` (16.0.1000.20260902, updated 2026-09-02) downloads `SQLServer2022-x64-ENU-Dev.iso` from download.microsoft.com, checks it against a SHA256, mounts it and runs `setup.exe /IAcceptSqlServerLicenseTerms /Q` with a bundled `ConfigurationFile.ini` (which defaults to `FEATURES=SQLENGINE`). Any other `--params` are passed through to setup. `/IsoPath:` takes a local ISO instead. Chocolatey 2.8.0 is on the image. | Source: community.chocolatey.org/packages/sql-server-2022; runner readme |
| The command that worked | `choco install sql-server-2022 -y --no-progress --params "'/FEATURES=AS /ASSERVERMODE=TABULAR /INSTANCENAME=QIS /ASSYSADMINACCOUNTS=BUILTIN\Administrators'"`. The command-line `/FEATURES=AS` overrides the INI's `SQLENGINE`, so only Analysis Services was installed. No `/ASSVCACCOUNT` was given, so the service ran under setup's default (presumably the `NT Service\MSOLAP$QIS` virtual account; not stated). | Prior art: DbDataKit `.github/workflows/shared-ci.yml` (job `semantic-ssas`) |
| What failed | The Developer bootstrapper `SQL2022-SSEI-Dev.exe` "hung or downloaded nothing in three tries". Use the ISO route (Chocolatey, or download the same ISO and run `setup.exe` yourself). | Prior art: same workflow's comment and `docs/semantic/ssas.md` |
| Minutes | Install "about 2.5 to 3 minutes" (run 6) and "3.5 minutes" (runs 7 and 10). A whole job of install, deploy, smoke test and a 365-test suite took 6 minutes. The workflow allows the install step 30 minutes. | Prior art: DbDataKit `docs/semantic/ssas.md`, "Observed" and "Result (run 10)" |
| Disk | ISO is 1,163,053,056 bytes (about 1.1 GiB; HTTP `Content-Length` on the Microsoft URL). Analysis Services and data files need 698 MB. Setup wants at least 6 GB free on the system drive for temporary files. The 14 GB runner SSD figure is GitHub's minimum; the image's C: drive is in practice larger, but that is not documented. | Source: HEAD on the download URL (checked from the dev machine); "SQL Server 2022: Hardware and software requirements", drive space table. Inference: C: size |
| OS support | SQL Server 2022 Developer edition is supported on Windows Server 2022 and 2025. Prior art used only `windows-2022`. | Source: hardware and software requirements, OS table |
| Caching the ISO | Possible with `actions/cache` (10 GB per repo), then `/IsoPath:`. Likely not worth it: the download is from Microsoft's CDN to an Azure VM. | Source: Actions limits. Inference: value |

## Edition and licence

- **Developer edition** "includes all the functionality of Enterprise edition, but is licensed for use as a development and test system, not as a production server." A throwaway CI job that tests a client library is development and test use. **Source:** "Editions and supported features of SQL Server 2022". **Inference:** that CI fits the wording. I could not read the binding use terms: the English PDF at microsoft.com/useterms only gave compressed glyphs, and the HTML link returned 404. The Learn page is Microsoft's summary, not the licence.
- **Evaluation edition** has the same features with a 180-day limit. That doesn't matter on a VM that lives for one job, but Developer is the cleaner choice. Omitting `/PID` gives Evaluation, unless the media is Developer media, where the PID is predefined. **Source:** editions page; command-prompt page (`/PID`).
- No product key, no account and no payment are needed. Public repos get Windows runner minutes free; private repos pay per minute. **Source:** GitHub runner reference.

## Deploying a model without Visual Studio

- **TMSL through `Invoke-ASCmd`.** `Invoke-ASCmd -Server localhost -InputFile model.tmsl.json` runs a TMSL (JSON) script against a Tabular database at compatibility level 1200 or higher. It is in the SqlServer module (version 22+ on PowerShell 7), which is preinstalled at 22.4.5.1. The same cmdlet runs DAX, so it doubles as a Windows-client reference for "numbers match a Windows client". **Source:** Invoke-ASCmd reference; runner readme.
- **A model that needs no data source.** Prior art's `conformance/ssas/model.tmsl.json` is one `createOrReplace` at compatibility level 1600. Each table is a calculated partition whose expression is a DAX `DATATABLE(...)`, so deploying it needs only the instance. Two lessons from its first runs: SSAS 2022 rejected `defaultPowerBIDataSourceVersion`, and calculated tables are empty until a refresh. Send a TMSL `{"refresh": {"type": "full", "objects": [{"database": "..."}]}}` after the `createOrReplace`. **Prior art:** DbDataKit `docs/semantic/ssas.md`, "What is in the repository". Prior art sent the TMSL through ADOMD.NET (`DeployModel`), not `Invoke-ASCmd`. That `Invoke-ASCmd` takes the same file is from its documentation only.
- **Large results without a large model (Inference).** For the map's "a result of several GB" bar, a query that generates rows at run time (`EVALUATE ADDCOLUMNS(GENERATESERIES(1, N), ...)`) could produce a big rowset from a tiny model. Whether SSAS spools such a result in memory, and whether 16 GB is enough, is untested.

## NTLM login from a Go program

What is documented:

- Analysis Services takes only Windows authentication on the TCP binding: NTLM or Kerberos (Basic and Anonymous need HTTP and msmdpump). "For connections that specify `SSPI=Negotiate`, NTLM is the backup authentication subsystem used when a Kerberos domain controller is not available." **Source:** "Authentication methodologies supported by Analysis Services".
- The default instance listens on TCP 2383. A named instance takes a dynamic port unless `Port` is set in `msmdsrv.ini`, and SQL Browser on TCP 2382 resolves `host\instance`. A firewall rule is needed only for remote clients; setup creates none. **Source:** "Configure the Windows Firewall to allow Analysis Services access".
- The fork logs in with NTLM against a standalone workgroup SSAS 2022, which "can only do NTLM", from Linux through gss-ntlmssp. So a non-Windows NTLM client logging in to a non-domain server is already proven. **Source:** `druarnfield/xmla-extension` `ARCHITECTURE.md` (branch `claude/chunked-execute`), "Current status" and the Kerberos section.

What I infer for the runner (none of this has been run):

1. **Which account.** Create a dedicated local account in the job, for example `New-LocalUser` with a password generated in the job, and pass `/ASSYSADMINACCOUNTS=<COMPUTERNAME>\<user>`. Or add the account to `Administrators` and keep prior art's `BUILTIN\Administrators`. Don't use the runner's own account (`runneradmin`): a Go client needs a password, and GitHub publishes none.
2. **Why it will be NTLM, not Kerberos.** A hosted runner is almost certainly a workgroup machine. A local account has no KDC to go to, so Negotiate can only end in NTLM, and a client that sends only NTLMSSP tokens never offers Kerberos. Confirm it in the job with `(Get-CimInstance Win32_ComputerSystem).PartOfDomain`, which should print `False`. The NTLM domain is the computer name (`$env:COMPUTERNAME`).
3. **Port.** Install the default instance (`/INSTANCENAME=MSSQLSERVER`) so the server is on 2383 and the test goes through the same port as production. A named instance works too, but then read the port from `msmdsrv.port.txt` as prior art did, or set `Port` in `msmdsrv.ini` and restart the service.
4. **Loopback risk.** Client and server are on the same machine. Windows' NTLM loopback check rejects local logons made to a host name that isn't the machine's own (a known IIS and SMB problem). With `localhost` or `127.0.0.1` it should not trigger. If the login fails with a logon failure that looks wrong, the documented workarounds are `BackConnectionHostNames` or `DisableLoopbackCheck=1` under `HKLM\SYSTEM\CurrentControlSet\Control\Lsa`. Both are harmless on a throwaway VM. **Source** for the check itself: Microsoft Learn "Accessing server locally with FQDN/CNAME alias denied" and archived Microsoft blog posts. That it applies to SSAS on localhost is my **inference**.
5. **Policy risk.** Windows Server 2025 restricts NTLM more than 2022 does (NTLMv1 is removed). The fork's NTLMv2 path should be unaffected, but this is unverified. Prefer `windows-2022`, which prior art proved.

## Prior art

- **`DbDataSync/DbDataKit`** (public): `.github/workflows/shared-ci.yml`, job `semantic-ssas`, with notes in `docs/semantic/ssas-ci.md` and `docs/semantic/ssas.md`. Its record claims full green suites on real SSAS 2022 Tabular (runs #10 to #12, 2026-10-27). I could not find a recent run of that job: in the runs I sampled it was skipped or cancelled. So the timings are its own record, not something I saw in a run log. It also has an "XMLA forwarder" that records raw client and server bytes on the runner. That is close to a capture tool the XMLA client could use, though its record says the step "has not run on a Windows runner yet".
- **`mwaddell/mssqlsuite`** (an Action that installs SQL Server components) does not offer Analysis Services, per DbDataKit's notes. I did not check this against the action itself.
- A GitHub code search for `ASSERVERMODE` in YAML found only DSC and Ansible configuration, plus the DbDataKit workflow.

## A sketch of the prototype's job (Inference, untested)

```yaml
runs-on: windows-2022
timeout-minutes: 30
steps:
  - uses: actions/checkout@v4
  - uses: actions/setup-go@v5
  - shell: pwsh
    run: |
      (Get-CimInstance Win32_ComputerSystem).PartOfDomain   # expect False
      $pw = [guid]::NewGuid().ToString() + 'Aa1!'
      New-LocalUser -Name scootntlm -Password (ConvertTo-SecureString $pw -AsPlainText -Force) -PasswordNeverExpires
      "::add-mask::$pw"
      "SSAS_USER=$env:COMPUTERNAME\scootntlm" >> $env:GITHUB_ENV
      "SSAS_PASSWORD=$pw" >> $env:GITHUB_ENV
      choco install sql-server-2022 -y --no-progress --params "'/FEATURES=AS /ASSERVERMODE=TABULAR /INSTANCENAME=MSSQLSERVER /ASSYSADMINACCOUNTS=$env:COMPUTERNAME\scootntlm'"
      if ($LASTEXITCODE -ne 0) { Get-ChildItem 'C:\Program Files\Microsoft SQL Server\*\Setup Bootstrap\Log' -Recurse -Filter Summary.txt | Get-Content -Tail 60; exit 1 }
      Invoke-ASCmd -Server localhost -InputFile testdata/model.tmsl.json
      Invoke-ASCmd -Server localhost -InputFile testdata/refresh.tmsl.json
  - run: go test ./internal/xmla/... -run Live   # dials localhost:2383 with SSAS_USER / SSAS_PASSWORD
```

The doubled single quotes in `--params` and passing `$env:` through them are from prior art's form. Interpolating `$env:COMPUTERNAME` inside it is untested.

## Open points the first run settles

- That `/ASSYSADMINACCOUNTS` accepts a local account created seconds earlier. Fallback: add it to `Administrators` and use `BUILTIN\Administrators`.
- Whether loopback NTLM to `localhost:2383` from a non-SSPI client succeeds without registry changes.
- That `Invoke-ASCmd` deploys the TMSL the same way prior art's ADOMD path did.
- Install time for the default instance rather than a named one. It should be the same.

## Sources

- Microsoft Learn: "Install SQL Server Analysis Services" (command-line setup); "Install and configure SQL Server on Windows from the command prompt"; "Editions and supported features of SQL Server 2022"; "SQL Server 2022: Hardware and software requirements"; "Configure the Windows Firewall to allow Analysis Services access"; "Authentication methodologies supported by Analysis Services"; `Invoke-ASCmd` (SqlServer module); "Accessing server locally with FQDN/CNAME alias denied".
- GitHub Docs: "GitHub-hosted runners" reference; "Actions limits". `actions/runner-images` `images/windows/Windows2025-Readme.md`.
- Chocolatey: community.chocolatey.org/packages/sql-server-2022.
- Prior art: github.com/DbDataSync/DbDataKit, `.github/workflows/shared-ci.yml`, `docs/semantic/ssas-ci.md`, `docs/semantic/ssas.md`, `Shared/tests/DbDataKit.Semantic.Tests/conformance/ssas/model.tmsl.json`.
- Fork: github.com/druarnfield/xmla-extension, branch `claude/chunked-execute`, `ARCHITECTURE.md`.
