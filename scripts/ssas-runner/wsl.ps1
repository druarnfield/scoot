# Sets up WSL 2 on a GitHub Actions windows-2022 runner, so that a job can read
# the SSAS server setup.ps1 installed from Linux too. Run after setup.ps1, in a
# later step of the same job, by ssas-read-floor.yml. For a throwaway machine
# only: it opens the firewall to the virtual machine.
#
# It makes the distribution `scoot`, Ubuntu's base image with nothing added,
# and finds the address at which Linux reaches this machine. Later steps run a
# Linux program with `wsl --distribution scoot --exec`, and find in the
# environment:
#
#   SCOOT_TEST_SSAS_WSL_HOST    the address, at which Linux has opened a
#                               connection to the server's port, or
#   SCOOT_TEST_SSAS_WSL_FAILED  why there is none. The script fails then, and a
#                               job that can do without Linux runs it with
#                               continue-on-error.
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
$env:WSL_UTF8 = '1' # a newer wsl's messages are UTF-16 otherwise
$work = 'C:\scoot-ssas' # made by setup.ps1

# Ubuntu 24.04, whose C library is that of the ubuntu-24.04 runner.
$image = 'https://cdimage.ubuntu.com/ubuntu-base/releases/24.04/release/ubuntu-base-24.04.5-base-amd64.tar.gz'
$sha256 = 'e77b6f10c2590cef872b33ee9f635a0e3fd1f57fb074c0e52b5c7f56147a0c86'

$watch = [Diagnostics.Stopwatch]::StartNew()
function Write-Lap([string]$What) { "$What after $([int]$watch.Elapsed.TotalSeconds)s" }

# What wsl gives, or an error with what it said. The wsl.exe that Windows brings,
# which is the one that updates WSL, pays WSL_UTF8 no heed. Its UTF-16 is read as
# the words with a NUL after each letter, and the job's environment would end
# them at the first: the NULs are taken out.
function Invoke-Wsl {
    $said = ((& wsl @args 2>&1 | ForEach-Object { "$_" -replace "`0" }) -join "`n").TrimEnd()
    if ($LASTEXITCODE -ne 0) { throw "wsl $($args -join ' ') ended with exit code ${LASTEXITCODE}: $said" }
    $said
}

try {
    # The image has WSL 1 alone. The update needs no restart.
    Invoke-Wsl --update
    Invoke-Wsl --version
    Write-Lap 'WSL was updated'

    Invoke-WebRequest -Uri $image -OutFile "$work\ubuntu.tar.gz" -MaximumRetryCount 3 -RetryIntervalSec 5
    if ((Get-FileHash "$work\ubuntu.tar.gz" -Algorithm SHA256).Hash -ne $sha256) { throw "$image is not the pinned one" }
    Invoke-Wsl --import scoot "$work\wsl" "$work\ubuntu.tar.gz" --version 2
    Invoke-Wsl --distribution scoot --exec uname -r
    Write-Lap 'the distribution was made'

    # This machine is Linux's default route. The kernel writes the address as
    # a number in hex, its first byte last, as IPAddress takes it.
    $default = (Invoke-Wsl --distribution scoot --exec cat /proc/net/route) -split "`n" |
        ForEach-Object { , ($_ -split '\s+') } | Where-Object { $_[1] -eq '00000000' } | Select-Object -First 1
    if (-not $default) { throw 'Linux has no default route, so no address of this machine' }
    $address = [Net.IPAddress]::new([long][Convert]::ToUInt32($default[2], 16)).ToString()
    New-NetFirewallRule -DisplayName 'This machine, from WSL' -Direction Inbound -LocalAddress $address -Action Allow | Out-Null

    $port = Get-NetTCPConnection -State Listen -OwningProcess (Get-Process msmdsrv).Id |
        Where-Object LocalAddress -in '0.0.0.0', '::' | Sort-Object LocalPort | Select-Object -First 1 -ExpandProperty LocalPort
    & wsl --distribution scoot --exec timeout 10 bash -c "exec 3<>/dev/tcp/$address/$port"
    if ($LASTEXITCODE -ne 0) { throw "Linux under WSL 2 opens no connection to the server, at ${address}:$port" }

    # Nothing of it runs beside what the job does next. The next program that
    # is run in it starts it again, at the same address: for the floor that is
    # the copy of the binaries in floor.sh, which shuts it down once more.
    Invoke-Wsl --shutdown
    "SCOOT_TEST_SSAS_WSL_HOST=$address" >> $env:GITHUB_ENV
    Write-Lap "Linux reached the server at ${address}:$port, and WSL 2 was set up,"
} catch {
    Write-Lap 'the setup of WSL 2 failed'
    "SCOOT_TEST_SSAS_WSL_FAILED=$("$_" -replace '\s+', ' ')" >> $env:GITHUB_ENV
    & wsl --shutdown # nor then does it run beside what follows
    throw
}
