# Defines, processes and backs up the larger Multidimensional cube of the
# network timing (#550): database benchmd, cube Bench, over the fact table
# source.sql made. Four dimensions taken straight from the fact's columns,
# three measures, one partition. Run in Windows PowerShell as an
# administrator of the SSAS instance.
param(
    [string]$Instance = 'localhost\SCOOTMD',
    [string]$Sql = 'localhost\SQLEXPRESS',
    [Parameter(Mandatory)][string]$Reader,
    [Parameter(Mandatory)][string]$Backup
)
$ErrorActionPreference = 'Stop'
Import-Module SqlServer
$ole = [System.Data.OleDb.OleDbType]

$server = New-Object Microsoft.AnalysisServices.Server
$server.Connect($Instance)
$old = $server.Databases.FindByName('benchmd')
if ($old) { $old.Drop() }
$db = $server.Databases.Add('benchmd')
$db.Update()

$source = $db.DataSources.Add('src')
$provider = if (Get-ItemProperty 'Registry::HKEY_CLASSES_ROOT\MSOLEDBSQL19\CLSID' -ErrorAction SilentlyContinue) { 'MSOLEDBSQL19' } else { 'MSOLEDBSQL' }
"the cube is processed through $provider"
$source.ConnectionString = "Provider=$provider;Data Source=$Sql;Initial Catalog=benchsrc;Integrated Security=SSPI;Use Encryption for Data=Optional;Trust Server Certificate=True"
$source.ImpersonationInfo = New-Object Microsoft.AnalysisServices.ImpersonationInfo ([Microsoft.AnalysisServices.ImpersonationMode]::ImpersonateServiceAccount)
$source.Update()

# The view's schema is the fact table's own, as ADO.NET reads it.
$set = New-Object System.Data.DataSet
$connection = New-Object System.Data.SqlClient.SqlConnection "Server=$Sql;Database=benchsrc;Integrated Security=SSPI"
$adapter = New-Object System.Data.SqlClient.SqlDataAdapter 'SELECT * FROM dbo.fact', $connection
$table = $adapter.FillSchema($set, [System.Data.SchemaType]::Mapped, 'fact')[0]
$table.ExtendedProperties['TableType'] = 'Table'
$table.ExtendedProperties['DbSchemaName'] = 'dbo'
$table.ExtendedProperties['DbTableName'] = 'fact'
$table.ExtendedProperties['FriendlyName'] = 'fact'
$view = $db.DataSourceViews.Add('view')
$view.DataSourceID = 'src'
$view.Schema = $set
$view.Update()

function New-Item2([string]$Column, $Type) { New-Object Microsoft.AnalysisServices.DataItem 'fact', $Column, $Type }

$dimensions = [ordered]@{ Customer = 'customer'; Day = 'day'; Product = 'product'; Channel = 'channel' }
foreach ($name in $dimensions.Keys) {
    $dimension = $db.Dimensions.Add($name)
    $dimension.Source = New-Object Microsoft.AnalysisServices.DataSourceViewBinding 'view'
    $dimension.StorageMode = [Microsoft.AnalysisServices.DimensionStorageMode]::Molap
    $attribute = $dimension.Attributes.Add($name)
    $attribute.Usage = [Microsoft.AnalysisServices.AttributeUsage]::Key
    $attribute.KeyColumns.Add((New-Item2 $dimensions[$name] $ole::Integer)) | Out-Null
    $dimension.Update()
}

$cube = $db.Cubes.Add('Bench')
$cube.Source = New-Object Microsoft.AnalysisServices.DataSourceViewBinding 'view'
$cube.StorageMode = [Microsoft.AnalysisServices.StorageMode]::Molap
$group = $cube.MeasureGroups.Add('Sales')
$group.StorageMode = [Microsoft.AnalysisServices.StorageMode]::Molap
$amount = $group.Measures.Add('Amount')
$amount.AggregateFunction = [Microsoft.AnalysisServices.AggregationFunction]::Sum
$amount.Source = New-Item2 'amount' $ole::Currency
$quantity = $group.Measures.Add('Quantity')
$quantity.AggregateFunction = [Microsoft.AnalysisServices.AggregationFunction]::Sum
$quantity.Source = New-Item2 'quantity' $ole::Integer
$orders = $group.Measures.Add('Orders')
$orders.AggregateFunction = [Microsoft.AnalysisServices.AggregationFunction]::Count
$orders.Source = New-Object Microsoft.AnalysisServices.DataItem (New-Object Microsoft.AnalysisServices.RowBinding 'fact'), $ole::Integer
foreach ($name in $dimensions.Keys) {
    $cubeDimension = $cube.Dimensions.Add($name)
    $link = New-Object Microsoft.AnalysisServices.RegularMeasureGroupDimension $cubeDimension.ID
    $group.Dimensions.Add($link) | Out-Null
    $granularity = $link.Attributes.Add($name)
    $granularity.Type = [Microsoft.AnalysisServices.MeasureGroupAttributeType]::Granularity
    $granularity.KeyColumns.Add((New-Item2 $dimensions[$name] $ole::Integer)) | Out-Null
}
$partition = $group.Partitions.Add('all')
$partition.Source = New-Object Microsoft.AnalysisServices.DsvTableBinding 'view', 'fact'
$partition.StorageMode = [Microsoft.AnalysisServices.StorageMode]::Molap
$cube.Update([Microsoft.AnalysisServices.UpdateOptions]::ExpandFull)

$watch = [Diagnostics.Stopwatch]::StartNew()
$db.Process([Microsoft.AnalysisServices.ProcessType]::ProcessFull)
"the cube was processed in $([int]$watch.Elapsed.TotalSeconds)s"

$role = $db.Roles.Add('reader')
$role.Members.Add((New-Object Microsoft.AnalysisServices.RoleMember $Reader)) | Out-Null
$role.Update()
$permission = $db.DatabasePermissions.Add($role.ID)
$permission.Read = [Microsoft.AnalysisServices.ReadAccess]::Allowed
$permission.Update()
$cubePermission = $cube.CubePermissions.Add($role.ID)
$cubePermission.Read = [Microsoft.AnalysisServices.ReadAccess]::Allowed
$cubePermission.Update()

$db.Refresh()
"its estimated size is $([int]($db.EstimatedSize / 1MB)) MiB"
$db.Backup($Backup, $true)
"its backup is $([int]((Get-Item $Backup).Length / 1MB)) MiB"
$server.Disconnect()
