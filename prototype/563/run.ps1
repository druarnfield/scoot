# The runs of #563, on the domain's client, as the ordinary domain user.
# It runs scoot.exe case by case, purging the Kerberos tickets before each,
# and leaves every log in one folder and one zip beside it.
#
#   .\run.ps1 -Phase registered     the SPNs are on the SSAS machine's account
#   .\run.ps1 -Phase removed        after the owner ran: ./domain.sh spns remove
#   .\run.ps1 -Phase restored       after the owner ran: ./domain.sh spns add
#   .\run.ps1 -Phase load           the runs alone, once the target's login is right
#
# Written for Windows PowerShell 5.1, which the client has.
# It asks for the target SQL Server's address, login and password, and keeps
# them in this process's environment only. Nothing it writes holds the
# password. The logs name the servers: read them before they go anywhere kept.
param(
    [Parameter(Mandatory)][ValidateSet('registered', 'removed', 'restored', 'load')][string]$Phase,
    [string]$SsasHost = 'scoot-ssas',
    [string]$Domain = 'ad.scoot.test',
    [string]$OtherMachine = 'scoot-dc',
    [string]$TabDatabase = 'awtab',
    [int]$MdPort = 2384,
    [string]$Scoot = '',
    [string]$Project = '',
    [string]$OutRoot = '',
    # Leave out every case that loads the target.
    [switch]$NoLoad
)

$ErrorActionPreference = 'Continue'
# Windows PowerShell 5.1 does not know the script's folder in a parameter's
# default.
$here = Split-Path -Parent $MyInvocation.MyCommand.Path
if (-not $Scoot) { $Scoot = Join-Path $here 'scoot.exe' }
if (-not $Project) { $Project = Join-Path $here 'project' }
if (-not $OutRoot) { $OutRoot = $here }
if (-not (Test-Path $Scoot)) { Write-Error "no scoot.exe at $Scoot"; exit 2 }
if (-not (Test-Path "$Project\scoot_project.yaml")) { Write-Error "no project at $Project"; exit 2 }
$stamp = (Get-Date).ToUniversalTime().ToString('yyyyMMdd-HHmmss')
$out = Join-Path $OutRoot "out-$Phase-$stamp"
New-Item -ItemType Directory -Force $out | Out-Null
$log = "$out\cases.log"
function Say([string]$text) { $text | Tee-Object -FilePath $log -Append }

if ($Domain -eq 'none') { $Domain = '' }
$full = if ($Domain) { "$SsasHost.$Domain" } else { $SsasHost }
$address = try { ([Net.Dns]::GetHostAddresses($full) | Where-Object AddressFamily -eq InterNetwork | Select-Object -First 1).IPAddressToString } catch { '' }

Say "phase $Phase, $stamp UTC"
Say "the process runs as $([Security.Principal.WindowsIdentity]::GetCurrent().Name) on $env:COMPUTERNAME; Windows $([Environment]::OSVersion.Version)"
Say "administrator here: $(([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator))"
Say "scoot.exe sha256 $((Get-FileHash $Scoot -Algorithm SHA256).Hash)"
Say "the server is $SsasHost, in full $full, at an address that is $(if ($address) { 'resolved' } else { 'NOT resolved' })"

if (-not $NoLoad) {
    if (-not $env:TARGET_HOST) { $env:TARGET_HOST = Read-Host 'The target SQL Server (name or address)' }
    if (-not $env:TARGET_PORT) { $env:TARGET_PORT = '1433' }
    if (-not $env:TARGET_DATABASE) { $env:TARGET_DATABASE = 'scoot_563' }
    if (-not $env:TARGET_USER) { $env:TARGET_USER = Read-Host 'Its login' }
    if (-not $env:TARGET_PASSWORD) {
        # Windows PowerShell 5.1 has no -MaskInput.
        $secure = Read-Host 'Its password' -AsSecureString
        $env:TARGET_PASSWORD = ([Runtime.InteropServices.Marshal]::PtrToStringAuto([Runtime.InteropServices.Marshal]::SecureStringToBSTR($secure))).Trim()
    }
    $env:TARGET_HOST = $env:TARGET_HOST.Trim(); $env:TARGET_USER = $env:TARGET_USER.Trim()
    Write-Host "the password given is $($env:TARGET_PASSWORD.Length) characters long"
} else {
    # Nothing answers here: doctor's environment check fails, and its source
    # checks run all the same.
    $env:TARGET_HOST = '127.0.0.1'; $env:TARGET_PORT = '9'; $env:TARGET_DATABASE = 'none'
    $env:TARGET_USER = 'none'; $env:TARGET_PASSWORD = 'none'
}
$env:SSAS_AUTHENTICATION = 'windows'
$env:SSAS_TAB_DATABASE = $TabDatabase
$env:SSAS_MD_PORT = "$MdPort"
Remove-Item Env:SSAS_USER, Env:SSAS_PASSWORD -ErrorAction SilentlyContinue

function Tickets([string]$name) {
    $text = (klist 2>&1 | Out-String)
    $text | Set-Content "$out\klist-$name.txt"
    $lines = @($text -split "`n" | Where-Object { $_ -match 'Server:' } | ForEach-Object { $_.Trim() })
    Say "tickets after ${name}: $($lines.Count)"
    $lines | ForEach-Object { Say "  $_" }
}

# One case: the tickets are purged, scoot runs, and what it said, its exit
# code, its handshake log and the tickets it left are kept under the name.
function Case {
    param([string]$Name, [string[]]$Arguments, [string]$HostName = $SsasHost, [string]$Target = '', [string]$Tamper = '', [string]$Chunk = '', [string]$Padding = '')
    Say ''
    Say "=== case ${Name}: scoot $($Arguments -join ' '); host $HostName; target override '$Target'; tamper '$Tamper'; chunk '$Chunk'; padding '$Padding'"
    klist purge | Out-Null
    $env:SSAS_HOST = $HostName
    $env:SCOOT_SSPI_LOG = "$out\sspi-$Name.log"
    $env:SCOOT_SSPI_TARGET = $Target
    $env:SCOOT_SSPI_TAMPER = $Tamper
    $env:SCOOT_SSPI_CHUNK = $Chunk
    $env:SCOOT_SSPI_PADDING = $Padding
    $watch = [Diagnostics.Stopwatch]::StartNew()
    & $Scoot @Arguments --project-dir $Project 2>&1 | ForEach-Object { Say "$_" }
    Say "exit code $LASTEXITCODE after $([int]$watch.Elapsed.TotalSeconds)s"
    if (Test-Path $env:SCOOT_SSPI_LOG) {
        Select-String -Path $env:SCOOT_SSPI_LOG -Pattern 'NEGOTIATION_INFO|the login failed|came back with padding|the server says' |
            ForEach-Object { $_.Line } | Sort-Object -Unique | Select-Object -First 12 | ForEach-Object { Say "  log: $_" }
    } else {
        Say '  no handshake log was written'
    }
    Tickets $Name
}

# The second witness: Microsoft's own client with integrated security.
function Witness([string]$name) {
    Say ''
    Say "=== witness ${name}: Invoke-ASCmd with integrated security"
    klist purge | Out-Null
    try {
        Import-Module SqlServer -ErrorAction Stop
        $who = Invoke-ASCmd -Server $SsasHost -Database $TabDatabase -Query 'EVALUATE ROW("who", USERNAME())' 2>&1 | Out-String
        Say "default instance: $(if ($who -match '<(?:\w+:)?Error|Exception') { 'ERROR ' + $who.Substring(0, [Math]::Min(600, $who.Length)) } elseif ($who -match '>([^<>]*\\[^<>]*)<') { 'logged in as ' + $Matches[1] } else { 'answered, ' + $who.Length + ' characters' })"
        $who = Invoke-ASCmd -Server "$SsasHost\SCOOTMD" -Database awmd -Query 'WITH MEMBER [Measures].[who] AS UserName() SELECT [Measures].[who] ON 0 FROM [Adventure Works]' 2>&1 | Out-String
        Say "named instance: $(if ($who -match '<(?:\w+:)?Error|Exception') { 'ERROR ' + $who.Substring(0, [Math]::Min(600, $who.Length)) } elseif ($who -match '>([^<>]*\\[^<>]*)<') { 'logged in as ' + $Matches[1] } else { 'answered, ' + $who.Length + ' characters' })"
    } catch {
        Say "the witness failed: $_"
    }
    Tickets "witness-$name"
}

$doctor = @('doctor')
switch ($Phase) {
    'registered' {
        Witness 'registered'
        Case -Name '01-doctor' -Arguments $doctor
        if (-not $NoLoad) { Case -Name '02-run' -Arguments @('run') }
        Case -Name '03-doctor-full-name' -Arguments $doctor -HostName $full
        Case -Name '04-doctor-no-target' -Arguments $doctor -Target 'none'
        Case -Name '05-doctor-unregistered-target' -Arguments $doctor -Target "MSOLAPSvc.3/${full}:NOSUCH"
        Case -Name '06-doctor-another-machines-target' -Arguments $doctor -Target "HOST/$OtherMachine.$Domain"
        if ($address) {
            Case -Name '07-doctor-by-address' -Arguments $doctor -HostName $address
            if (-not $NoLoad) { Case -Name '08-run-by-address' -Arguments @('run', '--select', 'tab_sales') -HostName $address }
        }
        Case -Name '09-doctor-tamper-flip' -Arguments $doctor -Tamper 'flip'
        Case -Name '10-doctor-tamper-swap' -Arguments $doctor -Tamper 'swap'
        Case -Name '11-doctor-small-frames' -Arguments $doctor -Chunk '2888'
    }
    'removed' {
        Witness 'removed'
        Case -Name '21-doctor' -Arguments $doctor
        if (-not $NoLoad) { Case -Name '22-run' -Arguments @('run') }
        Case -Name '23-doctor-full-name' -Arguments $doctor -HostName $full
    }
    'load' {
        # The target must take the login before anything is run: ask again
        # until doctor says it connects.
        $env:SSAS_HOST = $SsasHost
        foreach ($try in 1..4) {
            $said = (& $Scoot doctor --project-dir $Project 2>&1 | Out-String)
            if ($said -match 'ok\s+environment_connects') { Say 'the target takes the login'; break }
            $line = ($said -split "`n" | Where-Object { $_ -match 'environment_connects' } | Select-Object -First 1)
            Write-Host "the target does not take the login: $line"
            if ($try -eq 4) { Say 'the target never took the login; nothing was run'; exit 1 }
            $secure = Read-Host 'Its password again' -AsSecureString
            $env:TARGET_PASSWORD = ([Runtime.InteropServices.Marshal]::PtrToStringAuto([Runtime.InteropServices.Marshal]::SecureStringToBSTR($secure))).Trim()
            Write-Host "the password given is $($env:TARGET_PASSWORD.Length) characters long"
        }
        Case -Name '41-run' -Arguments @('run')
        Case -Name '42-run-again' -Arguments @('run')
        Case -Name '43-run-small-frames' -Arguments @('run', '--select', 'tab_sales') -Chunk '2888'
        Case -Name '44-run-no-target' -Arguments @('run') -Target 'none'
        if ($address) { Case -Name '45-run-by-address' -Arguments @('run', '--select', 'tab_sales') -HostName $address }
        Case -Name '46-doctor' -Arguments $doctor
    }
    'restored' {
        Witness 'restored'
        Case -Name '31-doctor' -Arguments $doctor
    }
}

Remove-Item Env:TARGET_PASSWORD -ErrorAction SilentlyContinue
$zip = "$out.zip"
Compress-Archive -Path "$out\*" -DestinationPath $zip -Force
Say ''
Say "done. Everything is in $out and in $zip"
