# What the production reader needs, each tried (#578): the first cut of the
# gate, the trials, and the spelling of a printed cell. Each is a live test
# that writes a report; the gate is expected to say what differs, so its
# failure does not stop the others.
. "$PSScriptRoot\common.ps1"
$env:SCOOT_NATIVE_DIR = $Native
$env:CGO_ENABLED = '0'
$ErrorActionPreference = 'Continue'
foreach ($test in 'TestNativeNeeds', 'TestNativeSpelling', 'TestNativeGate') {
    go test -count=1 -timeout 90m -v -run "^$test`$" ./internal/xmla 2>&1 | ForEach-Object { "$_" } | Tee-Object -FilePath "$Native\$test.log" | Select-Object -Last 15
    "${test}: exit code $LASTEXITCODE" | Tee-Object -FilePath "$Native\tests.txt" -Append
}
exit 0
