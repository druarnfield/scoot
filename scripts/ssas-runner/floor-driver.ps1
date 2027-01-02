# One read of the SSAS read floor by Microsoft's .NET driver: the statement on
# standard input, and a line of JSON out (internal/tools/ssasfloor/adomdread).
# The driver logs in as its process's own account, so the program runs as the
# reader, the account scoot logs in with. Run by internal/tools/ssasfloor.
param(
    [Parameter(Mandatory)][string]$Server,
    [Parameter(Mandatory)][string]$Database
)

$ErrorActionPreference = 'Stop'
$work = 'C:\scoot-ssas' # made by setup.ps1, readable by the other accounts
[IO.File]::WriteAllText("$work\driver.in", [Console]::In.ReadToEnd())
$credential = [pscredential]::new($env:SCOOT_TEST_SSAS_USER, (ConvertTo-SecureString $env:SCOOT_TEST_SSAS_PASSWORD -AsPlainText -Force))
$process = Start-Process "$work\adomdread\adomdread.exe" -Credential $credential -WorkingDirectory $work -Wait -PassThru `
    -RedirectStandardInput "$work\driver.in" -RedirectStandardOutput "$work\driver.out" -RedirectStandardError "$work\driver.err" `
    -ArgumentList '-server', $Server, '-database', $Database
[Console]::Error.Write((Get-Content "$work\driver.err" -Raw))
[Console]::Out.Write((Get-Content "$work\driver.out" -Raw))
exit $process.ExitCode
