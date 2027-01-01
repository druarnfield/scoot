# Prints what bears on whether the SSAS VM still serves its old logins: its
# domain or workgroup, how it resolves names, its firewall profile, the SSAS
# services, the rules its local accounts' passwords fall under, and the last
# logins over the network. Changes nothing. Run on the SSAS VM through
# `../domain.sh ssas-status`, in each state the live suite is run in: the
# answers are laid side by side.
$ErrorActionPreference = 'Stop'

$computer = Get-CimInstance Win32_ComputerSystem
"computer $($computer.Name), $(if ($computer.PartOfDomain) { 'member of domain' } else { 'in workgroup' }) $($computer.Domain)"
"started $((Get-CimInstance Win32_OperatingSystem).LastBootUpTime.ToString('s'))"
"DNS servers: $((Get-DnsClientServerAddress -AddressFamily IPv4 | ForEach-Object ServerAddresses | Select-Object -Unique) -join ', ')"
"name rules: $((Get-DnsClientNrptRule | ForEach-Object { "$($_.Namespace) to $($_.NameServers)" }) -join '; ')"
"network profile: $((Get-NetConnectionProfile | ForEach-Object NetworkCategory) -join ', ')"
"firewall rule 'scoot SSAS': profile $((Get-NetFirewallRule -DisplayName 'scoot SSAS' -ErrorAction SilentlyContinue).Profile) (Any covers a member with and without its domain controller)"
Get-CimInstance Win32_Service |
    Where-Object { $_.Name -like '*OLAP*' -or $_.Name -eq 'SQLBrowser' } |
    Format-Table Name, State, StartMode, StartName

# A domain's password policy reaches a member's local accounts too.
'password rules for local accounts:'
net.exe accounts | Select-Object -First 6
Get-LocalUser | Where-Object Enabled | Format-Table Name, PasswordExpires, PasswordLastSet
# A member that cannot reach its domain controller cannot name the domain's
# groups, and Get-LocalGroupMember then fails outright.
try { "Administrators: $((Get-LocalGroupMember -Group 'Administrators' | ForEach-Object Name) -join ', ')" }
catch { "Administrators: cannot be listed ($($_.Exception.Message.Trim()))" }

# Event 4624 with logon type 3: who came in over the network, under which
# domain or machine name, and by which package.
'last logins over the network:'
$events = Get-WinEvent -FilterHashtable @{ LogName = 'Security'; Id = 4624 } -MaxEvents 2000 -ErrorAction SilentlyContinue |
    Where-Object { $_.Properties[8].Value -eq 3 -and $_.Properties[5].Value -notlike '*$' -and $_.Properties[5].Value -ne 'ANONYMOUS LOGON' } |
    Select-Object -First 8
foreach ($entry in $events) {
    "  $($entry.TimeCreated.ToString('s')) $($entry.Properties[6].Value)\$($entry.Properties[5].Value) by $($entry.Properties[10].Value) $($entry.Properties[14].Value)"
}
