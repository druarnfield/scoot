# Takes this machine out of the domain and back to a workgroup: the way back
# for the SSAS VM. Run by the owner through `../domain.sh unjoin-ssas`. The
# machine restarts itself when it is done.
#
# It asks the domain for nothing, so it works with the domain controller
# deallocated or destroyed. The machine's account is left in the domain;
# `../domain.sh forget-ssas` removes it there, with its SPNs.
# The log is C:\scoot\domain.log.
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
New-Item -ItemType Directory -Force 'C:\scoot' | Out-Null

& {
"--- unjoin started $(Get-Date -Format s)"
$computer = Get-CimInstance Win32_ComputerSystem

# The rule join.ps1 made, whether or not the machine is still a member.
Get-DnsClientNrptRule | Where-Object Comment -eq 'scoot: the test domain' | Remove-DnsClientNrptRule -Force
Clear-DnsClientCache

if (-not $computer.PartOfDomain) { "not a member of a domain: in workgroup $($computer.Domain)"; return }
"leaving $($computer.Domain)"

# No option and no account: the machine forgets the domain on its own side.
$result = Invoke-CimMethod -InputObject $computer -MethodName UnjoinDomainOrWorkgroup -Arguments @{ FUnjoinOptions = [uint32]0 }
if ($result.ReturnValue -ne 0) { throw "Windows refused to leave the domain: return value $($result.ReturnValue)" }
$result = Invoke-CimMethod -InputObject $computer -MethodName JoinDomainOrWorkgroup -Arguments @{ Name = 'WORKGROUP'; FJoinOptions = [uint32]0 }
if ($result.ReturnValue -ne 0) { throw "left the domain, but Windows refused the workgroup WORKGROUP: return value $($result.ReturnValue). Restart the machine by hand" }

'left; restarting in 20 seconds, so that this command can answer first'
shutdown.exe /r /t 20 /c 'scoot: left the domain'
} *>&1 | Tee-Object -FilePath 'C:\scoot\domain.log' -Append
