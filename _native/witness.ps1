# The values of #578: the type statements of #572, widened, by scoot's text
# reader and its binary reader (by bits, and as landed in the extract table
# with and without #551's rulings), and by Microsoft's native provider and
# its .NET driver.
param([Parameter(Mandatory)][ValidateSet('tabular', 'multidimensional')][string]$Mode)
. "$PSScriptRoot\common.ps1"
Get-Provider | Tee-Object -FilePath "$Native\provider.txt"
$env:SCOOT_NATIVE_DIR = $Native
$env:CGO_ENABLED = '0'
go test -count=1 -timeout 60m -run '^TestNativeWitness$' ./internal/xmla
if ($LASTEXITCODE -ne 0) { throw 'scoot did not read the type statements' }
$port = Get-ServerPort
$database = if ($Mode -eq 'tabular') { 'scoot' } else { 'awmd' }

# --- As landed: the extract stage over every DAX and MDX statement.
$ErrorActionPreference = 'Continue'
foreach ($landed in @{ reading = 'scoot-text-landed'; more = @() }, @{ reading = 'scoot-binary-landed'; more = @('-reply', 'sx-xpress') },
        @{ reading = 'scoot-text-landed-ruled'; more = @('-rulings') }, @{ reading = 'scoot-binary-landed-ruled'; more = @('-reply', 'sx-xpress', '-rulings') }) {
    $arguments = @('-port', $port, '-database', $database, '-dir', "$Native\statements", '-dump', "$Native\$($landed.reading).jsonl", '-reading', $landed.reading, '-tmp', "$Native\duck") + $landed.more
    & "$Root\programs\scootland-decode.exe" @arguments 2>&1 | ForEach-Object { "$_" } | Set-Content "$Native\$($landed.reading).out"
    "$($landed.reading): exit code $LASTEXITCODE, $((Get-Content "$Native\$($landed.reading).jsonl" -ErrorAction SilentlyContinue | Measure-Object).Count) lines"
}
$ErrorActionPreference = 'Stop'

# --- The provider and the driver, as the reader; the survey as the administrator.
$msolap = "Provider=MSOLAP;Data Source=localhost:$port"
$readings = @(
    @{ reading = 'msolap-net48'; runtime = 'net48'; connection = $msolap; more = @('-provider', 'oledb') },
    @{ reading = 'msolap-net48-xml'; runtime = 'net48'; connection = "$msolap;Protocol Format=XML"; more = @('-provider', 'oledb') },
    @{ reading = 'msolap-net8'; runtime = 'net8'; connection = $msolap; more = @('-provider', 'oledb') },
    @{ reading = 'adomd-net8'; runtime = 'net8'; connection = "Data Source=localhost:$port"; more = @() }
)
foreach ($r in $readings) {
    $code = Invoke-As $Reader $r.runtime (@('values', '-connection', $r.connection, '-catalog', $database, '-dir', "$Native\statements", '-out', "$Native\$($r.reading).jsonl", '-reading', $r.reading) + $r.more) "$Native\$($r.reading).out" "$Native\$($r.reading).err"
    Get-Content "$Native\$($r.reading).err" -ErrorAction SilentlyContinue | Select-Object -First 5
    "$($r.reading): exit code $code, $((Get-Content "$Native\$($r.reading).jsonl" -ErrorAction SilentlyContinue | Measure-Object).Count) lines"
}
New-Item -ItemType Directory -Force "$Native\survey-cells" | Out-Null
foreach ($r in $readings | Where-Object { $_.reading -in 'msolap-net48', 'adomd-net8' }) {
    $code = Invoke-As $Admin $r.runtime (@('values', '-connection', $r.connection, '-catalog', $database, '-dir', "$Native\survey", '-out', "$Native\survey-cells\$($r.reading).jsonl", '-reading', $r.reading, '-rows', '20') + $r.more) "$Native\survey-cells\$($r.reading).out" "$Native\survey-cells\$($r.reading).err"
    "survey by $($r.reading): exit code $code"
}
