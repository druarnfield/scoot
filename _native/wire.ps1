# The wire of #578: Microsoft's native provider (MSOLAP, through OLE DB)
# behind the relay of #573, every byte kept. First with the server as
# installed, where the stream is sealed and only the records can be read;
# then with the one setting #573 changed (RequiredProtectionLevel 0) and the
# provider asked for less protection, where the messages can be read too.
param([Parameter(Mandatory)][ValidateSet('tabular', 'multidimensional')][string]$Mode)
. "$PSScriptRoot\common.ps1"
$wire = "$Root\wire"
New-Item -ItemType Directory -Force $wire | Out-Null
$notes = "$wire\protection.md"
function Note([string]$Line) { $Line | Tee-Object -FilePath $notes -Append | Write-Host }

$small = if ($Mode -eq 'tabular') { 'scoot' } else { 'awmd' }
$large = if ($Mode -eq 'tabular') { 'bench' } else { 'benchmd' }
$long = if ($Mode -eq 'tabular') { "$PSScriptRoot\..\_readers\statements\tabular\1-grid.mdx" } else { "$PSScriptRoot\..\_readers\statements\benchmd\1-dense.mdx" }
$types = "$Native\statements"
$script:port = Get-ServerPort

# One scenario of the provider through the relay, its bytes kept under wire\<name>.
function Invoke-Wire([string]$Name, [string]$Runtime, [string]$Scenario, [string]$Database, [string]$Setting = '', [string]$Statement = '', [string[]]$More = @()) {
    $dir = "$wire\$Name"
    $relay = Start-Relay $script:port -Dir $dir
    $connection = "Provider=MSOLAP;Data Source=127.0.0.1:$RelayPort;Initial Catalog=$Database" + $(if ($Setting) { ";$Setting" } else { '' })
    $arguments = @('wire', '-provider', 'oledb', '-connection', $connection, '-scenario', $Scenario) + $More
    if ($Statement) { $arguments += @('-statement', $Statement) }
    $before = Get-ServerCpu
    $code = Invoke-As $Reader $Runtime $arguments "$dir\client.txt" "$dir\client.err"
    Start-Sleep -Seconds 1
    $cpu = (Get-ServerCpu) - $before
    Stop-Relay $relay
    "the native provider on $Runtime; scenario $Scenario; database $Database; setting '$Setting'; statement $(if ($Statement) { Split-Path $Statement -Leaf }); more $More; exit code $code; server's CPU until a second after the client ended $([math]::Round($cpu, 2)) s" | Set-Content "$dir\about.txt"
    $t = @(Get-Content "$dir\totals.jsonl" -ErrorAction SilentlyContinue | ForEach-Object { $_ | ConvertFrom-Json })
    Write-Host ("{0,-46} exit {1}, {2} connections, {3,10:n0} bytes to the server, {4,12:n0} to the client" -f $Name, $code, $t.Count, [long]($t | Measure-Object -Sum to_server_bytes).Sum, [long]($t | Measure-Object -Sum to_client_bytes).Sum)
    $code
}

# --- The levels of protection the provider can be asked for, under both spellings of the property.
$levels = [ordered]@{
    'default' = ''; 'integrity' = 'ProtectionLevel=PktIntegrity'; 'integrity-spaced' = 'Protection Level=Pkt Integrity'
    'connect' = 'ProtectionLevel=Connect'; 'connect-spaced' = 'Protection Level=Connect'
}
function Test-Levels([string]$Prefix) {
    $took = @()
    foreach ($level in $levels.Keys) {
        $name = "$Prefix-$level"
        $code = Invoke-Wire $name net48 reader $small $levels[$level] "$types\mdx-types.statement"
        $said = (Get-Content "$wire\$name\client.txt" -ErrorAction SilentlyContinue | Where-Object { $_ -match 'failed' } | Select-Object -First 1)
        Note "- ``$($levels[$level])`` (nothing, when empty): exit code $code. $said"
        if ($code -eq 0 -and $level -ne 'default') { $took += $level }
    }
    $took
}
Note "# Protection, the native provider, $Mode"
Note ''
Note (Get-Content "$Native\provider.txt" -ErrorAction SilentlyContinue | Select-Object -Last 1)
Note ''
Note 'With the server as installed (`RequiredProtectionLevel` 1), the provider asked for each level in its connection string:'
Note ''
Test-Levels 'a' | Out-Null
# Sealed, on the untouched server: what can be compared without reading.
Invoke-Wire 'a-default-long' net48 reader $large '' $long | Out-Null
Invoke-Wire 'a-default-cancel-mid' net48 cancel $large '' $long @('-after', '4000') | Out-Null
Invoke-Wire 'a-default-open-close' net48 open-close $small '' | Out-Null

$script:port = Edit-Server { "RequiredProtectionLevel was $(Set-Ini 'Security\DataProtection\RequiredProtectionLevel' '0')" }
Note ''
Note "``Security\DataProtection\RequiredProtectionLevel`` in ``$(Get-Ini)`` is set to ``0`` and the service restarted (it listens on $script:port); nothing else is changed. Then:"
Note ''
$took = @(Test-Levels 'b')
Invoke-Wire 'b-default-long' net48 reader $large '' $long | Out-Null
Invoke-Wire 'b-default-cancel-mid' net48 cancel $large '' $long @('-after', '4000') | Out-Null
Invoke-Wire 'b-default-open-close' net48 open-close $small '' | Out-Null
Note ''
Note "Taken by the server below the default: $($took -join ', ')."
$readable = @(@($took | Where-Object { $_ -like 'connect*' } | Select-Object -First 1) + @($took | Where-Object { $_ -like 'integrity*' } | Select-Object -First 1) | Where-Object { $_ })
if ($readable.Count -eq 0) { Write-Host 'NO LEVEL BELOW THE DEFAULT WAS TAKEN'; exit 0 }

foreach ($level in $readable) {
    $setting = $levels[$level]
    $p = $level -replace '-spaced', ''
    foreach ($runtime in $(if ($level -eq $readable[0]) { 'net48', 'net8' } else { @('net48') })) {
        $q = "$p-$runtime"
        Invoke-Wire "$q-open-close" $runtime open-close $small $setting | Out-Null
        Invoke-Wire "$q-mdx-types" $runtime reader $small $setting "$types\mdx-types.statement" | Out-Null
        Invoke-Wire "$q-dax-types" $runtime reader $small $setting "$types\dax-types.statement" | Out-Null
        Invoke-Wire "$q-mdx-twice" $runtime reader-twice $small $setting "$types\mdx-types.statement" | Out-Null
        Invoke-Wire "$q-long" $runtime reader $large $setting $long | Out-Null
        Invoke-Wire "$q-cancel-mid" $runtime cancel $large $setting $long @('-after', '4000') | Out-Null
        if ($runtime -ne 'net48') { continue }
        Invoke-Wire "$q-mdx-empty" $runtime reader $small $setting "$types\mdx-empty.statement" | Out-Null
        Invoke-Wire "$q-schema" $runtime schema $small $setting | Out-Null
        Invoke-Wire "$q-mdx-fault" $runtime reader $small $setting "$types\mdx-fault.statement" | Out-Null
        Invoke-Wire "$q-dax-fault" $runtime reader $small $setting "$types\dax-fault.statement" | Out-Null
        Invoke-Wire "$q-dax-late-fault" $runtime reader $small $setting "$types\dax-late-fault.statement" | Out-Null
        Invoke-Wire "$q-cancel-early" $runtime cancel $large $setting $long @('-after', '300') | Out-Null
        Invoke-Wire "$q-close-halfway" $runtime close-halfway $large $setting $long | Out-Null
        Invoke-Wire "$q-timeout" $runtime timeout $large $setting $long @('-after', '2') | Out-Null
    }
}

# --- Protocol Format and Transport Compression, each way, at the first readable level.
$setting = $levels[$readable[0]]
foreach ($format in '', 'XML', 'Binary') {
    foreach ($compression in '', 'None', 'Compressed') {
        $more = @($(if ($format) { "Protocol Format=$format" }), $(if ($compression) { "Transport Compression=$compression" })) | Where-Object { $_ }
        $name = "format-$(if ($format) { $format.ToLower() } else { 'unset' })-compression-$(if ($compression) { $compression.ToLower() } else { 'unset' })"
        Invoke-Wire "$name-mdx-types" net48 reader $small (@($setting) + $more -join ';') "$types\mdx-types.statement" | Out-Null
    }
}
Invoke-Wire 'format-binary-compression-none-long' net48 reader $large "$setting;Protocol Format=Binary;Transport Compression=None" $long | Out-Null

# --- Every type statement through the relay, so that the bytes the provider
# was sent can be read by scoot's decoder and set beside what it handed over.
$dir = "$wire\values-msolap"
$relay = Start-Relay $script:port -Dir $dir
$code = Invoke-As $Reader net48 @('values', '-provider', 'oledb', '-connection', "Provider=MSOLAP;Data Source=127.0.0.1:$RelayPort;$setting", '-catalog', $small, '-dir', $types, '-out', "$dir\msolap-through-relay.jsonl", '-reading', 'msolap-through-relay') "$dir\client.txt" "$dir\client.err"
Stop-Relay $relay
"the native provider on net48 reading every type statement in the order of their file names, a connection each; setting '$setting'; exit code $code" | Set-Content "$dir\about.txt"
"values through the relay: exit code $code"

# --- The provider through ADO, as the older tools called it: one capture.
$dir = "$wire\ado-mdx-types"
New-Item -ItemType Directory -Force $dir | Out-Null
@"
`$c = New-Object -ComObject ADODB.Connection
`$c.Open('Provider=MSOLAP;Data Source=127.0.0.1:$RelayPort;Initial Catalog=$small;$setting')
`$rs = `$c.Execute([IO.File]::ReadAllText('$types\mdx-types.statement'))
"fields: `$(`$rs.Fields.Count)"
`$text = `$rs.GetString(2, 25000, "``t", "``n", '')
"text of `$(`$text.Length) characters"
`$rs.Close(); `$c.Close()
"@ | Set-Content "$dir\ado.ps1"
$relay = Start-Relay $script:port -Dir $dir
$process = Start-Process powershell.exe -Credential $Reader -WorkingDirectory $Root -Wait -PassThru -RedirectStandardOutput "$dir\client.txt" -RedirectStandardError "$dir\client.err" -ArgumentList '-NoProfile', '-NonInteractive', '-File', "$dir\ado.ps1"
Stop-Relay $relay
"the native provider through ADO (ADODB.Connection) from Windows PowerShell; the MDX type statement; setting '$setting'; exit code $($process.ExitCode)" | Set-Content "$dir\about.txt"

# --- The provider's times with protection as it comes and turned down, no relay between.
$timings = "$wire\protection-timings.jsonl"
foreach ($round in 0..3) {
    foreach ($level in @('default') + $readable) {
        $connection = "Provider=MSOLAP;Data Source=localhost:$script:port;Initial Catalog=$large" + $(if ($levels[$level]) { ";$($levels[$level])" } else { '' })
        $before = Get-ServerCpu
        $code = Invoke-As $Reader net48 @('read', '-provider', 'oledb', '-connection', $connection, '-statement', $long, '-json', "$wire\timing.json", '-variant', $level) "$wire\timing.out" "$wire\timing.err"
        $cpu = (Get-ServerCpu) - $before
        if ($code -ne 0) { Write-Host "FAILED: timing at $level"; continue }
        $read = Get-Content "$wire\timing.json" -Raw | ConvertFrom-Json
        $read | Add-Member -Force -NotePropertyMembers @{ level = $level; round = $round; mode = $Mode; server_cpu_s = $cpu }
        ($read | ConvertTo-Json -Compress) | Add-Content -Encoding utf8 $timings
        Write-Host ("{0,-18} round {1}: {2,9:n0} rows in {3,7:n2}s, server {4,6:n2}s" -f $level, $round, $read.rows, $read.total_s, $cpu)
    }
}
