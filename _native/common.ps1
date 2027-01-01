# What the scripts of ticket #578 share, on top of #573's. Dot-sourced.
. "$PSScriptRoot\..\_adomd\common.ps1"
$Native = "$Root\native"
New-Item -ItemType Directory -Force $Native | Out-Null
$Admin = New-Credential $env:SCOOT_TEST_SSAS_ADMIN_USER $env:SCOOT_TEST_SSAS_ADMIN_PASSWORD

# The C# program as another account than the reader's.
function Invoke-As($Credential, [string]$Runtime, [string[]]$Arguments, [string]$Out, [string]$Err) {
    $quoted = $Arguments | ForEach-Object { if ($_ -match '[\s;]') { '"' + $_ + '"' } else { $_ } }
    $process = Start-Process "$Root\adomd-$Runtime\adomdread.exe" -Credential $Credential -WorkingDirectory $Root -Wait -PassThru `
        -RedirectStandardOutput $Out -RedirectStandardError $Err -ArgumentList $quoted
    $process.ExitCode
}

# Microsoft's native provider: installed with SSAS, or from Microsoft's own installer.
function Get-Provider {
    $clsid = (Get-ItemProperty 'Registry::HKEY_CLASSES_ROOT\MSOLAP\CLSID' -ErrorAction SilentlyContinue).'(default)'
    if (-not $clsid) {
        'MSOLAP is not registered: installing the provider Microsoft publishes' | Write-Host
        Invoke-WebRequest -Uri 'https://go.microsoft.com/fwlink/?linkid=829576' -OutFile "$Native\msolap.msi" -MaximumRetryCount 3 -RetryIntervalSec 5
        $install = Start-Process msiexec -ArgumentList '/i', "$Native\msolap.msi", '/qn', '/norestart' -Wait -PassThru
        if ($install.ExitCode -notin 0, 3010) { throw "the MSOLAP installer ended with $($install.ExitCode)" }
        $clsid = (Get-ItemProperty 'Registry::HKEY_CLASSES_ROOT\MSOLAP\CLSID').'(default)'
    }
    $dll = (Get-ItemProperty "Registry::HKEY_CLASSES_ROOT\CLSID\$clsid\InprocServer32").'(default)'
    "MSOLAP is $dll, version $((Get-Item $dll).VersionInfo.FileVersion)"
}

function Get-Ini { (Get-ChildItem 'C:\Program Files\Microsoft SQL Server\MSAS*\OLAP\Config\msmdsrv.ini' | Select-Object -First 1).FullName }

function Get-ServerService { Get-Service | Where-Object { $_.Name -eq 'MSSQLServerOLAPService' -or $_.Name -like 'MSOLAP$*' } | Select-Object -First 1 }

# The settings file is written with the service stopped: Edit is a script
# block that calls Set-Ini. It gives the port the server then listens on.
function Edit-Server([scriptblock]$Edit) {
    $service = Get-ServerService
    Stop-Service $service.Name -Force
    & $Edit | Write-Host
    Start-Service $service.Name
    $port = Get-ServerPort
    Start-Sleep -Seconds 20
    $port
}

# Sets one value under ConfigurationSettings in msmdsrv.ini, making the
# elements that are not there, and gives what it was. The service is to be
# stopped or restarted by the caller (Edit-Server).
function Set-Ini([string]$Path, [string]$Value) {
    $ini = Get-Ini
    $xml = [xml](Get-Content $ini -Raw)
    $node = $xml.ConfigurationSettings
    foreach ($name in $Path -split '\\') {
        $next = $node.SelectSingleNode($name)
        if (-not $next) { $next = $node.AppendChild($xml.CreateElement($name)) }
        $node = $next
    }
    $was = $node.InnerText
    $node.InnerText = $Value
    $xml.Save($ini)
    $was
}
