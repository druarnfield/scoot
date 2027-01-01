# Prints what the domain holds: its machines and their SPNs, its users and
# their groups, and where its DNS server sends other names. Changes nothing.
# Run on the domain controller, through `../domain.sh status`.
$ErrorActionPreference = 'Stop'
Import-Module ActiveDirectory

$domain = Get-ADDomain
"domain $($domain.DNSRoot) ($($domain.NetBIOSName)), controller $($domain.PDCEmulator)"
# A domain controller that Azure has deallocated comes back as one restored
# from a copy. These two shares are what it withholds if that went wrong.
"shares: $((Get-SmbShare | Where-Object { $_.Name -in 'SYSVOL', 'NETLOGON' } | ForEach-Object Name) -join ', ') (SYSVOL and NETLOGON are both needed)"
''
'machines:'
foreach ($computer in Get-ADComputer -Filter * -Properties servicePrincipalName, DNSHostName, PasswordLastSet) {
    "  $($computer.Name) ($($computer.DNSHostName)), password set $($computer.PasswordLastSet)"
    $computer.servicePrincipalName | Where-Object { $_ -like 'MSOLAP*' } | Sort-Object | ForEach-Object { "    $_" }
}
''
'users:'
foreach ($user in Get-ADUser -Filter * | Where-Object Enabled) {
    "  $($user.SamAccountName): $((Get-ADPrincipalGroupMembership $user | ForEach-Object Name) -join ', ')"
}
''
"DNS forwarders: $(((Get-DnsServerForwarder).IPAddress | ForEach-Object { "$_" }) -join ', ')"
