# PROTOTYPE: resolving a named SSAS instance's port from Go

Throwaway code for issue #113 (map #96), built on the probe from issue #102. It is not the XMLA client and nothing here is meant to be kept.

**Question.** Given only `host\instance`, can a Go program ask the SQL Browser on port 2382 for the instance's port with `Discover DISCOVER_INSTANCES`, then log in there? Does that request need the `Authenticate` loop or sealing, and what comes back for an instance that does not exist, a stopped instance, or a stopped Browser?

**How to run.** Push this branch. `.github/workflows/xmla-instance-lookup.yml` installs SQL Server 2022 Analysis Services (Tabular) as the named instance `SCOOTNI` on `windows-2022`, deploys `model.tmsl.json`, then `run.ps1` runs `probe.exe` once per question and prints a summary. Read the job log.

The verdict is recorded on the issue, not here.
