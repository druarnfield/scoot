# Makes this machine the domain controller of a new domain, and its DNS
# server. Run by the owner on the domain controller's VM, through
# `../domain.sh promote`. The machine restarts itself when it is done. Safe to
# run again: a machine that is a domain controller already is left alone.
# The log is C:\scoot\domain.log.
param(
    [Parameter(Mandatory)][string]$DomainName,
    [Parameter(Mandatory)][string]$NetbiosName,
    [Parameter(Mandatory)][string]$DsrmPassword
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
New-Item -ItemType Directory -Force 'C:\scoot' | Out-Null

# Not a transcript: a transcript's header records the command line, and with
# it the password.
& {
"--- promote started $(Get-Date -Format s)"

# 4 and 5 are the two roles of a domain controller.
$computer = Get-CimInstance Win32_ComputerSystem
if ($computer.DomainRole -ge 4) { "already a domain controller of $($computer.Domain)"; return }

$feature = Install-WindowsFeature AD-Domain-Services -IncludeManagementTools
"AD DS feature: $($feature.ExitCode)"

Import-Module ADDSDeployment
$secure = ConvertTo-SecureString $DsrmPassword -AsPlainText -Force
# It warns that no parent zone delegates to this DNS server. None can: the
# domain is under .test, and only the machines of this network ask for it.
Install-ADDSForest -DomainName $DomainName -DomainNetbiosName $NetbiosName -InstallDns `
    -SafeModeAdministratorPassword $secure -NoRebootOnCompletion -Force |
    Format-List Status, Message

"promoted; restarting in 20 seconds, so that this command can answer first"
shutdown.exe /r /t 20 /c 'scoot: promoted to a domain controller'
} *>&1 | Tee-Object -FilePath 'C:\scoot\domain.log' -Append
