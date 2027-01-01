# The short speed comparison of #578: the four floor statements of #551 with
# rows landed in the extract table by scoot at the 0.3.2 release, by this
# branch asking for compressed text, and by this branch asking for compressed
# binary XML; beside them the binary reader with rows dropped, and Microsoft's
# native provider read through OLE DB, every cell reached and dropped. A
# process a read, one read not counted, then the counted rounds with the arms
# moving on by one. Then the long DAX table once by each, for memory.
param(
    [Parameter(Mandatory)][ValidateSet('tabular', 'multidimensional')][string]$Mode,
    [int]$Rounds = 5
)
. "$PSScriptRoot\common.ps1"
$Work = "$Native\bench"
New-Item -ItemType Directory -Force $Work | Out-Null
$results = "$Work\results.jsonl"
$port = Get-ServerPort
if ((Get-ServerCpu) -le 0) { throw "the server's CPU cannot be read: nothing is timed without it" }

$statements = if ($Mode -eq 'tabular') {
    @{ database = 'bench'; file = 'tabular\1-grid.mdx' }, @{ database = 'bench'; file = 'tabular\3-sparse.mdx' }
} else {
    @{ database = 'benchmd'; file = 'benchmd\1-dense.mdx' }, @{ database = 'benchmd'; file = 'benchmd\2-sparse.mdx' }
}
$long = if ($Mode -eq 'tabular') { @{ database = 'bench'; file = 'tabular\5-fact.dax' } } else { $null }

$arms = [ordered]@{
    '0.3.2 landed'       = @{ land = 'scootland-0.3.2.exe'; more = @() }
    'xpress landed'      = @{ land = 'scootland-decode.exe'; more = @('-reply', 'xpress') }
    'sx-xpress landed'   = @{ land = 'scootland-decode.exe'; more = @('-reply', 'sx-xpress') }
    'sx-xpress dropped'  = @{ read = 'scootread-decode.exe'; more = @('-compress', 'sx-xpress-copies') }
    'msolap-ado'         = @{ runtime = 'net48'; provider = 'ado' }
    'msolap-net48'       = @{ runtime = 'net48'; provider = 'oledb' }
}

$script:n = 0
function Invoke-Read([string]$Arm, $Statement, [string]$Kind, [int]$Round, [int]$Turn, [string[]]$More = @()) {
    $script:n++
    $json = "$Work\read-$script:n.json"
    $spec = $arms[$Arm]
    $before = Get-ServerCpu
    $at = (Get-Date).ToUniversalTime().ToString('o')
    $watch = [Diagnostics.Stopwatch]::StartNew()
    $ErrorActionPreference = 'Continue'
    if ($spec.runtime) {
        $connection = "Provider=MSOLAP;Data Source=localhost:$port;Initial Catalog=$($Statement.database)"
        $code = Invoke-As $Reader $spec.runtime (@('read', '-provider', $spec.provider, '-connection', $connection, '-statement', $Statement.path, '-json', $json, '-variant', $Kind) + $More) "$Work\read.out" "$Work\read-$script:n.err"
        if ($code -ne 0) { Get-Content "$Work\read-$script:n.err" | Select-Object -First 5 | Write-Host }
    } elseif ($spec.land) {
        $arguments = @('-host', 'localhost', '-port', $port, '-database', $Statement.database, '-statement', $Statement.path, '-json', $json, '-variant', $Kind, '-tmp', "$Work\duck") + $spec.more + $More
        & "$Root\programs\$($spec.land)" @arguments 2>&1 | Where-Object { $_ -is [Management.Automation.ErrorRecord] } | Select-Object -First 5 | ForEach-Object { Write-Host $_ }
        $code = $LASTEXITCODE
    } else {
        $arguments = @('-mode', 'client', '-host', 'localhost', '-port', $port, '-database', $Statement.database, '-statement', $Statement.path, '-json', $json, '-variant', $Kind) + $spec.more + $More
        & "$Root\programs\$($spec.read)" @arguments 2>&1 | Where-Object { $_ -is [Management.Automation.ErrorRecord] } | Select-Object -First 5 | ForEach-Object { Write-Host $_ }
        $code = $LASTEXITCODE
    }
    $ErrorActionPreference = 'Stop'
    $watch.Stop()
    $after = Get-ServerCpu
    if ($code -ne 0 -or -not (Test-Path $json)) {
        Write-Host "FAILED: $Arm ($Kind) of $($Statement.name), exit code $code"
        "$($Statement.name) $Arm $Kind" | Add-Content -Encoding utf8 "$Work\failed.txt"
        return
    }
    $read = Get-Content $json -Raw | ConvertFrom-Json
    $read | Add-Member -Force -NotePropertyMembers @{
        arm = $Arm; kind = $Kind; mode = $Mode; statement = $Statement.name; database = $Statement.database; round = $Round; turn = $Turn; started = $at
        around_s = $watch.Elapsed.TotalSeconds; server_cpu_s = $after - $before
    }
    ($read | ConvertTo-Json -Compress) | Add-Content -Encoding utf8 $results
    Write-Host ("{0,-18} {1,-8} {2,-22} round {3,2}: {4,9:n0} rows in {5,7:n2}s, server {6,6:n2}s, peak {7,6:n0} MiB" -f $Arm, $Kind, $Statement.name, $Round, $read.rows, $read.total_s, $read.server_cpu_s, ($read.peak_working_set / 1MB))
    $read
}

@{
    mode = $Mode; rounds = $Rounds; processor = (Get-CimInstance Win32_Processor | Select-Object -First 1).Name; cores = [Environment]::ProcessorCount
    memory_gb = [int]((Get-CimInstance Win32_ComputerSystem).TotalPhysicalMemory / 1GB); port = $port; run = $env:GITHUB_RUN_ID; commit = $env:GITHUB_SHA
    provider = (Get-Content "$Native\provider.txt" -ErrorAction SilentlyContinue | Select-Object -Last 1)
} | ConvertTo-Json -Compress | Set-Content -Encoding utf8 "$Work\machine.json"

function Set-Statement($Statement) {
    $source = Get-Item "$PSScriptRoot\..\_readers\statements\$($Statement.file)"
    Copy-Item $source.FullName "$Work\$($source.Name)"
    $Statement.path, $Statement.name = "$Work\$($source.Name)", "$($Statement.database): $($source.Name)"
}

$armNames = @($arms.Keys)
foreach ($statement in $statements) {
    Set-Statement $statement
    Write-Host "--- $($statement.name)"
    # Not counted: a read by each arm; the landed ones sum up their rows, which must be the same rows.
    $first = @($armNames | ForEach-Object { Invoke-Read $_ $statement 'first' 0 0 $(if ($arms[$_].land) { @('-digest') } else { @() }) })
    $digests = @($first | Where-Object { $_.digest } | ForEach-Object digest | Sort-Object -Unique)
    if ($digests.Count -ne 1) { Write-Host "THE LANDED ROWS DIFFER on $($statement.name): $($digests -join ' | ')"; "$($statement.name): landed digests $($digests -join ' | ')" | Add-Content -Encoding utf8 "$Work\failed.txt" }
    if (@($first | ForEach-Object rows | Sort-Object -Unique).Count -ne 1) { "$($statement.name): rows differ" | Add-Content -Encoding utf8 "$Work\failed.txt" }
    foreach ($round in 1..$Rounds) {
        $turn = 0
        foreach ($i in 0..($armNames.Count - 1)) {
            $turn++
            Invoke-Read $armNames[($i + $round - 1) % $armNames.Count] $statement 'counted' $round $turn | Out-Null
        }
    }
}
# What the provider sends with a statement and scoot does not (seen on the
# wire, run 53143320092), tried on scoot one at a time: three reads after one
# not counted, beside scoot without, rows dropped, in both compressed formats.
$properties = [ordered]@{
    'none'                           = ''
    'DbpropMsmdOptimizeResponse 9'   = '<DbpropMsmdOptimizeResponse>9</DbpropMsmdOptimizeResponse>'
    'DbpropMsmdOptimizeResponse 1'   = '<DbpropMsmdOptimizeResponse>1</DbpropMsmdOptimizeResponse>'
    'DbpropMsmdFlattened2 false'     = '<DbpropMsmdFlattened2>false</DbpropMsmdFlattened2>'
    'DbpropMsmdFlattened2 true'      = '<DbpropMsmdFlattened2>true</DbpropMsmdFlattened2>'
    'Timeout 30'                     = '<Timeout>30</Timeout>'
    'all four the provider sends'    = '<Timeout>30</Timeout><Content>SchemaData</Content><DbpropMsmdFlattened2>false</DbpropMsmdFlattened2><DbpropMsmdOptimizeResponse>9</DbpropMsmdOptimizeResponse>'
}
$arms['xpress dropped'] = @{ read = 'scootread-decode.exe'; more = @('-compress', 'xpress-copies') }
foreach ($statement in $statements) {
    foreach ($round in 0..3) {
        foreach ($arm in 'sx-xpress dropped', 'xpress dropped') {
            foreach ($name in $properties.Keys) {
                $more = if ($properties[$name]) { @('-properties', $properties[$name]) } else { @() }
                Invoke-Read $arm $statement "property: $name" $round 0 $more | Out-Null
            }
        }
    }
}
# A long result, for memory: the 5,000,000-row DAX table read whole, once by each arm.
if ($long) {
    Set-Statement $long
    Write-Host "--- $($long.name), once each, for memory"
    foreach ($name in $armNames) { Invoke-Read $name $long 'memory' 1 0 | Out-Null }
}
