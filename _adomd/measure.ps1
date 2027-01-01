# Reads each statement of a server mode with Microsoft's .NET driver on two
# runtimes and with scoot's reader in four arms, each read a process of its
# own, rows dropped, and writes a line of JSON a read to results.jsonl
# (#573, by the method of #550 and #572).
#
#   0.3.2        the release's own reader, text XML
#   xpress       this branch's reader asking for compressed text XML
#   sx           the throwaway binary XML reader of #572
#   sx-xpress    the same, compressed
#   adomd-net8   ADOMD.NET on .NET 8, as it comes
#   adomd-net48  ADOMD.NET on .NET Framework 4.8, as it comes
param(
    [Parameter(Mandatory)][ValidateSet('tabular', 'multidimensional')][string]$Mode,
    [int]$Rounds = 5,
    [int]$BesideRounds = 3,
    # Properties scoot sends beyond its own, each read beside scoot without: "name=<Elements/>".
    # The default is what the wire showed the driver sending with a statement (run 53124181034).
    [string[]]$Properties = @(
        'Content=<Content>SchemaData</Content>',
        'LocaleIdentifier=<LocaleIdentifier>127</LocaleIdentifier>',
        'the three activity IDs=<DbpropMsmdActivityID>bd745787-0151-476e-a81b-8e2098cd39fc</DbpropMsmdActivityID><DbpropMsmdRequestID>91658c05-2a41-40d5-bc71-3a9652523552</DbpropMsmdRequestID><DbpropMsmdCurrentActivityID>bd745787-0151-476e-a81b-8e2098cd39fc</DbpropMsmdCurrentActivityID>',
        'all the driver sends=<LocaleIdentifier>127</LocaleIdentifier><Content>SchemaData</Content><DbpropMsmdActivityID>bd745787-0151-476e-a81b-8e2098cd39fc</DbpropMsmdActivityID><DbpropMsmdRequestID>91658c05-2a41-40d5-bc71-3a9652523552</DbpropMsmdRequestID><DbpropMsmdCurrentActivityID>bd745787-0151-476e-a81b-8e2098cd39fc</DbpropMsmdCurrentActivityID>'
    ),
    # Connection-string settings of the driver read beside it as it comes.
    [string[]]$DriverSettings = @('Protocol Format=XML', 'Transport Compression=None', 'Protocol Format=XML;Transport Compression=None'),
    [string]$Only = '*'
)
. "$PSScriptRoot\common.ps1"
$Work = "$Root\bench"
New-Item -ItemType Directory -Force $Work | Out-Null
$results = "$Work\results.jsonl"
$port = Get-ServerPort
"the server listens on $port"
if ((Get-ServerCpu) -le 0) { throw "the server's CPU cannot be read: nothing is timed without it" }

$statements = if ($Mode -eq 'tabular') {
    @{ database = 'bench'; file = 'tabular\1-grid.mdx' }, @{ database = 'bench'; file = 'tabular\3-sparse.mdx' },
    @{ database = 'bench'; file = 'tabular\5-fact.dax' }, @{ database = 'bench'; file = 'tabular\6-wide.dax' }
} else {
    @{ database = 'benchmd'; file = 'benchmd\1-dense.mdx' }, @{ database = 'benchmd'; file = 'benchmd\2-sparse.mdx' },
    @{ database = 'awmd'; file = 'multidimensional\1-sales.mdx' }, @{ database = 'awmd'; file = 'multidimensional\2-sparse.mdx' },
    @{ database = 'awmd'; file = 'multidimensional\5-customers.dax' }
}

$arms = [ordered]@{
    '0.3.2'       = @{ program = 'scootread-0.3.2.exe'; more = @() }
    'xpress'      = @{ program = 'scootread-decode.exe'; more = @('-compress', 'xpress-copies') }
    'sx'          = @{ program = 'scootread-decode.exe'; more = @('-compress', 'sx') }
    'sx-xpress'   = @{ program = 'scootread-decode.exe'; more = @('-compress', 'sx-xpress-copies') }
    'adomd-net8'  = @{ runtime = 'net8' }
    'adomd-net48' = @{ runtime = 'net48' }
}

# One read in a process of its own; its line, or nothing when it failed.
$script:n = 0
function Invoke-Read([string]$Arm, $Statement, [string]$Kind, [int]$Round, [int]$Turn, [string[]]$More = @(), [string]$Setting = '', [switch]$Relay) {
    $script:n++
    $json = "$Work\read-$script:n.json"
    $usePort = $port
    $relayProcess = $null
    if ($Relay) { $relayProcess = Start-Relay $port -Totals "$Work\relay.jsonl"; $usePort = $RelayPort }
    $before = Get-ServerCpu
    $at = (Get-Date).ToUniversalTime().ToString('o')
    $watch = [Diagnostics.Stopwatch]::StartNew()
    if ($arms[$Arm].runtime) {
        $connection = "Data Source=localhost:$usePort;Catalog=$($Statement.database)"
        if ($Setting) { $connection += ";$Setting" }
        $code = Invoke-Adomd $arms[$Arm].runtime (@('read', '-connection', $connection, '-statement', $Statement.path, '-json', $json, '-variant', $Kind) + $More) "$Work\read.out" "$Work\read-$script:n.err"
        if ($code -ne 0) { Get-Content "$Work\read-$script:n.err" | Select-Object -First 5 | Write-Host }
    } else {
        $arguments = @('-mode', 'client', '-host', 'localhost', '-port', $usePort, '-database', $Statement.database, '-statement', $Statement.path, '-json', $json, '-variant', $Kind) + $arms[$Arm].more + $More
        & "$Root\programs\$($arms[$Arm].program)" @arguments 2>&1 | Where-Object { $_ -is [Management.Automation.ErrorRecord] } | Select-Object -First 5 | ForEach-Object { Write-Host $_ }
        $code = $LASTEXITCODE
    }
    $watch.Stop()
    $after = Get-ServerCpu
    $carried = $null
    if ($Relay) {
        Stop-Relay $relayProcess
        $carried = @(Get-Content "$Work\relay.jsonl" -ErrorAction SilentlyContinue | ForEach-Object { $_ | ConvertFrom-Json })
    }
    if ($code -ne 0 -or -not (Test-Path $json)) {
        Write-Host "FAILED: $Arm ($Kind) of $($Statement.name), exit code $code"
        "$($Statement.name) $Arm $Kind" | Add-Content -Encoding utf8 "$Work\failed.txt"
        return
    }
    $read = Get-Content $json -Raw | ConvertFrom-Json
    $read | Add-Member -Force -NotePropertyMembers @{
        arm = $Arm; kind = $Kind; mode = $Mode; statement = $Statement.name; database = $Statement.database; round = $Round; turn = $Turn; started = $at
        setting = $Setting; around_s = $watch.Elapsed.TotalSeconds; server_cpu_s = $after - $before
    }
    if ($Relay) {
        $read | Add-Member -Force -NotePropertyMembers @{
            relay_connections = $carried.Count
            relay_to_client = [long]($carried | Measure-Object -Sum to_client_bytes).Sum
            relay_to_server = [long]($carried | Measure-Object -Sum to_server_bytes).Sum
        }
    }
    ($read | ConvertTo-Json -Compress) | Add-Content -Encoding utf8 $results
    Write-Host ("{0,-12} {1,-28} {2,-14} round {3,2}: {4,9:n0} rows in {5,7:n2}s, server {6,6:n2}s" -f $Arm, $Kind, $Statement.name, $Round, $read.rows, $read.total_s, $read.server_cpu_s)
    $read
}

$processor = (Get-CimInstance Win32_Processor | Select-Object -First 1).Name
@{
    mode = $Mode; rounds = $Rounds; beside_rounds = $BesideRounds; processor = $processor; cores = [Environment]::ProcessorCount
    memory_gb = [int]((Get-CimInstance Win32_ComputerSystem).TotalPhysicalMemory / 1GB); port = $port
    run = $env:GITHUB_RUN_ID; commit = $env:GITHUB_SHA
} | ConvertTo-Json -Compress | Set-Content -Encoding utf8 "$Work\machine.json"

$armNames = @($arms.Keys)
foreach ($statement in $statements) {
    $source = Get-Item "$PSScriptRoot\..\_readers\statements\$($statement.file)"
    if ($source.Name -notlike $Only) { continue }
    Copy-Item $source.FullName "$Work\$($source.Name)"
    # Two databases have a statement of the same file name.
    $statement.path, $statement.name = "$Work\$($source.Name)", "$($statement.database): $($source.Name)"
    Write-Host "--- $($statement.name) of $($statement.database)"
    $mdx = $statement.name -like '*.mdx'
    $counted = if ($mdx) { $Rounds } else { $BesideRounds }

    # Not counted: a read by each arm, whose rows must number the same.
    $first = @($armNames | ForEach-Object { Invoke-Read $_ $statement 'first' 0 0 })
    if ($first.Count -ne $armNames.Count) { Write-Host "SKIPPED: $($statement.name) was not read by every arm"; $statement.name | Add-Content -Encoding utf8 "$Work\skipped.txt"; continue }
    if (@($first | ForEach-Object rows | Sort-Object -Unique).Count -ne 1) { Write-Host "ROWS DIFFER between the arms on $($statement.name)"; "$($statement.name): rows differ" | Add-Content -Encoding utf8 "$Work\failed.txt" }

    # The counted rounds: the arms in an order that moves on by one each round.
    foreach ($round in 1..$counted) {
        $turn = 0
        foreach ($i in 0..($armNames.Count - 1)) {
            $turn++
            Invoke-Read $armNames[($i + $round - 1) % $armNames.Count] $statement 'counted' $round $turn | Out-Null
        }
    }

    # Outside the ratio. A second read in the same process: what the first paid to load and compile.
    foreach ($arm in 'adomd-net8', 'adomd-net48') { Invoke-Read $arm $statement 'twice in a process' 1 0 @('-again') | Out-Null }
    # The driver's own settings.
    foreach ($round in 1..$(if ($mdx) { 3 } else { 1 })) {
        foreach ($setting in $DriverSettings) { Invoke-Read 'adomd-net8' $statement 'setting' $round 0 @() $setting | Out-Null }
    }
    # What printing costs the binary reader: each cell of a column with no
    # declared type given a printed text as well, as the text reader keeps
    # the server's. Turn about with the arm as it is, after one not counted.
    if ($mdx) {
        foreach ($round in 0..3) {
            Invoke-Read 'sx-xpress' $statement 'undeclared cells: not printed' $round 0 | Out-Null
            Invoke-Read 'sx-xpress' $statement 'undeclared cells: printed' $round 0 @('-compress', 'sx-xpress-copies-printed') | Out-Null
        }
    }
    # Bytes, through the relay, which counts and keeps nothing.
    foreach ($arm in $armNames) { Invoke-Read $arm $statement 'through the relay' 1 0 -Relay | Out-Null }
    # Properties scoot does not send today, one at a time, beside scoot without.
    if ($Properties.Count -gt 0 -and $mdx) {
        foreach ($round in 0..3) {
            foreach ($arm in 'xpress', 'sx-xpress') {
                Invoke-Read $arm $statement 'property: none' $round 0 | Out-Null
                foreach ($property in $Properties) {
                    $name, $elements = $property -split '=', 2
                    Invoke-Read $arm $statement "property: $name" $round 0 @('-properties', $elements) | Out-Null
                }
            }
        }
    }
}
