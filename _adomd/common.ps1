# What the scripts of ticket #573 share. Dot-sourced.
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
$Root = 'C:\scoot-ssas'
$RelayPort = 23999

function New-Credential([string]$User, [string]$Password) {
    [pscredential]::new($User, (ConvertTo-SecureString $Password -AsPlainText -Force))
}
$Reader = New-Credential $env:SCOOT_TEST_SSAS_USER $env:SCOOT_TEST_SSAS_PASSWORD

# The port the server listens on: the default instance's is 2383, a named
# one's is its own and may change when the service restarts.
function Get-ServerPort {
    foreach ($try in 1..60) {
        $server = Get-Process msmdsrv -ErrorAction SilentlyContinue
        if ($server) {
            $ports = @(Get-NetTCPConnection -State Listen -OwningProcess $server.Id -ErrorAction SilentlyContinue |
                Where-Object { $_.LocalAddress -in '0.0.0.0', '::' } | ForEach-Object LocalPort | Sort-Object -Unique)
            if ($ports.Count -gt 0) { return $ports[0] }
        }
        Start-Sleep -Seconds 2
    }
    throw 'the server listens on no port'
}

function Get-ServerCpu {
    [double](Get-Process msmdsrv | Measure-Object -Sum { $_.TotalProcessorTime.TotalSeconds }).Sum
}

# The relay, between a port of its own and the server. With -Dir it keeps
# every byte; without, it counts.
function Start-Relay([int]$ServerPort, [string]$Dir = '', [string]$Totals = '') {
    $arguments = @('-listen', "127.0.0.1:$RelayPort", '-to', "127.0.0.1:$ServerPort")
    if ($Dir) { New-Item -ItemType Directory -Force $Dir | Out-Null; $arguments += @('-dir', $Dir) }
    if ($Totals) { Remove-Item $Totals -ErrorAction SilentlyContinue; $arguments += @('-totals', $Totals) }
    $relay = Start-Process "$Root\programs\relay.exe" -ArgumentList $arguments -PassThru -WindowStyle Hidden
    foreach ($try in 1..50) {
        if (Get-NetTCPConnection -State Listen -LocalPort $RelayPort -ErrorAction SilentlyContinue) { return $relay }
        Start-Sleep -Milliseconds 100
    }
    throw 'the relay does not listen'
}

function Stop-Relay($Relay) {
    # A connection's files are closed when both its sides have.
    Start-Sleep -Milliseconds 700
    Stop-Process -Id $Relay.Id -Force -ErrorAction SilentlyContinue
    $Relay.WaitForExit()
}

# adomdread, in a process that runs as the reader: the driver logs in as the
# process's own account. Start-Process joins its arguments with spaces, so
# each one that may hold a space is quoted here.
function Invoke-Adomd([string]$Runtime, [string[]]$Arguments, [string]$Out, [string]$Err) {
    $quoted = $Arguments | ForEach-Object { if ($_ -match '[\s;]') { '"' + $_ + '"' } else { $_ } }
    $process = Start-Process "$Root\adomd-$Runtime\adomdread.exe" -Credential $Reader -WorkingDirectory $Root -Wait -PassThru `
        -RedirectStandardOutput $Out -RedirectStandardError $Err -ArgumentList $quoted
    $process.ExitCode
}
