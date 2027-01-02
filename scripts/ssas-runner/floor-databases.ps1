# Makes the database that the SSAS read floor's statements read
# (docs/maintainers/benchmarks.md), on a server setup.ps1 installed: bench on
# Tabular, the larger cube Bench in benchmd on Multidimensional. Run after
# setup.ps1, in a later step of the same job: it takes the accounts from the
# SCOOT_TEST_SSAS_* that setup.ps1 set. For a throwaway machine only.
param(
    [Parameter(Mandatory)][ValidateSet('tabular', 'multidimensional')][string]$Mode
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
$work = 'C:\scoot-ssas' # made by setup.ps1, readable by the other accounts
$watch = [Diagnostics.Stopwatch]::StartNew()

# Runs a script of this folder in a process of the SSAS administrator.
function Invoke-AsAdministrator([string]$Shell, [string]$Script) {
    Copy-Item "$PSScriptRoot\$Script" $work
    $credential = [pscredential]::new($env:SCOOT_TEST_SSAS_ADMIN_USER, (ConvertTo-SecureString $env:SCOOT_TEST_SSAS_ADMIN_PASSWORD -AsPlainText -Force))
    $process = Start-Process $Shell -Credential $credential -WorkingDirectory $work -Wait -PassThru `
        -RedirectStandardOutput "$work\floor.out" -RedirectStandardError "$work\floor.err" `
        -ArgumentList '-NoProfile', '-NonInteractive', '-File', "$work\$Script", '-Reader', $env:SCOOT_TEST_SSAS_USER
    Get-Content "$work\floor.out", "$work\floor.err"
    if ($process.ExitCode -ne 0) { throw "$Script failed with exit code $($process.ExitCode)" }
}

if ($Mode -eq 'tabular') {
    Invoke-AsAdministrator (Get-Process -Id $PID).Path 'floor-tabular.ps1'
} else {
    # A cube is processed from a relational source, and the runner has none.
    choco install sql-server-express -y --no-progress
    if ($LASTEXITCODE -notin 0, 3010) { throw "SQL Server Express setup failed with exit code $LASTEXITCODE" }
    "SQL Server Express was installed after $([int]$watch.Elapsed.TotalSeconds)s"
    # sqlcmd takes a variable of its script from the environment.
    $env:Readers = "NT Service\MSOLAP`$$env:SCOOT_TEST_SSAS_MULTIDIMENSIONAL_INSTANCE,$env:SCOOT_TEST_SSAS_ADMIN_USER"
    sqlcmd -S 'localhost\SQLEXPRESS' -E -b -i "$PSScriptRoot\floor-source.sql"
    if ($LASTEXITCODE -ne 0) { throw 'the fact table was not made' }
    # Windows PowerShell: the cube is defined through .NET Framework's OleDb types.
    Invoke-AsAdministrator 'powershell.exe' 'floor-multidimensional.ps1'
    # The cube holds its data now, and nothing else may run beside the reads.
    Stop-Service 'MSSQL$SQLEXPRESS' -Force
}
"the floor's database was made in $([int]$watch.Elapsed.TotalSeconds)s in all"
