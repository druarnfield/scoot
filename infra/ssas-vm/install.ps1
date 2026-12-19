# Installs SSAS on the VM: a Tabular default instance, a Multidimensional named
# instance on a fixed port, one local account that logs in with NTLM, and the
# Adventure Works sample database on each instance.
#
# Run by the owner through `az vm run-command` (see README.md). Safe to run
# again: each step is skipped if its result is already there. The full log is
# C:\scoot\install.log on the VM.
param(
    [Parameter(Mandatory)][string]$NtlmPassword,
    [string]$NtlmUser = 'scootntlm',
    [string]$NamedInstance = 'SCOOTMD',
    [int]$NamedInstancePort = 2384
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12

$work = 'C:\scoot'
New-Item -ItemType Directory -Force $work, "$work\media", "$work\backups" | Out-Null

# Everything below is also written to the log. Not a transcript: a transcript's
# header records the command line, and with it the password.
& {
"--- run started $(Get-Date -Format s)"

# --- The NTLM account: an ordinary local user, not a Windows administrator.
# It is named as an SSAS server administrator at setup, below. A local account
# in the Administrators group would lose that membership on a network logon.
$secure = ConvertTo-SecureString $NtlmPassword -AsPlainText -Force
if (Get-LocalUser -Name $NtlmUser -ErrorAction SilentlyContinue) {
    Set-LocalUser -Name $NtlmUser -Password $secure
} else {
    New-LocalUser -Name $NtlmUser -Password $secure -PasswordNeverExpires -UserMayNotChangePassword | Out-Null
    Add-LocalGroupMember -Group Users -Member $NtlmUser
}

# --- SQL Server 2022 Developer media, downloaded once as an ISO. Microsoft's
# small web installer hangs when run without a desktop, so fetch the ISO itself.
$isoPath = "$work\media\SQLServer2022-x64-ENU-Dev.iso"
if (-not (Test-Path $isoPath)) {
    "downloading the SQL Server ISO (1.2 GB)"
    curl.exe --fail --silent --show-error --location --retry 3 --output "$isoPath.part" 'https://download.microsoft.com/download/3/8/d/38de7036-2433-4207-8eae-06e247e17b25/SQLServer2022-x64-ENU-Dev.iso'
    if ($LASTEXITCODE -ne 0) { throw "ISO download failed with exit code $LASTEXITCODE" }
    Move-Item "$isoPath.part" $isoPath
}
$iso = Get-Item $isoPath
$drive = (Mount-DiskImage -ImagePath $iso.FullName -PassThru | Get-Volume).DriveLetter

function Install-Instance([string]$Name, [string]$Mode, [string]$Service) {
    if (Get-Service $Service -ErrorAction SilentlyContinue) { "instance $Name is already installed"; return }
    $setupArgs = '/Q', '/ACTION=Install', '/IACCEPTSQLSERVERLICENSETERMS', '/UPDATEENABLED=False',
        '/FEATURES=AS', "/INSTANCENAME=$Name", "/ASSERVERMODE=$Mode",
        '/ASSYSADMINACCOUNTS=BUILTIN\Administrators', "$env:COMPUTERNAME\$NtlmUser"
    $sw = [Diagnostics.Stopwatch]::StartNew()
    $p = Start-Process "${drive}:\setup.exe" -Wait -PassThru -ArgumentList $setupArgs
    "instance $Name ($Mode): setup took $([int]$sw.Elapsed.TotalSeconds)s, exit code $($p.ExitCode)"
    if ($p.ExitCode -notin 0, 3010) {
        Get-ChildItem 'C:\Program Files\Microsoft SQL Server\*\Setup Bootstrap\Log' -Filter Summary.txt | Get-Content -Tail 40
        throw "setup failed for instance $Name"
    }
}

$namedService = "MSOLAP`$$NamedInstance"
Install-Instance -Name MSSQLSERVER -Mode TABULAR -Service MSSQLServerOLAPService
Install-Instance -Name $NamedInstance -Mode MULTIDIMENSIONAL -Service $namedService
Dismount-DiskImage -ImagePath $iso.FullName | Out-Null

# --- A named instance takes a new port at each start unless one is fixed. The
# Azure firewall can only open a known port, so fix it.
$ini = "C:\Program Files\Microsoft SQL Server\MSAS16.$NamedInstance\OLAP\Config\msmdsrv.ini"
$xml = New-Object Xml.XmlDocument
$xml.PreserveWhitespace = $true
$xml.Load($ini)
$port = $xml.SelectSingleNode('/ConfigurationSettings/Port')
if ($port.InnerText -ne "$NamedInstancePort") {
    $port.InnerText = "$NamedInstancePort"
    $xml.Save($ini)
    Restart-Service $namedService -Force
}

# --- The SQL Server Browser answers the instance lookup on port 2382.
Set-Service SQLBrowser -StartupType Automatic
Restart-Service SQLBrowser -Force

if (-not (Get-NetFirewallRule -DisplayName 'scoot SSAS' -ErrorAction SilentlyContinue)) {
    New-NetFirewallRule -DisplayName 'scoot SSAS' -Direction Inbound -Action Allow -Protocol TCP -LocalPort 2382, 2383, $NamedInstancePort | Out-Null
}

# --- Sample databases, restored from Microsoft's published backups.
if (-not (Get-Module -ListAvailable SqlServer)) {
    Install-PackageProvider -Name NuGet -MinimumVersion 2.8.5.201 -Force | Out-Null
    Install-Module SqlServer -Force -AllowClobber -Scope AllUsers
}
Import-Module SqlServer

function Restore-Sample([string]$Server, [string]$Zip, [string]$Database) {
    $catalogs = Invoke-ASCmd -Server $Server -Query 'SELECT [CATALOG_NAME] FROM $SYSTEM.DBSCHEMA_CATALOGS'
    if ("$catalogs" -match "<CATALOG_NAME>$Database</CATALOG_NAME>") { "$Database is already on $Server"; return }
    $dir = "$work\backups\$Database"
    New-Item -ItemType Directory -Force $dir | Out-Null
    Invoke-WebRequest -Uri "https://github.com/microsoft/sql-server-samples/releases/download/adventureworks-analysis-services/$Zip" -OutFile "$dir\backup.zip"
    Expand-Archive "$dir\backup.zip" -DestinationPath $dir -Force
    icacls $dir /grant 'Everyone:(OI)(CI)R' /T | Out-Null
    $abf = (Get-ChildItem $dir -Recurse -Filter *.abf | Select-Object -First 1).FullName
    Restore-ASDatabase -Server $Server -RestoreFile $abf -Name $Database -AllowOverwrite
    "restored $Database on $Server"
}

Restore-Sample -Server 'localhost' -Zip 'adventure-works-tabular-model-1200-full-database-backup.zip' -Database 'awtab'
Restore-Sample -Server "localhost:$NamedInstancePort" -Zip 'adventure-works-multidimensional-model-full-database-backup.zip' -Database 'awmd'

# --- What is there now.
Get-Service MSSQLServerOLAPService, $namedService, SQLBrowser | Format-Table Name, Status, StartType
Get-NetTCPConnection -State Listen -LocalPort 2382, 2383, $NamedInstancePort -ErrorAction SilentlyContinue |
    Sort-Object LocalPort | Format-Table LocalAddress, LocalPort
"done"
} *>&1 | Tee-Object -FilePath "$work\install.log" -Append
