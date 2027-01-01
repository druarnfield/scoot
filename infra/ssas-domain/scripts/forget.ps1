# Removes a member's account from the domain, and its SPNs with it. Run by
# the owner on the domain controller, through `../domain.sh forget-ssas`,
# after the machine has left. The log is C:\scoot\domain.log.
param(
    [Parameter(Mandatory)][string]$Computer
)

$ErrorActionPreference = 'Stop'
New-Item -ItemType Directory -Force 'C:\scoot' | Out-Null

& {
"--- forget $Computer started $(Get-Date -Format s)"
Import-Module ActiveDirectory
$account = Get-ADComputer -Filter "Name -eq '$Computer'"
if (-not $account) { "$Computer has no account in the domain"; return }
# Recursive: a member that ran a service may hold objects beneath its own.
Remove-ADObject -Identity $account.DistinguishedName -Recursive -Confirm:$false
"removed $($account.DistinguishedName)"
} *>&1 | Tee-Object -FilePath 'C:\scoot\domain.log' -Append
