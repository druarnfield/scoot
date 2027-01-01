# Restores the larger Multidimensional cube's backup on the SSAS VM (#550),
# as install.ps1 restored the samples: fetched from a machine inside the
# network, restored into the named instance as database benchmd, and read by
# the accounts given. The backup file is removed afterwards.
param([string]$Url, [string]$Readers, [string]$Server = 'localhost:2384')
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
Import-Module SqlServer
$dir = 'C:\scoot-ssas\backups\benchmd'
New-Item -ItemType Directory -Force $dir | Out-Null
Invoke-WebRequest -Uri $Url -OutFile "$dir\benchmd.abf" -UseBasicParsing
icacls $dir /grant 'Everyone:(OI)(CI)R' /T | Out-Null
Restore-ASDatabase -Server $Server -RestoreFile "$dir\benchmd.abf" -Name benchmd -AllowOverwrite
$connection = New-Object Microsoft.AnalysisServices.Server
$connection.Connect($Server)
$db = $connection.Databases.FindByName('benchmd')
$role = $db.Roles.FindByName('reader')
$role.Members.Clear()
$Readers -split ',' | ForEach-Object { $role.Members.Add((New-Object Microsoft.AnalysisServices.RoleMember $_.Trim())) | Out-Null }
$role.Update()
"restored benchmd on ${Server}: $([int]($db.EstimatedSize / 1MB)) MiB, cubes $($db.Cubes | ForEach-Object Name), readers $(($role.Members | ForEach-Object Name) -join ', ')"
$connection.Disconnect()
Remove-Item $dir -Recurse -Force
