# The wire of #573: ADOMD.NET through the relay, every byte kept, in a set of
# scenarios. The driver seals its stream by default, so it is first asked for
# less in its connection string, the server as installed; only if nothing
# readable comes of that is the server's required protection level lowered
# in msmdsrv.ini and the service restarted. What was done is written to
# wire\protection.md.
param([Parameter(Mandatory)][ValidateSet('tabular', 'multidimensional')][string]$Mode)
. "$PSScriptRoot\common.ps1"
$wire = "$Root\wire"
New-Item -ItemType Directory -Force $wire | Out-Null
$notes = "$wire\protection.md"
function Note([string]$Line) { $Line | Tee-Object -FilePath $notes -Append | Write-Host }

$small = if ($Mode -eq 'tabular') { 'scoot' } else { 'awmd' }
$large = if ($Mode -eq 'tabular') { 'bench' } else { 'benchmd' }
$long = if ($Mode -eq 'tabular') { "$PSScriptRoot\..\_readers\statements\tabular\1-grid.mdx" } else { "$PSScriptRoot\..\_readers\statements\benchmd\1-dense.mdx" }
$types = "$Root\witness\statements"
$script:port = Get-ServerPort

# One scenario through the relay, its bytes kept under wire\<name>.
function Invoke-Wire([string]$Name, [string]$Runtime, [string]$Scenario, [string]$Database, [string]$Setting = '', [string]$Statement = '', [string[]]$More = @()) {
    $dir = "$wire\$Name"
    $relay = Start-Relay $script:port -Dir $dir
    $connection = "Data Source=localhost:$RelayPort;Catalog=$Database" + $(if ($Setting) { ";$Setting" } else { '' })
    $arguments = @('wire', '-connection', $connection, '-scenario', $Scenario) + $More
    if ($Statement) { $arguments += @('-statement', $Statement) }
    $before = Get-ServerCpu
    $code = Invoke-Adomd $Runtime $arguments "$dir\client.txt" "$dir\client.err"
    Start-Sleep -Seconds 1
    $cpu = (Get-ServerCpu) - $before
    Stop-Relay $relay
    "runtime $Runtime; scenario $Scenario; database $Database; setting '$Setting'; statement $(if ($Statement) { Split-Path $Statement -Leaf }); more $More; exit code $code; server's CPU until a second after the client ended $([math]::Round($cpu, 2)) s" | Set-Content "$dir\about.txt"
    $sent = [long](Get-Content "$dir\totals.jsonl" -ErrorAction SilentlyContinue | ForEach-Object { ($_ | ConvertFrom-Json).to_server_bytes } | Measure-Object -Sum).Sum
    $received = [long](Get-Content "$dir\totals.jsonl" -ErrorAction SilentlyContinue | ForEach-Object { ($_ | ConvertFrom-Json).to_client_bytes } | Measure-Object -Sum).Sum
    Write-Host ("{0,-44} exit {1}, {2,10:n0} bytes to the server, {3,12:n0} to the client" -f $Name, $code, $sent, $received)
    $code
}

# Whether a statement can be read in what the client sent: as UTF-8 or UTF-16.
function Test-Readable([string]$Name) {
    $file = "$wire\$Name\conn-1.c2s.bin"
    if (-not (Test-Path $file)) { return $false }
    $bytes = [IO.File]::ReadAllBytes($file)
    $latin = [Text.Encoding]::GetEncoding(28591).GetString($bytes)
    $latin.Contains('Statement') -or $latin.Contains("S`0t`0a`0t`0e`0m`0e`0n`0t`0")
}

function Get-Ini { (Get-ChildItem 'C:\Program Files\Microsoft SQL Server\MSAS*\OLAP\Config\msmdsrv.ini' | Select-Object -First 1).FullName }

# --- Which protection levels the server takes, and which can be read.
$levels = [ordered]@{ 'default' = ''; 'integrity' = 'Protection Level=Pkt Integrity'; 'connect' = 'Protection Level=Connect'; 'none' = 'Protection Level=None' }
function Test-Levels([string]$Prefix) {
    $readable = @()
    foreach ($level in $levels.Keys) {
        $name = "$Prefix-$level-net8"
        $code = Invoke-Wire $name net8 reader $small $levels[$level] "$types\mdx-types.statement"
        $said = (Get-Content "$wire\$name\client.txt" -ErrorAction SilentlyContinue | Where-Object { $_ -match 'failed' } | Select-Object -First 1)
        $can = Test-Readable $name
        Note "- ``$($levels[$level])`` (as the driver comes, when empty): exit code $code, the statement $(if ($can) { 'can' } else { 'cannot' }) be read in what the client sent. $said"
        if ($code -eq 0 -and $can -and $level -ne 'none') { $readable += $level }
    }
    $readable
}

$ini = Get-Ini
Note "# Protection, $Mode"
Note ''
Note "The server's settings file is ``$ini``. Its Security section as installed:"
Note ''
Note '```xml'
Note ([xml](Get-Content $ini -Raw)).ConfigurationSettings.Security.OuterXml
Note '```'
Note ''
Note 'With the server as installed, the driver asked for each protection level in its connection string:'
Note ''
$readable = @(Test-Levels 'a')
if ($readable.Count -eq 0) {
    Note ''
    Note 'Nothing readable: the server''s required protection level is lowered.'
    $xml = [xml](Get-Content $ini -Raw)
    $security = $xml.ConfigurationSettings.SelectSingleNode('Security')
    if (-not $security) { $security = $xml.ConfigurationSettings.AppendChild($xml.CreateElement('Security')) }
    $data = $security.SelectSingleNode('DataProtection')
    if (-not $data) { $data = $security.AppendChild($xml.CreateElement('DataProtection')) }
    $required = $data.SelectSingleNode('RequiredProtectionLevel')
    if (-not $required) { $required = $data.AppendChild($xml.CreateElement('RequiredProtectionLevel')) }
    Note "``Security\DataProtection\RequiredProtectionLevel`` was ``$($required.InnerText)`` (empty: not in the file) and is set to ``0``; nothing else is changed."
    $required.InnerText = '0'
    $script:changed = $true
    $service = Get-Service | Where-Object { $_.Name -eq 'MSSQLServerOLAPService' -or $_.Name -like 'MSOLAP$*' } | Select-Object -First 1
    Stop-Service $service.Name -Force
    $xml.Save($ini)
    Start-Service $service.Name
    $script:port = Get-ServerPort
    Start-Sleep -Seconds 20
    Note "The service $($service.Name) was restarted; it listens on $script:port. Its Security section now:"
    Note ''
    Note '```xml'
    Note ([xml](Get-Content $ini -Raw)).ConfigurationSettings.Security.OuterXml
    Note '```'
    Note ''
    $readable = @(Test-Levels 'b')
}
Note ''
Note "Readable and taken by the server: $($readable -join ', ')."
if ($readable.Count -eq 0) { Write-Host 'NO READABLE LEVEL'; exit 0 }

# --- The scenarios, at each readable level, by both runtimes.
foreach ($level in $readable) {
    $setting = $levels[$level]
    foreach ($runtime in 'net8', 'net48') {
        $p = "$level-$runtime"
        Invoke-Wire "$p-open-close" $runtime open-close $small $setting | Out-Null
        Invoke-Wire "$p-close-keep" $runtime close-keep $small $setting | Out-Null
        Invoke-Wire "$p-mdx-types" $runtime reader $small $setting "$types\mdx-types.statement" | Out-Null
        Invoke-Wire "$p-dax-types" $runtime reader $small $setting "$types\dax-types.statement" | Out-Null
        Invoke-Wire "$p-mdx-twice" $runtime reader-twice $small $setting "$types\mdx-types.statement" | Out-Null
        Invoke-Wire "$p-mdx-empty" $runtime reader $small $setting "$types\mdx-empty.statement" | Out-Null
        Invoke-Wire "$p-cellset" $runtime cellset $small $setting "$types\mdx-types.statement" | Out-Null
        Invoke-Wire "$p-schema" $runtime schema $small $setting | Out-Null
        Invoke-Wire "$p-mdx-fault" $runtime reader $small $setting "$types\mdx-fault.statement" | Out-Null
        Invoke-Wire "$p-dax-fault" $runtime reader $small $setting "$types\dax-fault.statement" | Out-Null
        Invoke-Wire "$p-dax-late-fault" $runtime reader $small $setting "$types\dax-late-fault.statement" | Out-Null
        Invoke-Wire "$p-long" $runtime reader $large $setting $long | Out-Null
        Invoke-Wire "$p-cancel-early" $runtime cancel $large $setting $long @('-after', '300') | Out-Null
        Invoke-Wire "$p-cancel-mid" $runtime cancel $large $setting $long @('-after', '4000') | Out-Null
        Invoke-Wire "$p-close-halfway" $runtime close-halfway $large $setting $long | Out-Null
        Invoke-Wire "$p-timeout" $runtime timeout $large $setting $long @('-after', '2') | Out-Null
    }
    # The driver's own settings, on .NET 8.
    $n = 0
    foreach ($more in 'Protocol Format=XML', 'Transport Compression=None', 'Protocol Format=XML;Transport Compression=None', 'Transport Compression=Compressed;Compression Level=9', 'Protocol Format=Binary;Transport Compression=None', 'Protocol Format=Binary', 'Protocol Format=Binary;Transport Compression=Compressed') {
        $n++
        Invoke-Wire "$level-net8-setting$n-mdx-types" net8 reader $small "$setting;$more" "$types\mdx-types.statement" | Out-Null
    }
    if ($level -eq 'connect' -or $readable -notcontains 'connect') {
        Invoke-Wire "$level-net8-uncompressed-long" net8 reader $large "$setting;Transport Compression=None" $long | Out-Null
    }
}

# --- scoot through the same relay. Its stream is sealed, so only the
# records and frames can be counted: for their sizes beside the driver's.
foreach ($arm in @{ name = 'scoot-text-long'; more = @() }, @{ name = 'scoot-xpress-long'; more = @('-compress', 'xpress-copies') }, @{ name = 'scoot-sx-xpress-long'; more = @('-compress', 'sx-xpress-copies') }) {
    $dir = "$wire\$($arm.name)"
    $relay = Start-Relay $script:port -Dir $dir
    $arguments = @('-mode', 'client', '-host', 'localhost', '-port', $RelayPort, '-database', $large, '-statement', $long) + $arm.more
    & "$Root\programs\scootread-decode.exe" @arguments 2>&1 | ForEach-Object { "$_" } | Set-Content "$dir\client.txt"
    Stop-Relay $relay
    "scoot's reader of this branch; database $large; statement $(Split-Path $long -Leaf); more $($arm.more); exit code $LASTEXITCODE" | Set-Content "$dir\about.txt"
    Write-Host "$($arm.name): exit code $LASTEXITCODE"
}

# --- The same with protection as the driver comes, for what the relay can
# count without reading: the bytes and chunks each way.
if ($readable -notcontains 'default') {
    foreach ($runtime in 'net8', 'net48') {
        Invoke-Wire "default-$runtime-open-close" $runtime open-close $small '' | Out-Null
        Invoke-Wire "default-$runtime-mdx-types" $runtime reader $small '' "$types\mdx-types.statement" | Out-Null
        Invoke-Wire "default-$runtime-long" $runtime reader $large '' $long | Out-Null
        Invoke-Wire "default-$runtime-cancel-mid" $runtime cancel $large '' $long @('-after', '4000') | Out-Null
    }
}

# --- The driver's times with protection as it comes and turned down, no
# relay between: five rounds after one that is not counted, turn about.
$timings = "$wire\protection-timings.jsonl"
$n = 0
foreach ($round in 0..5) {
    foreach ($level in @('default') + @($readable | Where-Object { $_ -ne 'default' })) {
        $n++
        $connection = "Data Source=localhost:$script:port;Catalog=$large" + $(if ($levels[$level]) { ";$($levels[$level])" } else { '' })
        $before = Get-ServerCpu
        $code = Invoke-Adomd net8 @('read', '-connection', $connection, '-statement', $long, '-json', "$wire\timing.json", '-variant', $level) "$wire\timing.out" "$wire\timing.err"
        $cpu = (Get-ServerCpu) - $before
        if ($code -ne 0) { Write-Host "FAILED: timing at $level"; continue }
        $read = Get-Content "$wire\timing.json" -Raw | ConvertFrom-Json
        $read | Add-Member -Force -NotePropertyMembers @{ level = $level; round = $round; mode = $Mode; server_cpu_s = $cpu; server_changed = ($script:changed -eq $true) }
        ($read | ConvertTo-Json -Compress) | Add-Content -Encoding utf8 $timings
        Write-Host ("{0,-10} round {1}: {2,9:n0} rows in {3,7:n2}s, server {4,6:n2}s" -f $level, $round, $read.rows, $read.total_s, $cpu)
    }
}
