# Installs SSAS on a GitHub Actions windows-2022 runner in one server mode,
# with its two databases and its two local accounts, and points the live suite
# at it through SCOOT_TEST_SSAS_*. Run by .github/workflows/ssas.yml. It makes
# accounts and installs a server: for a throwaway machine only.
param(
    [Parameter(Mandatory)][ValidateSet('tabular', 'multidimensional')][string]$Mode
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'

# Tabular is the default instance, on port 2383. Multidimensional is a named
# one, so the live suite finds its port through the SQL Server Browser.
$instance = if ($Mode -eq 'tabular') { 'MSSQLSERVER' } else { 'SCOOTMD' }

# --- Two local accounts, in Users only. The administrator makes the databases,
# below. The live suite logs in as the reader; on Tabular it is also given the
# administrator, for the one case that refreshes the database under a reader.
function New-Account([string]$Name) {
    $password = [guid]::NewGuid().ToString() + 'Aa1!'
    Write-Host "::add-mask::$password"
    $secure = ConvertTo-SecureString $password -AsPlainText -Force
    New-LocalUser -Name $Name -Password $secure -PasswordNeverExpires | Out-Null
    Add-LocalGroupMember -Group Users -Member $Name
    $password
}
$adminPassword = New-Account 'scootadmin'
$readerPassword = New-Account 'scootreader'
$admin = "$env:COMPUTERNAME\scootadmin"
$reader = "$env:COMPUTERNAME\scootreader"

# --- SQL Server 2022 Developer, Analysis Services only. The package downloads
# the ISO: Microsoft's small web installer hangs without a desktop.
# The administrator is named itself, not through BUILTIN\Administrators: a
# process started with its credential has a token without that membership.
$watch = [Diagnostics.Stopwatch]::StartNew()
choco install sql-server-2022 -y --no-progress --params "'/FEATURES=AS /ASSERVERMODE=$($Mode.ToUpper()) /INSTANCENAME=$instance /ASSYSADMINACCOUNTS=$admin'"
$code = $LASTEXITCODE
"install took $([int]$watch.Elapsed.TotalSeconds)s, exit code $code"
if ($code -notin 0, 3010) {
    Get-ChildItem 'C:\Program Files\Microsoft SQL Server\*\Setup Bootstrap\Log' -Recurse -Filter Summary.txt -ErrorAction SilentlyContinue |
        Get-Content -Tail 80
    throw 'SQL Server setup failed'
}

# --- Setup leaves the SQL Server Browser disabled.
if ($Mode -eq 'multidimensional') {
    Set-Service SQLBrowser -StartupType Automatic
    Start-Service SQLBrowser
    (Get-Service SQLBrowser).WaitForStatus('Running', [TimeSpan]::FromSeconds(30))
}
Get-Service | Where-Object { $_.Name -like '*OLAP*' -or $_.Name -eq 'SQLBrowser' } | Format-Table Name, Status, StartType

# --- The databases, made in a process that runs as the administrator.
if (-not (Get-Module -ListAvailable SqlServer)) {
    Install-Module SqlServer -Force -AllowClobber -Scope AllUsers
}
# Outside the checkout and the runner's profile, so the other account can read it.
$work = 'C:\scoot-ssas'
New-Item -ItemType Directory -Force $work | Out-Null
icacls $work /grant 'Everyone:(OI)(CI)F' | Out-Null
Copy-Item "$PSScriptRoot\databases.ps1", "$PSScriptRoot\model.tmsl.json" $work
$credential = [pscredential]::new($admin, (ConvertTo-SecureString $adminPassword -AsPlainText -Force))
$process = Start-Process (Get-Process -Id $PID).Path -Credential $credential -WorkingDirectory $work -Wait -PassThru `
    -RedirectStandardOutput "$work\out.log" -RedirectStandardError "$work\err.log" `
    -ArgumentList '-NoProfile', '-NonInteractive', '-File', "$work\databases.ps1", '-Mode', $Mode, '-Reader', $reader
Get-Content "$work\out.log", "$work\err.log"
if ($process.ExitCode -ne 0) { throw "databases.ps1 failed with exit code $($process.ExitCode)" }

# --- Where the live suite finds it all.
$variables = @{
    SCOOT_TEST_SSAS_REQUIRE  = $Mode
    SCOOT_TEST_SSAS_HOST     = 'localhost'
    SCOOT_TEST_SSAS_USER     = $reader
    SCOOT_TEST_SSAS_PASSWORD = $readerPassword
}
if ($Mode -eq 'tabular') {
    $variables.SCOOT_TEST_SSAS_TABULAR_PORT = '2383'
    $variables.SCOOT_TEST_SSAS_TABULAR_DATABASE = 'scoot'
    $variables.SCOOT_TEST_SSAS_TABULAR_NOROLE_DATABASE = 'scoot_norole'
    $variables.SCOOT_TEST_SSAS_ADMIN_USER = $admin
    $variables.SCOOT_TEST_SSAS_ADMIN_PASSWORD = $adminPassword
} else {
    $variables.SCOOT_TEST_SSAS_MULTIDIMENSIONAL_INSTANCE = $instance
    $variables.SCOOT_TEST_SSAS_MULTIDIMENSIONAL_DATABASE = 'awmd'
    $variables.SCOOT_TEST_SSAS_MULTIDIMENSIONAL_NOROLE_DATABASE = 'awmd_norole'
}
$variables.GetEnumerator() | ForEach-Object { "$($_.Key)=$($_.Value)" >> $env:GITHUB_ENV }
