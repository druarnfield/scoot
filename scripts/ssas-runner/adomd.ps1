# Runs statements through ADOMD.NET and writes each rowset as text, for the
# live suite to compare with what the XMLA client read (the SSAS source spec,
# #123, acceptance bar 2). Run by internal/xmla/adomd_test.go, from the folder
# setup.ps1 put it in beside ADOMD.NET. For each NAME.statement in -Directory
# it writes NAME.txt.
param(
    [Parameter(Mandatory)][string]$Server,
    [Parameter(Mandatory)][string]$Database,
    [Parameter(Mandatory)][string]$Directory,
    # Set by the script itself, when it runs as the account.
    [switch]$AsAccount
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'

# ADOMD.NET logs in as the process's own account, so the reading is done in a
# process that runs as the account the XMLA client logs in with.
if (-not $AsAccount) {
    $credential = [pscredential]::new($env:SCOOT_TEST_SSAS_USER, (ConvertTo-SecureString $env:SCOOT_TEST_SSAS_PASSWORD -AsPlainText -Force))
    $process = Start-Process (Get-Process -Id $PID).Path -Credential $credential -WorkingDirectory $PSScriptRoot -Wait -PassThru `
        -RedirectStandardOutput "$Directory\out.log" -RedirectStandardError "$Directory\err.log" `
        -ArgumentList '-NoProfile', '-NonInteractive', '-File', $PSCommandPath, '-Server', $Server, '-Database', $Database, '-Directory', $Directory, '-AsAccount'
    Get-Content "$Directory\out.log", "$Directory\err.log"
    exit $process.ExitCode
}

foreach ($name in 'Runtime.Core', 'Runtime.Windows', 'AdomdClient') {
    Add-Type -Path "$PSScriptRoot\adomd\Microsoft.AnalysisServices.$name.dll"
}

function Format-Text([string]$Text) {
    $Text.Replace('\', '\\').Replace("`t", '\t').Replace("`r", '\r').Replace("`n", '\n')
}

# One cell, as cellText in adomd_test.go writes it. A type it does not know is
# written by name, and so never matches.
$invariant = [cultureinfo]::InvariantCulture
$integers = [sbyte], [byte], [int16], [uint16], [int], [uint32], [long], [uint64]
function Format-Cell($Value) {
    if ($null -eq $Value -or $Value -is [DBNull]) { return 'null' }
    $type = $Value.GetType()
    if ($type -in $integers) { return 'int ' + $Value.ToString($invariant) }
    if ($type -in [double], [float]) {
        $double = [double]$Value
        if ([double]::IsNaN($double)) { return 'float NaN' }
        if ([double]::IsInfinity($double)) { return $(if ($double -gt 0) { 'float +Inf' } else { 'float -Inf' }) }
        # .NET writes an exponent of three digits or more, Go one of two.
        return 'float ' + ($double.ToString('E16', $invariant) -replace '(E[+-])0(\d\d)$', '$1$2')
    }
    if ($type -eq [decimal]) { return 'decimal ' + $Value.ToString($invariant) }
    if ($type -eq [datetime]) { return 'time ' + $Value.ToString('yyyy-MM-ddTHH:mm:ss.fffffff', $invariant) }
    if ($type -eq [bool]) { return $(if ($Value) { 'bool true' } else { 'bool false' }) }
    if ($type -eq [string]) { return 'string ' + (Format-Text $Value) }
    "$($type.FullName) $(Format-Text "$Value")"
}

$connection = [Microsoft.AnalysisServices.AdomdClient.AdomdConnection]::new("Data Source=$Server;Catalog=$Database")
$connection.Open()
"ADOMD.NET $($connection.ClientVersion) as $([Security.Principal.WindowsIdentity]::GetCurrent().Name), server $($connection.ServerVersion)"
foreach ($file in Get-ChildItem $Directory -Filter *.statement) {
    $command = $connection.CreateCommand()
    $command.CommandText = [IO.File]::ReadAllText($file.FullName)
    $reader = $command.ExecuteReader()
    $text = [Text.StringBuilder]::new()
    $names = for ($i = 0; $i -lt $reader.FieldCount; $i++) { Format-Text ($reader.GetName($i)) }
    [void]$text.Append($names -join "`t").Append("`n")
    $rows = 0
    while ($reader.Read()) {
        $cells = for ($i = 0; $i -lt $reader.FieldCount; $i++) { Format-Cell ($reader.GetValue($i)) }
        [void]$text.Append($cells -join "`t").Append("`n")
        $rows++
    }
    $reader.Close()
    [IO.File]::WriteAllText("$Directory\$($file.BaseName).txt", $text.ToString())
    "$($file.BaseName): $rows rows"
}
$connection.Close()
