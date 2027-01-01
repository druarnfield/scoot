# Readies the client for a run as the ordinary domain user: lets that user
# log on over remote desktop, gives it a folder, and installs Microsoft's
# SqlServer module, whose Invoke-ASCmd is the Microsoft client with integrated
# security that a scoot login is checked against. Run by the owner on the
# client, through `../domain.sh client-setup`, after it has joined and
# restarted. Safe to run again. The log is C:\scoot\domain.log.
param(
    [Parameter(Mandatory)][string]$NetbiosName,
    [string]$ReaderUser = 'scootreader'
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
New-Item -ItemType Directory -Force 'C:\scoot' | Out-Null

& {
"--- client setup started $(Get-Date -Format s)"
$computer = Get-CimInstance Win32_ComputerSystem
if (-not $computer.PartOfDomain) { throw 'this machine is not a member of the domain yet: join it first' }

# Remote desktop, and nothing more: the user is no administrator here.
$reader = "$NetbiosName\$ReaderUser"
$members = @(Get-LocalGroupMember -Group 'Remote Desktop Users' | ForEach-Object Name)
if ($members -notcontains $reader) { Add-LocalGroupMember -Group 'Remote Desktop Users' -Member $reader }

# Where scoot.exe, its project and its logs go.
New-Item -ItemType Directory -Force 'C:\scoot\run' | Out-Null
icacls 'C:\scoot\run' /grant "${reader}:(OI)(CI)M" | Out-Null

if (-not (Get-Module -ListAvailable SqlServer)) {
    Install-PackageProvider -Name NuGet -MinimumVersion 2.8.5.201 -Force | Out-Null
    Install-Module SqlServer -Force -AllowClobber -Scope AllUsers
}

# --- What is there now.
"member of $($computer.Domain)"
"Remote Desktop Users: $((Get-LocalGroupMember -Group 'Remote Desktop Users' | ForEach-Object Name) -join ', ')"
"Administrators: $((Get-LocalGroupMember -Group 'Administrators' | ForEach-Object Name) -join ', ')"
"SqlServer module: $((Get-Module -ListAvailable SqlServer | Select-Object -First 1).Version)"
'done'
} *>&1 | Tee-Object -FilePath 'C:\scoot\domain.log' -Append
