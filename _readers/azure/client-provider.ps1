# Installs MSOLAP, the provider the reference reads through, on the Windows
# client (#550): the account that reads there is no administrator and cannot.
$ProgressPreference = 'SilentlyContinue'
$clsid = (Get-ItemProperty 'Registry::HKEY_CLASSES_ROOT\MSOLAP\CLSID' -ErrorAction SilentlyContinue).'(default)'
if (-not $clsid) {
    [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
    Invoke-WebRequest -Uri 'https://go.microsoft.com/fwlink/?linkid=829576' -OutFile "$env:TEMP\msolap.msi" -UseBasicParsing
    $install = Start-Process msiexec -ArgumentList '/i', "$env:TEMP\msolap.msi", '/qn', '/norestart' -Wait -PassThru
    "the installer ended with $($install.ExitCode)"
    $clsid = (Get-ItemProperty 'Registry::HKEY_CLASSES_ROOT\MSOLAP\CLSID').'(default)'
}
$dll = (Get-ItemProperty "Registry::HKEY_CLASSES_ROOT\CLSID\$clsid\InprocServer32").'(default)'
"MSOLAP is $dll, version $((Get-Item $dll).VersionInfo.FileVersion)"
New-Item -ItemType Directory -Force 'C:\scoot-ssas' | Out-Null
icacls 'C:\scoot-ssas' /grant 'Users:(OI)(CI)M' | Out-Null
"C:\scoot-ssas is there, and Users may write in it; free on C: $([int]((Get-PSDrive C).Free / 1GB)) GB"
