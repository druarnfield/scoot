# Reads each statement of a server mode with scoot's reader in four arms and
# with the reference reader, each read a process of its own, and writes one
# line of JSON for each read to results.jsonl (#550, after #548's).
#
#   0.3.2          the release's own reader (scootread-0.3.2.exe)
#   decode         0.3.2 with the decode stage, nothing asked for
#   xpress         the same, asking for compressed responses
#   xpress-copies  the same, read with the decoder that copies in runs
#
# On a runner (the workflow "SSAS readers") the server is localhost, made by
# scripts/ssas-runner/setup.ps1, and the reference runs as the reader's
# account. With -Server it is another machine: nothing is made or counted
# there, and the reference runs as the account this script runs as, which
# must be the one SCOOT_TEST_SSAS_USER names.
param(
    [Parameter(Mandatory)][ValidateSet('tabular', 'multidimensional')][string]$Mode,
    [int]$Rows = 5000000,
    [int]$Rounds = 5,
    [int]$BesideRounds = 3,     # the DAX statements, reported beside the MDX
    [int]$ReferenceRounds = 3,
    # Where reference.exe, scootread-0.3.2.exe, scootread-decode.exe and compare.exe are.
    [Parameter(Mandatory)][string]$Programs,
    [string]$Server = '',
    [int]$Port = 0,
    [string]$Database = '',
    # The directory of statements under statements\, when it is not the mode's.
    [string]$Statements = '',
    # Only the statements whose file names are like this.
    [string]$Only = '*',
    # Rates in Mbit/s that scoot's sockets are held to, after the unshaped reads.
    [double[]]$Rates = @(),
    [string]$Work = 'C:\scoot-ssas\bench',
    # Start no read after this time of day (the VMs are deallocated at 21:30).
    [string]$NotAfter = '',
    # The reference's reads alone, with one read of scoot's for the values.
    [switch]$ReferenceOnly
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
$remote = $Server -ne ''

New-Item -ItemType Directory -Force $Work | Out-Null
Copy-Item "$Programs\*.exe" $Work
$results = "$Work\results.jsonl"

function New-Credential([string]$User, [string]$Password) {
    [pscredential]::new($User, (ConvertTo-SecureString $Password -AsPlainText -Force))
}

# --- The provider the reference reads through.
$clsid = (Get-ItemProperty 'Registry::HKEY_CLASSES_ROOT\MSOLAP\CLSID' -ErrorAction SilentlyContinue).'(default)'
if (-not $clsid) {
    'MSOLAP is not registered: installing the provider Microsoft publishes'
    Invoke-WebRequest -Uri 'https://go.microsoft.com/fwlink/?linkid=829576' -OutFile "$Work\msolap.msi" -MaximumRetryCount 3 -RetryIntervalSec 5
    $install = Start-Process msiexec -ArgumentList '/i', "$Work\msolap.msi", '/qn', '/norestart' -Wait -PassThru
    if ($install.ExitCode -notin 0, 3010) { throw "the MSOLAP installer ended with $($install.ExitCode)" }
    $clsid = (Get-ItemProperty 'Registry::HKEY_CLASSES_ROOT\MSOLAP\CLSID').'(default)'
}
$dll = (Get-ItemProperty "Registry::HKEY_CLASSES_ROOT\CLSID\$clsid\InprocServer32").'(default)'
$provider = "$((Get-Item $dll).VersionInfo.FileVersion)"
"MSOLAP is $dll, version $provider"

# --- The database.
if (-not $remote) {
    $reader = New-Credential $env:SCOOT_TEST_SSAS_USER $env:SCOOT_TEST_SSAS_PASSWORD
    if ($Mode -eq 'tabular') {
        Copy-Item "$PSScriptRoot\bench-databases.ps1" $Work
        $admin = New-Credential $env:SCOOT_TEST_SSAS_ADMIN_USER $env:SCOOT_TEST_SSAS_ADMIN_PASSWORD
        $process = Start-Process (Get-Process -Id $PID).Path -Credential $admin -WorkingDirectory $Work -Wait -PassThru `
            -RedirectStandardOutput "$Work\db.out" -RedirectStandardError "$Work\db.err" `
            -ArgumentList '-NoProfile', '-NonInteractive', '-File', "$Work\bench-databases.ps1", '-Rows', $Rows, '-Readers', $env:SCOOT_TEST_SSAS_USER
        Get-Content "$Work\db.out", "$Work\db.err"
        if ($process.ExitCode -ne 0) { throw "bench-databases.ps1 failed with exit code $($process.ExitCode)" }
        $source, $where = 'localhost', @('-port', '2383')
        if (-not $Database) { $Database = 'bench' }
    } else {
        $source, $where = 'localhost\SCOOTMD', @('-instance', 'SCOOTMD')
        if (-not $Database) { $Database = 'awmd' }
    }
} else {
    if (-not $Port -or -not $Database) { throw '-Server needs -Port and -Database' }
    $source, $where = "${Server}:$Port", @('-host', $Server, '-port', $Port)
}

function Get-ServerCounters {
    if ($remote) { return @{ cpu = 0.0; ws = 0 } }
    $p = Get-Process msmdsrv
    @{ cpu = ($p | Measure-Object -Sum { $_.TotalProcessorTime.TotalSeconds }).Sum; ws = ($p | Measure-Object -Sum WorkingSet64).Sum }
}

# What the machine's network adapters have received and sent. Loopback is not
# an adapter: on a runner these stay still.
function Get-Adapters {
    $s = Get-NetAdapterStatistics -ErrorAction SilentlyContinue
    @{ received = [long]($s | Measure-Object -Sum ReceivedBytes).Sum; sent = [long]($s | Measure-Object -Sum SentBytes).Sum }
}

$arms = [ordered]@{
    '0.3.2'         = @{ program = 'scootread-0.3.2.exe'; more = @() }
    'decode'        = @{ program = 'scootread-decode.exe'; more = @() }
    'xpress'        = @{ program = 'scootread-decode.exe'; more = @('-compress', 'xpress') }
    'xpress-copies' = @{ program = 'scootread-decode.exe'; more = @('-compress', 'xpress-copies') }
}

function Test-TooLate {
    $NotAfter -and (Get-Date) -gt [datetime]::Today.Add([timespan]::Parse($NotAfter))
}

# One read in a process of its own. It returns the read's line, or nothing
# when the read failed. Arm is 'reference' or one of scoot's; Kind says what
# the read is for: 'counted', 'first' (not counted), or the name of a read
# outside the ratio.
$script:n = 0
function Invoke-Read([string]$Arm, [string]$Statement, [string]$Kind, [int]$Round, [int]$Turn, [string[]]$More, [string]$Out = '') {
    if (Test-TooLate) { Write-Host "NOT STARTED, past ${NotAfter}: $Arm ($Kind)"; return }
    $script:n++
    $json = "$Work\read-$script:n.json"
    $name = Split-Path $Statement -Leaf
    $before, $net = (Get-ServerCounters), (Get-Adapters)
    $at = (Get-Date).ToUniversalTime().ToString('o')
    $watch = [Diagnostics.Stopwatch]::StartNew()
    if ($Arm -eq 'reference') {
        $arguments = @('-server', $source, '-database', $Database, '-statement', $Statement, '-json', $json, '-variant', "`"$Kind`"") + $More
        if ($Out) { $arguments += @('-out', $Out) }
        $start = @{
            FilePath = "$Work\reference.exe"; WorkingDirectory = $Work; PassThru = $true; ArgumentList = $arguments
            RedirectStandardOutput = "$Work\read.out"; RedirectStandardError = "$Work\read-$script:n.err"
        }
        # On a runner, as the account scoot logs in with: the provider logs in as the process's own.
        if (-not $remote) { $start.Credential = $reader }
        # Windows PowerShell loses the exit code of a process it waited for
        # unless the handle was taken first; a read is then judged by its file.
        $process = Start-Process @start
        $null = $process.Handle
        $process.WaitForExit()
        # The read is judged by its result, which the reference writes once
        # the last row has landed; how the process then ended is kept beside it.
        $ended = $process.ExitCode
        $code = [int](-not (Test-Path $json))
        if ($code -ne 0) { Get-Content "$Work\read-$script:n.err" | Select-Object -First 5 | Write-Host }
    } else {
        $language = if ($Statement -like '*.mdx') { 'mdx' } else { 'dax' }
        $arguments = @('-database', $Database, '-statement', $Statement, '-language', $language, '-json', $json, '-variant', $Kind, '-tmp', "$Work\duck") + $where + $arms[$Arm].more + $More
        if ($Out) { $arguments += @('-out', $Out) }
        # Windows PowerShell stops at a program's first line of error output
        # when told to stop at errors.
        $ErrorActionPreference = 'Continue'
        & "$Work\$($arms[$Arm].program)" @arguments 2>&1 | Where-Object { $_ -is [Management.Automation.ErrorRecord] } | Select-Object -First 5 | ForEach-Object { Write-Host $_ }
        $code = $LASTEXITCODE
        $ErrorActionPreference = 'Stop'
    }
    $watch.Stop()
    $after, $netAfter = (Get-ServerCounters), (Get-Adapters)
    if ($code -ne 0 -or -not (Test-Path $json)) {
        Write-Host "FAILED: $Arm ($Kind) of $name, exit code $code"
        "$name $Arm $Kind" | Add-Content -Encoding utf8 "$Work\failed.txt"
        return
    }
    $read = Get-Content $json -Raw | ConvertFrom-Json
    $read | Add-Member -Force -NotePropertyMembers @{
        arm = $Arm; kind = $Kind; mode = $Mode; exit_code = $(if ($Arm -eq 'reference') { $ended } else { 0 }); statement = $name; round = $Round; turn = $Turn; started = $at
        around_s = $watch.Elapsed.TotalSeconds
        server_cpu_s = $after.cpu - $before.cpu; server_ws_before = $before.ws; server_ws_after = $after.ws
        adapter_received = $netAfter.received - $net.received; adapter_sent = $netAfter.sent - $net.sent
    }
    ($read | ConvertTo-Json -Compress) | Add-Content -Encoding utf8 $results
    Write-Host ("{0,-14} {1,-22} {2,-16} round {3,2}: {4,9:n0} rows in {5,7:n2}s" -f $Arm, $Kind, $name, $Round, $read.rows, $read.total_s)
    $read
}

# --- The link, and what the adapters carry when nothing is read.
$idle = Get-Adapters
Start-Sleep -Seconds 60
$idleAfter = Get-Adapters
$link = $null
if ($remote) {
    & "$Work\scootread-decode.exe" -mode link -host $Server -port $Port -json "$Work\link.json" | Out-Null
    if ($LASTEXITCODE -ne 0) { throw "the server does not answer on port $Port" }
    $link = Get-Content "$Work\link.json" -Raw | ConvertFrom-Json
}
$adapters = @(Get-NetAdapter -ErrorAction SilentlyContinue | Where-Object Status -eq 'Up' | ForEach-Object { "$($_.InterfaceDescription), $($_.LinkSpeed)" })
$processor = (Get-CimInstance Win32_Processor | Select-Object -First 1).Name
$memory = [int]((Get-CimInstance Win32_ComputerSystem).TotalPhysicalMemory / 1GB)
@{
    mode = $Mode; rows = $Rows; rounds = $Rounds; beside_rounds = $BesideRounds; reference_rounds = $ReferenceRounds
    processor = $processor; cores = [Environment]::ProcessorCount; memory_gb = $memory; provider = $provider
    remote = $remote; database = $Database; adapters = $adapters
    idle_received_a_minute = $idleAfter.received - $idle.received; idle_sent_a_minute = $idleAfter.sent - $idle.sent
    connect_rtt_ms = $link.connect_rtt_ms; connect_rtt_min_ms = $link.connect_rtt_min_ms
} | ConvertTo-Json -Compress | Set-Content -Encoding utf8 "$Work\machine.json"

$armNames = @($arms.Keys)
$valueArms = if ($ReferenceOnly) { @('0.3.2') } else { $armNames }
if (-not $Statements) { $Statements = $Mode }
foreach ($statement in Get-ChildItem "$PSScriptRoot\statements\$Statements" | Where-Object Name -like $Only | Sort-Object Name) {
    $file = "$Work\$($statement.Name)"
    Copy-Item $statement.FullName $file
    $short = $statement.Name
    Write-Host "--- $short"
    $counted = if ($short -like '*.mdx') { $Rounds } else { $BesideRounds }

    # The values, before any time is taken: each arm's rows as text, which
    # must be the same file, and the reference's rows beside them.
    $texts = @{}
    foreach ($arm in $valueArms) {
        $r = Invoke-Read $arm $file 'values, as text' 0 0 @('-mode', 'client', '-digest') "$Work\$arm.tsv"
        if ($r) { $texts[$arm] = $r }
    }
    if ($texts.Count -ne $valueArms.Count) { Write-Host "SKIPPED: $short was not read by every arm"; "$short" | Add-Content -Encoding utf8 "$Work\skipped.txt"; continue }
    $digests = @($texts.Values | ForEach-Object { $_.digest } | Sort-Object -Unique)
    $verdict = @{ statement = $short; mode = $Mode; rows = $texts['0.3.2'].rows; arms_agree = ($digests.Count -eq 1) }
    if ($digests.Count -ne 1) { Write-Host "VALUES DIFFER between scoot's arms on $short" }
    $reference = Invoke-Read reference $file 'first' 0 0 @() "$Work\reference.tsv"
    if ($reference) {
        & "$Work\compare.exe" -reference "$Work\reference.tsv" -scoot "$Work\0.3.2.tsv" -json "$Work\compare.json" | Write-Host
        $verdict.reference = Get-Content "$Work\compare.json" -Raw | ConvertFrom-Json
    }
    ($verdict | ConvertTo-Json -Compress -Depth 5) | Add-Content -Encoding utf8 "$Work\values.jsonl"
    Remove-Item "$Work\*.tsv" -ErrorAction SilentlyContinue

    if (-not $ReferenceOnly) {
    # The extract stage, not counted: its rows by DuckDB's own digest.
    $extracts = @($armNames | ForEach-Object { Invoke-Read $_ $file 'first' 0 0 @('-digest') })
    if (@($extracts | ForEach-Object { $_.digest } | Sort-Object -Unique).Count -ne 1) { Write-Host "EXTRACT TABLES DIFFER between scoot's arms on $short" }

    # The counted rounds: the arms in an order that moves on by one each round.
    foreach ($round in 1..$counted) {
        $turn = 0
        foreach ($i in 0..($armNames.Count - 1)) {
            $turn++
            Invoke-Read $armNames[($i + $round - 1) % $armNames.Count] $file 'counted' $round $turn @() | Out-Null
        }
    }
    }
    # The reference, after scoot's rounds: as the older tool read, its file written.
    if ($reference) {
        # A DAX table takes the reference minutes a read: one, and no more.
        $mdx = $short -like '*.mdx'
        foreach ($round in 1..$(if ($mdx) { $ReferenceRounds } else { 1 })) {
            Invoke-Read reference $file 'counted' $round 1 @() "$Work\reference.tsv" | Out-Null
            Remove-Item "$Work\reference.tsv" -ErrorAction SilentlyContinue
        }
        # Where its time goes: the same bytes without compression, and text XML.
        if ($mdx) {
            Invoke-Read reference $file 'binary, not compressed' 1 0 @('-extra', '"Transport Compression=None"') | Out-Null
            Invoke-Read reference $file 'XML, compressed' 1 0 @('-format', 'XML') | Out-Null
            Invoke-Read reference $file 'XML, not compressed' 1 0 @('-format', 'XML', '-extra', '"Transport Compression=None"') | Out-Null
        }
    }
    if ($ReferenceOnly) { continue }
    # Outside the ratio: the client alone, and where the CPU goes.
    foreach ($arm in '0.3.2', 'xpress', 'xpress-copies') {
        Invoke-Read $arm $file 'client, rows dropped' 1 0 @('-mode', 'client') | Out-Null
    }
    foreach ($arm in 'decode', 'xpress', 'xpress-copies') {
        Invoke-Read $arm $file 'profiled' -1 0 @('-cpuprofile', "$Work\$short.$arm.cpu") | Out-Null
    }
    # Held to a rate: one read that is not counted, then two.
    foreach ($rate in $Rates) {
        foreach ($round in 0..2) {
            foreach ($arm in '0.3.2', 'xpress', 'xpress-copies') {
                Invoke-Read $arm $file "at $rate Mbit/s" $round ([int]($round -gt 0)) @('-rate', $rate) | Out-Null
            }
        }
    }
}
if (Test-TooLate) { "stopped early: no read was started after $NotAfter" | Tee-Object -FilePath "$Work\stopped.txt" }
