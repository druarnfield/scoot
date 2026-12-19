# PROTOTYPE, throwaway, for issue #113. Runs the probe once per question and prints a table at the end.
$results = [ordered]@{}
function Probe($name, [string[]]$a) {
  "::group::$name  ::  probe.exe $($a -join ' ')"
  & ./probe.exe @a 2>&1 | ForEach-Object { "$_" }
  $script:results[$name] = $LASTEXITCODE
  "::endgroup::"
  "$name -> exit $LASTEXITCODE"
}
function InstancePort {
  $p = Get-Process msmdsrv -ErrorAction SilentlyContinue
  if (-not $p) { return 0 }
  (Get-NetTCPConnection -State Listen -OwningProcess $p.Id -ErrorAction SilentlyContinue | Select-Object -First 1).LocalPort
}
function WindowsClient($name, $server) {
  "::group::windows-client $name  ::  Invoke-ASCmd -Server $server"
  try { Invoke-ASCmd -Server $server -Database probe -Query "EVALUATE ROW(""one"", 1)" -ErrorAction Stop } catch { "Invoke-ASCmd threw: $($_.Exception.Message)" }
  "::endgroup::"
}

$inst = $env:SSAS_INSTANCE
$svc = "MSOLAP`$$inst"
$browser = '127.0.0.1:2382'
$port = InstancePort
"instance $inst listens on port $port"
"--- listeners on 2382 ---"
Get-NetTCPConnection -State Listen -LocalPort 2382 -ErrorAction SilentlyContinue | Format-Table LocalAddress, LocalPort, OwningProcess
"--- msmdredir.ini ---"
Get-ChildItem 'C:\Program Files (x86)\Microsoft SQL Server\*\Shared\ASConfig\msmdredir.ini' -ErrorAction SilentlyContinue | ForEach-Object { $_.FullName; Get-Content $_ }

# The question: Discover DISCOVER_INSTANCES to the Browser with no login and no sealing.
Probe 'lookup-clear'             @('-mode', 'lookup', '-addr', $browser, '-instance', $inst)
Probe 'lookup-clear-no-bom'      @('-mode', 'lookup', '-addr', $browser, '-instance', $inst, '-bom=false')
Probe 'lookup-clear-all'         @('-mode', 'lookup', '-addr', $browser)
Probe 'lookup-clear-lower-case'  @('-mode', 'lookup', '-addr', $browser, '-instance', $inst.ToLower())
Probe 'lookup-clear-hostname'    @('-mode', 'lookup', '-addr', "$($env:COMPUTERNAME):2382", '-instance', $inst)
# An instance that does not exist, and the default instance's name when there is no default instance.
Probe 'lookup-clear-unknown'     @('-mode', 'lookup', '-addr', $browser, '-instance', 'NOSUCHINST')
Probe 'lookup-clear-default'     @('-mode', 'lookup', '-addr', $browser, '-instance', 'MSSQLSERVER')
# Does the Browser take the login loop at all?
Probe 'lookup-ntlm'              @('-mode', 'lookup', '-addr', $browser, '-instance', $inst, '-lookupauth', 'ntlm')
# The same request sent to the instance itself, to see what is special about the Browser.
Probe 'instance-port-clear'      @('-mode', 'lookup', '-addr', "127.0.0.1:$port", '-instance', $inst)
Probe 'instance-port-ntlm'       @('-mode', 'lookup', '-addr', "127.0.0.1:$port", '-instance', $inst, '-lookupauth', 'ntlm')
# The whole thing: only host and instance given; resolve, log in, query.
Probe 'resolve-and-query'        @('-mode', 'resolve', '-addr', $browser, '-instance', $inst, '-queryfile', 'queries/table.dax')
Probe 'resolve-lower-and-query'  @('-mode', 'resolve', '-addr', $browser, '-instance', $inst.ToLower(), '-queryfile', 'queries/table.dax')
Probe 'resolve-unknown'          @('-mode', 'resolve', '-addr', $browser, '-instance', 'NOSUCHINST', '-queryfile', 'queries/table.dax')

# What a Windows client says to the Browser: a relay on a second loopback address, so the client's lookup passes through it.
"::group::relay: Windows client lookup through 127.0.0.2:2382"
$relay = Start-Process -FilePath ./probe.exe -ArgumentList '-mode', 'relay', '-listen', '127.0.0.2:2382', '-addr', $browser, '-relayfor', '40s' -RedirectStandardOutput relay.log -RedirectStandardError relay.err -PassThru -NoNewWindow
Start-Sleep 2
try { Invoke-ASCmd -Server "127.0.0.2\$inst" -Database probe -Query "EVALUATE ROW(""one"", 1)" -ErrorAction Stop } catch { "Invoke-ASCmd threw: $($_.Exception.Message)" }
try { Invoke-ASCmd -Server "127.0.0.2\NOSUCHINST" -Database probe -Query "EVALUATE ROW(""one"", 1)" -ErrorAction Stop } catch { "Invoke-ASCmd threw: $($_.Exception.Message)" }
$relay | Wait-Process -Timeout 60 -ErrorAction SilentlyContinue
Get-Content relay.log, relay.err -ErrorAction SilentlyContinue
"::endgroup::"

WindowsClient 'unknown-instance' "localhost\NOSUCHINST"

# Does the port move when the instance restarts?
Restart-Service $svc -Force
Start-Sleep 10
"after restart: instance listens on port $(InstancePort) (was $port)"
Probe 'lookup-after-restart'     @('-mode', 'lookup', '-addr', $browser, '-instance', $inst)

# The instance is stopped but the Browser is up.
Stop-Service $svc -Force
Start-Sleep 3
Probe 'lookup-instance-stopped'  @('-mode', 'lookup', '-addr', $browser, '-instance', $inst)
Probe 'resolve-instance-stopped' @('-mode', 'resolve', '-addr', $browser, '-instance', $inst, '-queryfile', 'queries/table.dax')
WindowsClient 'instance-stopped' "localhost\$inst"
Start-Service $svc
Start-Sleep 10

# The Browser is not running.
Stop-Service SQLBrowser -Force
Start-Sleep 2
Probe 'lookup-browser-stopped'   @('-mode', 'lookup', '-addr', $browser, '-instance', $inst)
WindowsClient 'browser-stopped' "localhost\$inst"
# A pinned port still works without the Browser.
Probe 'pinned-port-no-browser'   @('-addr', "127.0.0.1:$(InstancePort)", '-queryfile', 'queries/table.dax')

"=== summary ==="
$results.GetEnumerator() | ForEach-Object { '{0,-26} exit {1}' -f $_.Key, $_.Value }
exit 0
