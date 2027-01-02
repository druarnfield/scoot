# Makes each server mode's two copies of its database, and gives the reader
# the minimum grant on the first and no role on the second (the SSAS source
# spec, #123, section 2). Run by setup.ps1, as the administrator account.
param(
    [Parameter(Mandatory)][ValidateSet('tabular', 'multidimensional')][string]$Mode,
    [Parameter(Mandatory)][string]$Reader,
    [Parameter(Mandatory)][ValidateSet('2022', '2019')][string]$Release
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
Import-Module SqlServer
"making the databases as $([Security.Principal.WindowsIdentity]::GetCurrent().Name)"

# Invoke-ASCmd returns the server's reply, and an error can be a part of it.
function Send-Command([string]$Server, [string]$Query) {
    $reply = Invoke-ASCmd -Server $Server -Query $Query
    if ("$reply" -match '<(Error|Exception)\b') { throw "SSAS refused a command: $reply" }
}

function New-TabularDatabases {
    $model = Get-Content "$PSScriptRoot\model.tmsl.json" -Raw
    # 2019 refuses the model's own level, 1600.
    if ($Release -eq '2019') { $model = $model -replace '"compatibilityLevel": 1600', '"compatibilityLevel": 1500' }
    foreach ($name in 'scoot', 'scoot_norole') {
        Send-Command 'localhost' ($model -replace '"scoot"', "`"$name`"")
        # A calculated table is empty until a refresh.
        Send-Command 'localhost' (@{ refresh = @{ type = 'full'; objects = @(@{ database = $name }) } } | ConvertTo-Json -Depth 8)
    }
    # TMSL reads "database" before "role", so the keys are ordered.
    $role = [ordered]@{
        createOrReplace = [ordered]@{
            object = [ordered]@{ database = 'scoot'; role = 'reader' }
            role   = [ordered]@{ name = 'reader'; modelPermission = 'read'; members = @(@{ memberName = $Reader }) }
        }
    }
    Send-Command 'localhost' ($role | ConvertTo-Json -Depth 8)
}

function New-MultidimensionalDatabases {
    $server = 'localhost\SCOOTMD'
    $dir = "$PSScriptRoot\backup"
    New-Item -ItemType Directory -Force $dir | Out-Null
    Invoke-WebRequest -Uri 'https://github.com/microsoft/sql-server-samples/releases/download/adventureworks-analysis-services/adventure-works-multidimensional-model-full-database-backup.zip' -OutFile "$dir\backup.zip" -MaximumRetryCount 3 -RetryIntervalSec 5
    Expand-Archive "$dir\backup.zip" -DestinationPath $dir
    # The service reads the file as its own account.
    icacls $dir /grant 'Everyone:(OI)(CI)R' /T | Out-Null
    $backup = (Get-ChildItem $dir -Recurse -Filter *.abf | Select-Object -First 1).FullName
    foreach ($name in 'awmd', 'awmd_norole') {
        Restore-ASDatabase -Server $server -RestoreFile $backup -Name $name -AllowOverwrite
    }

    $connection = New-Object Microsoft.AnalysisServices.Server
    $connection.Connect($server)
    $database = $connection.Databases.FindByName('awmd')
    $role = $database.Roles.Add('reader')
    [void]$role.Members.Add((New-Object Microsoft.AnalysisServices.RoleMember($Reader)))
    $role.Update()
    $permission = $database.DatabasePermissions.Add($role.ID)
    $permission.Read = [Microsoft.AnalysisServices.ReadAccess]::Allowed
    $permission.Update()
    foreach ($cube in $database.Cubes) {
        $permission = $cube.CubePermissions.Add($role.ID)
        $permission.Read = [Microsoft.AnalysisServices.ReadAccess]::Allowed
        $permission.Update()
    }
    $connection.Disconnect()
}

if ($Mode -eq 'tabular') { New-TabularDatabases } else { New-MultidimensionalDatabases }

# --- What is there now.
$connection = New-Object Microsoft.AnalysisServices.Server
$connection.Connect($(if ($Mode -eq 'tabular') { 'localhost' } else { 'localhost\SCOOTMD' }))
"server mode $($connection.ServerMode), version $($connection.Version)"
"databases: $(($connection.Databases | ForEach-Object Name) -join ', ')"
$connection.Disconnect()
