# Reads each statement of a server mode with the reference reader and with
# scoot, turn about, each read a process of its own, and writes one line of
# JSON for each read to results.jsonl (#548). Run by the workflow "SSAS
# readers" after scripts/ssas-runner/setup.ps1, whose variables it reads.
param(
    [Parameter(Mandatory)][ValidateSet('tabular', 'multidimensional')][string]$Mode,
    [int]$Rows = 5000000,
    [int]$Rounds = 5,
    # Where reference.exe and scootread.exe are.
    [Parameter(Mandatory)][string]$Programs
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'

# Beside the live suite's files: every account can read and write here.
$work = 'C:\scoot-ssas\bench'
New-Item -ItemType Directory -Force $work | Out-Null
Copy-Item "$Programs\reference.exe", "$Programs\scootread.exe" $work
$results = "$work\results.jsonl"

function New-Credential([string]$User, [string]$Password) {
    [pscredential]::new($User, (ConvertTo-SecureString $Password -AsPlainText -Force))
}
$reader = New-Credential $env:SCOOT_TEST_SSAS_USER $env:SCOOT_TEST_SSAS_PASSWORD

# --- The provider the reference reads through.
$clsid = (Get-ItemProperty 'Registry::HKEY_CLASSES_ROOT\MSOLAP\CLSID' -ErrorAction SilentlyContinue).'(default)'
if (-not $clsid) {
    'MSOLAP is not registered: installing the provider Microsoft publishes'
    Invoke-WebRequest -Uri 'https://go.microsoft.com/fwlink/?linkid=829576' -OutFile "$work\msolap.msi" -MaximumRetryCount 3 -RetryIntervalSec 5
    $install = Start-Process msiexec -ArgumentList '/i', "$work\msolap.msi", '/qn', '/norestart' -Wait -PassThru
    if ($install.ExitCode -notin 0, 3010) { throw "the MSOLAP installer ended with $($install.ExitCode)" }
    $clsid = (Get-ItemProperty 'Registry::HKEY_CLASSES_ROOT\MSOLAP\CLSID').'(default)'
}
$dll = (Get-ItemProperty "Registry::HKEY_CLASSES_ROOT\CLSID\$clsid\InprocServer32").'(default)'
$provider = "$((Get-Item $dll).VersionInfo.FileVersion)"
"MSOLAP is $dll, version $provider"

# --- The database.
if ($Mode -eq 'tabular') {
    Copy-Item "$PSScriptRoot\bench-databases.ps1" $work
    $admin = New-Credential $env:SCOOT_TEST_SSAS_ADMIN_USER $env:SCOOT_TEST_SSAS_ADMIN_PASSWORD
    $process = Start-Process (Get-Process -Id $PID).Path -Credential $admin -WorkingDirectory $work -Wait -PassThru `
        -RedirectStandardOutput "$work\db.out" -RedirectStandardError "$work\db.err" `
        -ArgumentList '-NoProfile', '-NonInteractive', '-File', "$work\bench-databases.ps1", '-Rows', $Rows, '-Reader', $env:SCOOT_TEST_SSAS_USER
    Get-Content "$work\db.out", "$work\db.err"
    if ($process.ExitCode -ne 0) { throw "bench-databases.ps1 failed with exit code $($process.ExitCode)" }
    $server, $database, $where = 'localhost', 'bench', @('-port', '2383')
} else {
    $server, $database, $where = 'localhost\SCOOTMD', 'awmd', @('-instance', 'SCOOTMD')
}

function Get-ServerCounters {
    $p = Get-Process msmdsrv
    @{ cpu = ($p | Measure-Object -Sum { $_.TotalProcessorTime.TotalSeconds }).Sum; ws = ($p | Measure-Object -Sum WorkingSet64).Sum }
}

# One read in a process of its own. It returns the read's line, or nothing
# when the read failed.
$script:n = 0
function Invoke-Read([string]$Side, [string]$Statement, [string]$Variant, [int]$Round, [int]$Turn, [string[]]$More) {
    $script:n++
    $json, $out = "$work\read-$script:n.json", "$work\read-$script:n.tsv"
    $name = Split-Path $Statement -Leaf
    $before = Get-ServerCounters
    $watch = [Diagnostics.Stopwatch]::StartNew()
    if ($Side -eq 'reference') {
        # As the account scoot logs in with: the provider logs in as the process's own.
        $arguments = @('-server', $server, '-database', $database, '-statement', $Statement, '-json', $json, '-variant', "`"$Variant`"") + $More
        if ($More -notcontains '-nowrite') { $arguments += @('-out', $out) }
        $arguments = $arguments | Where-Object { $_ -ne '-nowrite' }
        $process = Start-Process "$work\reference.exe" -Credential $reader -WorkingDirectory $work -Wait -PassThru `
            -RedirectStandardOutput "$work\read.out" -RedirectStandardError "$work\read.err" -ArgumentList $arguments
        $code = $process.ExitCode
        if ($code -ne 0) { Get-Content "$work\read.err" | Select-Object -First 5 | Write-Host }
    } else {
        $language = if ($Statement -like '*.mdx') { 'mdx' } else { 'dax' }
        $arguments = @('-database', $database, '-statement', $Statement, '-language', $language, '-json', $json, '-variant', $Variant, '-tmp', "$work\duck") + $where + $More
        & "$work\scootread.exe" @arguments 2>&1 | Where-Object { $_ -is [Management.Automation.ErrorRecord] } | Select-Object -First 5 | ForEach-Object { Write-Host $_ }
        $code = $LASTEXITCODE
    }
    $watch.Stop()
    $after = Get-ServerCounters
    Remove-Item $out -ErrorAction SilentlyContinue
    if ($code -ne 0 -or -not (Test-Path $json)) {
        Write-Host "FAILED: $Side ($Variant) of $name, exit code $code"
        return
    }
    $read = Get-Content $json -Raw | ConvertFrom-Json
    $read | Add-Member -NotePropertyMembers @{
        mode = $Mode; statement = $name; round = $Round; turn = $Turn
        around_s = $watch.Elapsed.TotalSeconds
        server_cpu_s = $after.cpu - $before.cpu; server_ws_before = $before.ws; server_ws_after = $after.ws
    }
    ($read | ConvertTo-Json -Compress) >> $results
    Write-Host ("{0,-9} {1,-26} {2,-16} round {3,2}: {4,9:n0} rows in {5,7:n2}s" -f $Side, $Variant, $name, $Round, $read.rows, $read.total_s)
    $read
}

$main = @{ reference = 'as the older tool'; scoot = 'extract' }
foreach ($statement in Get-ChildItem "$PSScriptRoot\statements\$Mode" | Sort-Object Name) {
    $file = "$work\$($statement.Name)"
    Copy-Item $statement.FullName $file
    Write-Host "--- $($statement.Name)"
    # A read by each side that is not counted, and shows whether the statement can be read at all.
    $warm = @('reference', 'scoot' | ForEach-Object { Invoke-Read $_ $file $main[$_] 0 0 @() })
    if ($warm.Count -ne 2) { Write-Host "SKIPPED: $($statement.Name) was not read by both"; "$($statement.Name)" >> "$work\skipped.txt"; continue }
    if ($warm[0].rows -ne $warm[1].rows) { throw "$($statement.Name): the reference read $($warm[0].rows) rows and scoot $($warm[1].rows)" }
    foreach ($round in 1..$Rounds) {
        $order = if ($round % 2) { 'reference', 'scoot' } else { 'scoot', 'reference' }
        $turn = 0
        foreach ($side in $order) { $turn++; Invoke-Read $side $file $main[$side] $round $turn @() | Out-Null }
    }
    # Outside the ratio: where each side's time goes.
    Invoke-Read reference $file 'text fetched, not written' 1 0 @('-nowrite') | Out-Null
    Invoke-Read reference $file 'XML, not compressed' 1 0 @('-format', 'XML', '-extra', '"Transport Compression=None"') | Out-Null
    Invoke-Read reference $file 'binary, not compressed' 1 0 @('-extra', '"Transport Compression=None"') | Out-Null
    Invoke-Read scoot $file 'client, rows dropped' 1 0 @('-mode', 'client') | Out-Null
    Invoke-Read scoot $file 'client, text written' 1 0 @('-mode', 'client', '-out', "$work\client.tsv") | Out-Null
    Remove-Item "$work\client.tsv" -ErrorAction SilentlyContinue
    Invoke-Read scoot $file 'extract' -1 0 @('-cpuprofile', "$work\$($statement.Name).cpu") | Out-Null
}

$processor = (Get-CimInstance Win32_Processor | Select-Object -First 1).Name
$memory = [int]((Get-CimInstance Win32_ComputerSystem).TotalPhysicalMemory / 1GB)
@{ mode = $Mode; rows = $Rows; rounds = $Rounds; processor = $processor; cores = [Environment]::ProcessorCount; memory_gb = $memory; provider = $provider } |
    ConvertTo-Json -Compress > "$work\machine.json"
