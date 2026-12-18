# PROTOTYPE, throwaway. Runs the probe once per question and prints a table at the end.
$results = [ordered]@{}
function Probe($name, [string[]]$a) {
  "::group::$name  ::  probe.exe $($a -join ' ')"
  & ./probe.exe @a 2>&1 | ForEach-Object { "$_" }
  $script:results[$name] = $LASTEXITCODE
  "::endgroup::"
  "$name -> exit $LASTEXITCODE"
}

# The gate: Azure handshake as it comes, one sealed query, then a second on the same session.
Probe 'baseline-azure'        @('-queryfile', 'queries/typed.dax', '-queryfile2', 'queries/table.dax')
# Same against the machine name and localhost, for the NTLM loopback check.
Probe 'addr-localhost'        @('-addr', 'localhost:2383', '-queryfile', 'queries/table.dax')
Probe 'addr-hostname'         @('-addr', "$($env:COMPUTERNAME):2383", '-queryfile', 'queries/table.dax')
# The fork's exact NEGOTIATE flags (REQUEST_TARGET, OEM, VERSION), hand-built.
Probe 'negotiate-fork-flags'  @('-negotiate', 'e2088237', '-queryfile', 'queries/table.dax')
# Does the server need the BOM, in the clear on Authenticate and as its own sealed frame after?
Probe 'no-bom'                @('-bom=false', '-queryfile', 'queries/table.dax')
# A request longer than one frame, at the reference client's chunk and at the largest a u16 allows.
Probe 'request-multi-frame'   @('-pad', '20000', '-queryfile', 'queries/table.dax')
Probe 'request-max-frame'     @('-pad', '200000', '-chunk', '65519', '-queryfile', 'queries/table.dax')
# A large rowset: DIME chunking, frame sizes, throughput.
Probe 'big-rowset'            @('-queryfile', 'queries/big.dax', '-show', '3000')
# Faults: a bad statement, an error raised late in evaluation, a wrong password.
Probe 'fault-bad-statement'   @('-queryfile', 'queries/bad.dax')
Probe 'fault-late-error'      @('-queryfile', 'queries/lateerror.dax', '-show', '300', '-tail', '4200')
# Is the connection still usable after a fault, on the same session?
Probe 'fault-then-reuse'      @('-queryfile', 'queries/bad.dax', '-queryfile2', 'queries/table.dax', '-continue')
Probe 'late-error-then-reuse' @('-queryfile', 'queries/lateerror.dax', '-queryfile2', 'queries/table.dax', '-continue', '-show', '300')
Probe 'fault-wrong-user'      @('-user', "$env:COMPUTERNAME\nosuchuser", '-queryfile', 'queries/table.dax')
Probe 'fault-wrong-password'  @('-pass', 'not-the-password', '-queryfile', 'queries/table.dax')
# From ticket #108: RESP_XPRESS set, no decompressor trusted; dump what comes back.
Probe 'xpress-small'          @('-options', '10', '-queryfile', 'queries/typed.dax', '-queryfile2', 'queries/table.dax', '-dump', 'dump.xpress-small')
Probe 'xpress-medium'         @('-options', '10', '-queryfile', 'queries/medium.dax', '-dump', 'dump.xpress-medium', '-show', '2000')
Probe 'xpress-big'            @('-options', '10', '-queryfile', 'queries/big.dax', '-show', '1000')
# Both response bits, to see which content type the server picks. Not decoded.
Probe 'sx-and-xpress'         @('-options', '18', '-queryfile', 'queries/typed.dax', '-dump', 'dump.sx-xpress')
Probe 'sx-only'               @('-options', '08', '-queryfile', 'queries/typed.dax', '-dump', 'dump.sx')

"=== summary ==="
$results.GetEnumerator() | ForEach-Object { '{0,-24} exit {1}' -f $_.Key, $_.Value }
if ($results['baseline-azure'] -ne 0 -and $results['negotiate-fork-flags'] -ne 0) { exit 1 }
exit 0
