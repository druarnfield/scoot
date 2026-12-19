# PROTOTYPE: the XMLA probe as a read-only account that is not an administrator

Throwaway code for issue #122 (map #96). It is the probe from `prototype/xmla-instance-lookup` (itself the one from `prototype/xmla-ntlm-probe`) with the `-format` flag from `prototype/xmla-multidimensional` and three new flags: `-command` (the file is an XMLA command, not a statement), `-endsession`, and a `RESULT` line that names the shape of the reply and its error codes. Nothing here is meant to be kept.

**Question.** What does the XMLA client see when it logs in as a read-only account that is not an SSAS administrator, and does anything the spec relies on change?

**How to run.** Push this branch. `.github/workflows/xmla-read-only-account.yml` installs SQL Server 2022 Analysis Services on `windows-2022`, once in Multidimensional mode (a named instance, so the lookup on 2382 is used) and once in Tabular mode. Each job makes two local accounts: `scootntlm`, in `Administrators` and so an SSAS administrator, and `scootro`, in `Users` only, with a role that grants read on one of two databases. `run.ps1` then runs `probe.exe` once per question as one account or both, and compares the two replies. Read the job log; the summary table is at its end.

Both passwords are generated in the job, masked, and passed to the probe through the environment.

The verdict is recorded on the issue, not here.
