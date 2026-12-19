# PROTOTYPE: the login-and-query probe against SSAS Multidimensional

Throwaway code for issue #109 (map #96). It is the probe from `prototype/xmla-ntlm-probe` with one new flag (`-format`) and MDX queries. Nothing here is meant to be kept.

**Question.** Does login, the sealed frame and the rowset reading work unchanged against a Multidimensional database, and what differs in the declared column types and names?

**How to run.** Push this branch. `.github/workflows/xmla-multidimensional.yml` installs SQL Server 2022 Analysis Services in Multidimensional mode on `windows-2022`, restores Microsoft's public Adventure Works Multidimensional backup as database `awmd` (a backup needs no relational source), then `run.ps1` runs `probe.exe` once per question. Read the job log.

The verdict is recorded on the issue, not here.
