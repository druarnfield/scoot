# The values of #573: scoot's two readings of #572's type statements (written
# by TestADOMDWitness, with the statements as files), and ADOMD.NET's, by
# both runtimes, as the driver comes and asked for text XML.
param([Parameter(Mandatory)][ValidateSet('tabular', 'multidimensional')][string]$Mode)
. "$PSScriptRoot\common.ps1"
$dir = "$Root\witness"
New-Item -ItemType Directory -Force $dir | Out-Null
$env:SCOOT_WITNESS_DIR = $dir
$env:CGO_ENABLED = '0'
go test -count=1 -timeout 30m -run '^TestADOMDWitness$' ./internal/xmla
if ($LASTEXITCODE -ne 0) { throw 'scoot did not read the type statements' }
$port = Get-ServerPort
$database = if ($Mode -eq 'tabular') { 'scoot' } else { 'awmd' }
foreach ($runtime in 'net8', 'net48') {
    foreach ($format in '', 'Protocol Format=XML') {
        $reading = "adomd-$runtime" + $(if ($format) { '-xml' } else { '' })
        $connection = "Data Source=localhost:$port;Catalog=$database" + $(if ($format) { ";$format" } else { '' })
        $code = Invoke-Adomd $runtime @('values', '-connection', $connection, '-dir', "$dir\statements", '-out', "$dir\$reading.jsonl", '-reading', $reading) "$dir\$reading.out" "$dir\$reading.err"
        Get-Content "$dir\$reading.err" -ErrorAction SilentlyContinue | Select-Object -First 5
        "${reading}: exit code $code, $((Get-Content "$dir\$reading.jsonl" -ErrorAction SilentlyContinue | Measure-Object).Count) lines"
    }
}
