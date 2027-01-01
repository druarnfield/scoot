# A server with binary XML, or compression, switched off (#578): the two
# settings under Network\Responses in msmdsrv.ini set to 0, one at a time and
# then both, and scoot asking for each reply format in each state. The
# provider reads one statement in each state too. The file is put back after.
param([Parameter(Mandatory)][ValidateSet('tabular', 'multidimensional')][string]$Mode)
. "$PSScriptRoot\common.ps1"
$env:SCOOT_NATIVE_DIR = $Native
$env:CGO_ENABLED = '0'
$database = if ($Mode -eq 'tabular') { 'scoot' } else { 'awmd' }
"# A server with binary XML or compression switched off`n`nThe Network section of ``$(Get-Ini)`` as it was:`n`n``````xml`n$(([xml](Get-Content (Get-Ini) -Raw)).ConfigurationSettings.Network.OuterXml)`n```````n" | Set-Content "$Native\switched-off.md"
$states = [ordered]@{
    'as installed'                                            = @{ binary = '1'; compression = '1' }
    '`EnableBinaryXML` 0'                                     = @{ binary = '0'; compression = '1' }
    '`EnableCompression` 0'                                   = @{ binary = '1'; compression = '0' }
    '`EnableBinaryXML` 0 and `EnableCompression` 0'           = @{ binary = '0'; compression = '0' }
    'put back: both 1'                                        = @{ binary = '1'; compression = '1' }
}
$n = 0
foreach ($state in $states.Keys) {
    $n++
    $want = $states[$state]
    if ($n -gt 1) {
        $port = Edit-Server {
            "EnableBinaryXML was $(Set-Ini 'Network\Responses\EnableBinaryXML' $want.binary), EnableCompression was $(Set-Ini 'Network\Responses\EnableCompression' $want.compression)"
        }
    } else { $port = Get-ServerPort }
    $env:SCOOT_NATIVE_STATE = $state
    $ErrorActionPreference = 'Continue'
    go test -count=1 -timeout 10m -run '^TestNativeSwitchedOff$' ./internal/xmla 2>&1 | Select-Object -Last 3
    # The provider, as it comes, through the relay that keeps its bytes.
    $dir = "$Root\wire\off-$n-msolap"
    $relay = Start-Relay $port -Dir $dir
    $code = Invoke-As $Reader net48 @('wire', '-provider', 'oledb', '-connection', "Provider=MSOLAP;Data Source=127.0.0.1:$RelayPort;Initial Catalog=$database", '-scenario', 'reader', '-statement', "$Native\statements\dax-types.statement") "$dir\client.txt" "$dir\client.err"
    Stop-Relay $relay
    "the native provider with the server at: $state; exit code $code" | Set-Content "$dir\about.txt"
    $ErrorActionPreference = 'Stop'
    "state $n ($state): the provider's exit code $code"
}
