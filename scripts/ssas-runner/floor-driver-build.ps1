# Builds the program through which the SSAS read floor times Microsoft's .NET
# driver (docs/maintainers/benchmarks.md), into the folder setup.ps1 made,
# where the reader's account can start it. Run by floor.sh, after setup.ps1.
$ErrorActionPreference = 'Stop'
$project = "$PSScriptRoot\..\..\internal\tools\ssasfloor\adomdread"
dotnet publish $project --configuration Release --output 'C:\scoot-ssas\adomdread' -p:RestoreLockedMode=true
if ($LASTEXITCODE -ne 0) { throw "the .NET driver's program was not built: dotnet ended with exit code $LASTEXITCODE" }
