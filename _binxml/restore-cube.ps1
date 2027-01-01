# Restores the larger Multidimensional cube of #550 (its backup is the
# artifact `benchmd` of run 53102257659) as the database benchmd, and gives
# this runner's reader its role. Run as the administrator account.
param(
    [Parameter(Mandatory)][string]$Backup,
    [Parameter(Mandatory)][string]$Reader
)
$ErrorActionPreference = 'Stop'
Import-Module SqlServer
$server = 'localhost\SCOOTMD'
Restore-ASDatabase -Server $server -RestoreFile $Backup -Name 'benchmd' -AllowOverwrite
$connection = New-Object Microsoft.AnalysisServices.Server
$connection.Connect($server)
$db = $connection.Databases.FindByName('benchmd')
# The backup's role names the reader of the runner that made it.
$role = $db.Roles.FindByName('reader')
$role.Members.Clear()
[void]$role.Members.Add((New-Object Microsoft.AnalysisServices.RoleMember($Reader)))
$role.Update()
"benchmd is restored: $([int]($db.EstimatedSize / 1MB)) MiB, cubes $($db.Cubes | ForEach-Object Name)"
$connection.Disconnect()
