# Joins this machine to the domain. Run by the owner on the client and, when
# its turn comes, on the SSAS VM, through `../domain.sh join-client` and
# `../domain.sh join-ssas`. The machine restarts itself when it is done. Safe
# to run again: a machine that is a member already is left alone.
# The log is C:\scoot\domain.log.
param(
    [Parameter(Mandatory)][string]$DomainName,
    [Parameter(Mandatory)][string]$DcAddress,
    [Parameter(Mandatory)][string]$JoinUser,
    [Parameter(Mandatory)][string]$JoinPassword
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
New-Item -ItemType Directory -Force 'C:\scoot' | Out-Null

$ruleComment = 'scoot: the test domain'

& {
"--- join started $(Get-Date -Format s)"

# --- What the machine is before it joins, for the record.
$computer = Get-CimInstance Win32_ComputerSystem
"computer $($computer.Name), domain or workgroup $($computer.Domain)"
"DNS servers: $((Get-DnsClientServerAddress -AddressFamily IPv4 | ForEach-Object ServerAddresses | Select-Object -Unique) -join ', ')"
"name rules: $((Get-DnsClientNrptRule | ForEach-Object { "$($_.Namespace) to $($_.NameServers)" }) -join '; ')"
"network profile: $((Get-NetConnectionProfile | ForEach-Object NetworkCategory) -join ', ')"
Get-CimInstance Win32_Service |
    Where-Object { $_.Name -like '*OLAP*' -or $_.Name -eq 'SQLBrowser' } |
    Format-Table Name, State, StartMode, StartName

if ($computer.PartOfDomain) { "already a member of $($computer.Domain)"; return }

# One rule sends the domain's names, and no other name, to the domain
# controller's DNS server. The machine's own DNS server stays Azure's, so it
# starts and resolves everything else when the domain controller is off.
# nslookup does not follow the rule; Resolve-DnsName does.
if (-not (Get-DnsClientNrptRule | Where-Object Comment -eq $ruleComment)) {
    Add-DnsClientNrptRule -Namespace ".$DomainName" -NameServers $DcAddress -Comment $ruleComment
    Clear-DnsClientCache
}

# If this fails, the domain controller's VM is not running or not promoted.
$found = Resolve-DnsName "_ldap._tcp.dc._msdcs.$DomainName" -Type SRV
"domain controller: $(($found | Where-Object Type -eq 'SRV' | ForEach-Object NameTarget) -join ', ')"

$credential = [pscredential]::new("$JoinUser@$DomainName", (ConvertTo-SecureString $JoinPassword -AsPlainText -Force))
Add-Computer -DomainName $DomainName -Credential $credential -Force

"joined $DomainName; restarting in 20 seconds, so that this command can answer first"
shutdown.exe /r /t 20 /c 'scoot: joined the domain'
} *>&1 | Tee-Object -FilePath 'C:\scoot\domain.log' -Append
