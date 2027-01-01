# The larger databases of #550, for the reads of #572 that want size: on
# Tabular the database `bench`, made here; on Multidimensional the cube
# `benchmd`, restored from the backup a run of #550 kept. Each is made in a
# process that runs as the administrator account.
param(
    [Parameter(Mandatory)][ValidateSet('tabular', 'multidimensional')][string]$Mode,
    [int]$Rows = 1000000
)
$ErrorActionPreference = 'Stop'
$work = 'C:\scoot-ssas'
$admin = [pscredential]::new($env:SCOOT_TEST_SSAS_ADMIN_USER, (ConvertTo-SecureString $env:SCOOT_TEST_SSAS_ADMIN_PASSWORD -AsPlainText -Force))
Copy-Item "$PSScriptRoot\*.ps1" $work
if ($Mode -eq 'tabular') {
    $arguments = '-NoProfile', '-NonInteractive', '-File', "$work\bench-databases.ps1", '-Rows', $Rows, '-Readers', $env:SCOOT_TEST_SSAS_USER
} else {
    New-Item -ItemType Directory -Force "$work\cube" | Out-Null
    gh run download 53102257659 --repo $env:GITHUB_REPOSITORY -n benchmd -D "$work\cube"
    if ($LASTEXITCODE -ne 0) { throw 'the backup of benchmd could not be downloaded' }
    icacls "$work\cube" /grant 'Everyone:(OI)(CI)R' /T | Out-Null
    $backup = (Get-ChildItem "$work\cube" -Recurse -Filter *.abf | Select-Object -First 1).FullName
    $arguments = '-NoProfile', '-NonInteractive', '-File', "$work\restore-cube.ps1", '-Backup', $backup, '-Reader', $env:SCOOT_TEST_SSAS_USER
}
$process = Start-Process (Get-Process -Id $PID).Path -Credential $admin -WorkingDirectory $work -Wait -PassThru `
    -RedirectStandardOutput "$work\bench.out" -RedirectStandardError "$work\bench.err" -ArgumentList $arguments
Get-Content "$work\bench.out", "$work\bench.err"
if ($process.ExitCode -ne 0) { throw "the larger database was not made: exit code $($process.ExitCode)" }
