# Builds the harness's programs on the Windows client of the network timing
# (#550), from the public repository: nothing is carried to the machine. It
# unpacks Go and a GCC into a folder of their own (no installer, nothing on
# the PATH), downloads the measured commit and the 0.3.2 tag as archives,
# and builds the four programs into C:\scoot-ssas\readers. Run by the owner
# at the client's remote desktop, before client.ps1:
#
#   .\client-setup.ps1 -Commit <the commit of ssas-readers/550 to measure>
param(
    [Parameter(Mandatory)][string]$Commit,
    [string]$Repository = 'druarnfield/scoot',
    [string]$Root = 'C:\scoot-ssas'
)
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
$tools, $out = "$Root\tools", "$Root\readers"
New-Item -ItemType Directory -Force $tools, $out | Out-Null

function Get-Archive([string]$Url, [string]$Into) {
    $zip = "$tools\download.zip"
    Invoke-WebRequest -Uri $Url -OutFile $zip -UseBasicParsing
    New-Item -ItemType Directory -Force $Into | Out-Null
    # Windows' own tar reads a zip, far faster than Expand-Archive.
    tar.exe -xf $zip -C $Into
    if ($LASTEXITCODE -ne 0) { throw "could not unpack $Url" }
    Remove-Item $zip
}

# The measured commit, whose go.mod says which Go.
Remove-Item "$Root\src" -Recurse -Force -ErrorAction SilentlyContinue
Get-Archive "https://github.com/$Repository/archive/$Commit.zip" "$Root\src"
$branch = (Get-ChildItem "$Root\src" -Directory | Where-Object Name -like "*$Commit*").FullName
Get-Archive "https://github.com/$Repository/archive/refs/tags/v0.3.2.zip" "$Root\src"
$release = (Get-ChildItem "$Root\src" -Directory | Where-Object Name -like '*0.3.2*').FullName
$releaseCommit = (Invoke-RestMethod "https://api.github.com/repos/$Repository/commits/v0.3.2" -UseBasicParsing).sha

if (-not (Test-Path "$tools\go\bin\go.exe")) {
    $wanted = 'go' + ((Get-Content "$branch\go.mod" | Where-Object { $_ -match '^go (\d+\.\d+)' } | Select-Object -First 1) -replace '^go (\d+\.\d+).*', '$1')
    $version = (Invoke-RestMethod 'https://go.dev/dl/?mode=json&include=all' -UseBasicParsing | ForEach-Object { $_ } | Where-Object { $_.stable -and ($_.version -eq $wanted -or $_.version -like "$wanted.*") } | Select-Object -First 1).version
    if (-not $version) { throw "no stable release of $wanted is listed at go.dev" }
    Get-Archive "https://go.dev/dl/$version.windows-amd64.zip" $tools
}
if (-not (Test-Path "$tools\mingw64\bin\gcc.exe")) {
    $asset = (Invoke-RestMethod 'https://api.github.com/repos/brechtsanders/winlibs_mingw/releases/latest' -UseBasicParsing).assets |
        Where-Object { $_.name -like 'winlibs-x86_64-posix-seh-gcc-*-mingw-w64ucrt-*.zip' -and $_.name -notlike '*llvm*' } | Select-Object -First 1
    if (-not $asset) { throw 'no GCC archive was found in the latest WinLibs release' }
    Get-Archive $asset.browser_download_url $tools
}
$env:PATH = "$tools\go\bin;$tools\mingw64\bin;$env:PATH"
$env:GOFLAGS = '-buildvcs=false'
$env:GOTOOLCHAIN = 'local'
go version
(gcc --version)[0]

# As the workflow "SSAS readers" builds them.
New-Item -ItemType Directory -Force "$release\_readers" | Out-Null
Copy-Item "$branch\_readers\scootread" "$release\_readers\" -Recurse -Force
Push-Location $release
$env:CGO_ENABLED = '1'
go build -trimpath -ldflags "-s -w -X main.commit=$releaseCommit" -o "$out\scootread-0.3.2.exe" ./_readers/scootread
if ($LASTEXITCODE -ne 0) { throw 'the 0.3.2 reader did not build' }
Pop-Location
Push-Location $branch
go build -tags decode -trimpath -ldflags "-s -w -X main.commit=$Commit" -o "$out\scootread-decode.exe" ./_readers/scootread
if ($LASTEXITCODE -ne 0) { throw 'the reader with the decode stage did not build' }
$env:CGO_ENABLED = '0'
go build -trimpath -ldflags '-s -w' -o "$out\compare.exe" ./_readers/compare
Set-Location _readers\reference
go build -trimpath -ldflags '-s -w' -gcflags '-l=4 -B' -o "$out\reference.exe" .
if ($LASTEXITCODE -ne 0) { throw 'the reference did not build' }
Pop-Location
Get-ChildItem $out | Format-Table Name, Length
"the scripts are in $branch\_readers; next: $branch\_readers\client.ps1 -Server <the SSAS VM's name> -Programs $out"
