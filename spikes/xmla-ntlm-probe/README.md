# PROTOTYPE: pure-Go NTLM login and one sealed query against SSAS

Throwaway code for issue #102 (map #96). It is not the XMLA client and nothing here is meant to be kept.

**Question.** Can a Go program, with no cgo and no system security library, complete the DIME negotiation and NTLM `Authenticate` loop, send one sealed DAX query and read its rows back, against SSAS on a GitHub Actions Windows runner?

**How to run.** Push this branch. `.github/workflows/xmla-ntlm-probe.yml` installs SQL Server 2022 Analysis Services (Tabular) on `windows-2022`, deploys `model.tmsl.json`, then `run.ps1` runs `probe.exe` once per question and prints a summary. Read the job log.

The verdict is recorded on the issue, not here.
