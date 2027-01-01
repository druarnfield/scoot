# Gives one account read access to the sample database of each SSAS instance,
# through a role of its own, and no more: the account is no administrator of
# either server. Run by the owner on the SSAS VM, through
# `../domain.sh ssas-roles`, once the VM is a member of the domain; with
# -Remove true, through `../domain.sh ssas-roles remove`, it takes the role away
# again. Safe to run again. The log is C:\scoot\domain.log.
#
# The grant is the one scripts/ssas-runner/databases.ps1 gives its reader.
param(
    [Parameter(Mandatory)][string]$Member,
    [string]$Role = 'scoot-domain-reader',
    [ValidateSet('both', 'tabular', 'multidimensional')][string]$Mode = 'both',
    [string]$TabularServer = 'localhost',
    [string]$TabularDatabase = 'awtab',
    [string]$MultidimensionalServer = 'localhost:2384',
    [string]$MultidimensionalDatabase = 'awmd',
    # A word, not a switch: `az vm run-command` passes every parameter a value.
    [ValidateSet('true', 'false')][string]$Remove = 'false'
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
New-Item -ItemType Directory -Force 'C:\scoot' | Out-Null

$removing = $Remove -eq 'true'

& {
"--- reader role started $(Get-Date -Format s), as $([Security.Principal.WindowsIdentity]::GetCurrent().Name)"
Import-Module SqlServer

# Invoke-ASCmd returns the server's reply, and an error can be a part of it.
function Send-Command([string]$Server, [string]$Query) {
    $reply = Invoke-ASCmd -Server $Server -Query $Query
    if ("$reply" -match '<(Error|Exception)\b') { throw "SSAS refused a command: $reply" }
}

function Open-Server([string]$Server) {
    $connection = New-Object Microsoft.AnalysisServices.Server
    $connection.Connect($Server)
    $connection
}

function Set-TabularRole {
    $connection = Open-Server $TabularServer
    $there = [bool]$connection.Databases.FindByName($TabularDatabase).Model.Roles.Find($Role)
    $connection.Disconnect()
    if ($removing) {
        if (-not $there) { "${TabularDatabase}: no role $Role"; return }
        $command = [ordered]@{ delete = [ordered]@{ object = [ordered]@{ database = $TabularDatabase; role = $Role } } }
    } else {
        # TMSL reads "database" before "role", so the keys are ordered.
        $command = [ordered]@{
            createOrReplace = [ordered]@{
                object = [ordered]@{ database = $TabularDatabase; role = $Role }
                role   = [ordered]@{ name = $Role; modelPermission = 'read'; members = @(@{ memberName = $Member }) }
            }
        }
    }
    Send-Command $TabularServer ($command | ConvertTo-Json -Depth 8)
}

function Set-MultidimensionalRole {
    $connection = Open-Server $MultidimensionalServer
    $database = $connection.Databases.FindByName($MultidimensionalDatabase)
    if (-not $database) { throw "$MultidimensionalServer has no database $MultidimensionalDatabase" }
    # Not $role: PowerShell reads that as the parameter $Role.
    $existing = $database.Roles.FindByName($Role)

    # A role is dropped after the permissions that name it.
    if ($existing) {
        foreach ($cube in $database.Cubes) {
            $permission = $cube.CubePermissions.FindByRole($existing.ID)
            if ($permission) { $permission.Drop() }
        }
        $permission = $database.DatabasePermissions.FindByRole($existing.ID)
        if ($permission) { $permission.Drop() }
        $existing.Drop()
    } elseif ($removing) {
        "${MultidimensionalDatabase}: no role $Role"
    }

    if (-not $removing) {
        $made = $database.Roles.Add($Role)
        [void]$made.Members.Add((New-Object Microsoft.AnalysisServices.RoleMember($Member)))
        $made.Update()
        $permission = $database.DatabasePermissions.Add($made.ID)
        $permission.Read = [Microsoft.AnalysisServices.ReadAccess]::Allowed
        $permission.Update()
        foreach ($cube in $database.Cubes) {
            $permission = $cube.CubePermissions.Add($made.ID)
            $permission.Read = [Microsoft.AnalysisServices.ReadAccess]::Allowed
            $permission.Update()
        }
    }
    $connection.Disconnect()
}

if ($Mode -ne 'multidimensional') { Set-TabularRole }
if ($Mode -ne 'tabular') { Set-MultidimensionalRole }

# --- What is there now: each database's roles and their members, and the
# server administrators, which the account must not be among.
function Show-Server([string]$Server, [string]$Database) {
    $connection = Open-Server $Server
    $found = $connection.Databases.FindByName($Database)
    $roles = if ($connection.ServerMode -eq 'Multidimensional') { $found.Roles } else { $found.Model.Roles }
    "$Database on $Server ($($connection.ServerMode)):"
    foreach ($item in $roles) {
        $names = if ($connection.ServerMode -eq 'Multidimensional') { $item.Members | ForEach-Object Name } else { $item.Members | ForEach-Object MemberName }
        "  role $($item.Name): $($names -join ', ')"
    }
    "  server administrators: $(($connection.Roles['Administrators'].Members | ForEach-Object Name) -join ', ')"
    $connection.Disconnect()
}
if ($Mode -ne 'multidimensional') { Show-Server $TabularServer $TabularDatabase }
if ($Mode -ne 'tabular') { Show-Server $MultidimensionalServer $MultidimensionalDatabase }
'done'
} *>&1 | Tee-Object -FilePath 'C:\scoot\domain.log' -Append
