# Registers, removes or lists the SPNs of the SSAS services, by which a client
# asks the domain for a Kerberos ticket to them. Run by the owner on the
# domain controller, through `../domain.sh spns add|remove|list`.
#
# SSAS never registers its own SPN. Both services run as virtual accounts,
# which are the machine's account on the network, so the SPNs go on the SSAS
# VM's computer account. The four are Microsoft's: the short and the full
# name of the machine, for the default instance and for the named one.
#
# Left out on purpose:
#   - MSOLAPDisco.3, for the SQL Server Browser, unless -Browser true is given:
#     scoot's instance lookup does not log in.
#   - a named instance by its port (MSOLAPSvc.3/host:2384): Microsoft says a
#     port is never part of an SSAS SPN. A client that addresses the named
#     instance by port can only ask for the default instance's name.
#   - HTTP: nothing here serves XMLA over HTTP.
# The log is C:\scoot\domain.log.
param(
    [Parameter(Mandatory)][ValidateSet('add', 'remove', 'list')][string]$Action,
    [Parameter(Mandatory)][string]$Computer,
    [string]$NamedInstance = 'SCOOTMD',
    # A word, not a switch: `az vm run-command` passes every parameter a value.
    [ValidateSet('true', 'false')][string]$Browser = 'false'
)

$ErrorActionPreference = 'Stop'
New-Item -ItemType Directory -Force 'C:\scoot' | Out-Null

& {
"--- spn $Action started $(Get-Date -Format s)"
Import-Module ActiveDirectory
$account = Get-ADComputer -Identity $Computer -Properties servicePrincipalName, DNSHostName
$short = $account.Name
$full = $account.DNSHostName

$names = @(
    "MSOLAPSvc.3/$short"
    "MSOLAPSvc.3/$full"
    "MSOLAPSvc.3/${short}:$NamedInstance"
    "MSOLAPSvc.3/${full}:$NamedInstance"
)
if ($Browser -eq 'true') { $names += "MSOLAPDisco.3/$short", "MSOLAPDisco.3/$full" }

$have = @($account.servicePrincipalName)
if ($Action -eq 'add') {
    $missing = @($names | Where-Object { $have -notcontains $_ })
    if ($missing) { Set-ADComputer -Identity $account -ServicePrincipalNames @{ Add = $missing } }
    "added: $($missing -join ', ')"
}
if ($Action -eq 'remove') {
    # Every SSAS name, whichever set was asked for: remove leaves none.
    $present = @($have | Where-Object { $_ -like 'MSOLAPSvc.3/*' -or $_ -like 'MSOLAPDisco.3/*' })
    if ($present) { Set-ADComputer -Identity $account -ServicePrincipalNames @{ Remove = $present } }
    "removed: $($present -join ', ')"
}

"SPNs of $($account.SamAccountName) now:"
(Get-ADComputer -Identity $Computer -Properties servicePrincipalName).servicePrincipalName | Sort-Object
} *>&1 | Tee-Object -FilePath 'C:\scoot\domain.log' -Append
