# Installs the SQL Server 2022 engine on a GitHub Actions windows-2025 runner,
# gives it a certificate that a private CA of its own signed, and points the
# tests at it through SCOOT_TEST_MSSQL_*. Run by the Windows job of
# .github/workflows/pull-request.yml, before the tests of scoot.exe
# (cmd/scoot/exe_windows_test.go). It installs a server and opens a login: for
# a throwaway machine only.
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'

$port = 1433
$work = 'C:\scoot-mssql'
New-Item -ItemType Directory -Force $work | Out-Null

# --- SQL Server 2022 Developer, the engine only. The package downloads the
# ISO, as for scripts/ssas-runner/setup.ps1. Developer has TCP off by default.
$password = [guid]::NewGuid().ToString('N') + 'Aa1'
Write-Host "::add-mask::$password"
$watch = [Diagnostics.Stopwatch]::StartNew()

# The ISO is the first release, 16.0.1000.6, which reads every procedure call
# of a TDS 8 session wrongly and refuses it (errors 8005, 8009 and 4002): the
# release notes' "RPC calls fail with Encrypt=Strict", mended from 16.0.1050.5
# on. Setup installs with the update it finds in a folder, so the engine is a
# mended one from the start. The file is a security update for the first
# release, from the Microsoft Update Catalog, which keeps what it publishes.
$update = 'https://catalog.s.download.windowsupdate.com/c/msdownload/update/software/secu/2026/12/sqlserver2022-kb5136059-x64_4dcb23867e781f741cd0207f85b3542586d255c5.exe'
$updateSha256 = '2b074293e1d21d599f9dcf8b398c91ca11e9f60db7b6fa504a90a93a1d5eebfb'
$updates = "$work\updates"
New-Item -ItemType Directory -Force $updates | Out-Null
$updateFile = "$updates\SQLServer2022-KB5136059-x64.exe"
# A download cut short is taken up where it stopped (the server answers byte
# ranges), by curl's own retries and then by a fresh curl; the hash proves
# the pieces make the file.
foreach ($try in 1..5) {
    curl.exe --silent --show-error --fail --location --retry 3 --retry-all-errors --retry-delay 5 --continue-at - --output $updateFile $update
    if ($LASTEXITCODE -eq 0) { break }
    "the download stopped with curl exit code $LASTEXITCODE, try $try of 5"
    Start-Sleep -Seconds 10
}
if ($LASTEXITCODE -ne 0) { throw 'the SQL Server update was not downloaded' }
if ((Get-FileHash $updateFile -Algorithm SHA256).Hash -ne $updateSha256) { throw 'the SQL Server update is not the file expected' }
"the update took $([int]$watch.Elapsed.TotalSeconds)s to download"

choco install sql-server-2022 -y --no-progress --params "'/FEATURES=SQLENGINE /INSTANCENAME=MSSQLSERVER /TCPENABLED=1 /SECURITYMODE=SQL /SAPWD=$password /UPDATEENABLED=1 /UPDATESOURCE=$updates'"
$code = $LASTEXITCODE
"install took $([int]$watch.Elapsed.TotalSeconds)s, exit code $code"
if ($code -notin 0, 3010) {
    Get-ChildItem 'C:\Program Files\Microsoft SQL Server\*\Setup Bootstrap\Log' -Recurse -Filter Summary.txt -ErrorAction SilentlyContinue |
        Get-Content -Tail 80
    throw 'SQL Server setup failed'
}

# The engine must be one that takes a procedure call under TDS 8.
$build = [version](Get-ItemProperty 'HKLM:\SOFTWARE\Microsoft\Microsoft SQL Server\MSSQL16.MSSQLSERVER\Setup').PatchLevel
"the engine is $build"
if ($build -lt [version]'16.0.1050.5') { throw "the engine is ${build}: the update was not installed with it" }

# --- A CA, and a certificate for localhost that it signed. The CA is not put
# among the machine's trusted roots: a test does that, and takes it out again.
$year = (Get-Date).AddYears(1)
$ca = New-SelfSignedCertificate -Subject 'CN=scoot test CA' -CertStoreLocation Cert:\LocalMachine\My -NotAfter $year `
    -KeyUsage CertSign, CRLSign, DigitalSignature -TextExtension '2.5.29.19={critical}{text}ca=1&pathlength=0'
$server = New-SelfSignedCertificate -DnsName 'localhost' -Signer $ca -CertStoreLocation Cert:\LocalMachine\My -NotAfter $year `
    -KeySpec KeyExchange -Provider 'Microsoft RSA SChannel Cryptographic Provider'
$caFile = "$work\ca.pem"
Set-Content $caFile $ca.ExportCertificatePem()

# The service reads the key as its own account.
$key = [Security.Cryptography.X509Certificates.RSACertificateExtensions]::GetRSAPrivateKey($server).Key.UniqueName
$keyFile = Get-ChildItem "$env:ProgramData\Microsoft\Crypto" -Recurse -Force -Filter $key -ErrorAction SilentlyContinue | Select-Object -First 1
if (-not $keyFile) { throw 'the key of the server certificate was not found' }
icacls $keyFile.FullName /grant 'NT SERVICE\MSSQLSERVER:R' | Out-Null
if ($LASTEXITCODE -ne 0) { throw 'the service was not given its key' }

Set-ItemProperty 'HKLM:\SOFTWARE\Microsoft\Microsoft SQL Server\MSSQL16.MSSQLSERVER\MSSQLServer\SuperSocketNetLib' `
    -Name Certificate -Value $server.Thumbprint.ToLowerInvariant()
Restart-Service MSSQLSERVER -Force
(Get-Service MSSQLSERVER).WaitForStatus('Running', [TimeSpan]::FromSeconds(60))
# What it loaded and listens on, for the job's log.
Get-Content 'C:\Program Files\Microsoft SQL Server\MSSQL16.MSSQLSERVER\MSSQL\Log\ERRORLOG' |
    Select-String 'certificate|Server is listening on|Microsoft SQL Server 2022'
"set-up took $([int]$watch.Elapsed.TotalSeconds)s in all"

# --- Where the tests find it. The host is the certificate's name.
$variables = @{
    SCOOT_TEST_MSSQL_HOST     = 'localhost'
    SCOOT_TEST_MSSQL_PORT     = "$port"
    SCOOT_TEST_MSSQL_USER     = 'sa'
    SCOOT_TEST_MSSQL_PASSWORD = $password
    SCOOT_TEST_MSSQL_CA       = $caFile
}
$variables.GetEnumerator() | ForEach-Object { "$($_.Key)=$($_.Value)" >> $env:GITHUB_ENV }
