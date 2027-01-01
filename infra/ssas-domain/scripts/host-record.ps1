# Gives a member a name in the domain's DNS zone, so that the client finds
# the SSAS VM by the name its SPNs carry. A member registers its own name
# only with the DNS server its network interface names, which is Azure's.
# Run by the owner on the domain controller, through `../domain.sh`, as the
# last part of each join. Safe to run again. The log is C:\scoot\domain.log.
param(
    [Parameter(Mandatory)][string]$Name,
    [Parameter(Mandatory)][string]$Address
)

$ErrorActionPreference = 'Stop'
New-Item -ItemType Directory -Force 'C:\scoot' | Out-Null

& {
"--- host record $Name started $(Get-Date -Format s)"
Import-Module ActiveDirectory
$zone = (Get-ADDomain).DNSRoot
$records = @(Get-DnsServerResourceRecord -ZoneName $zone -Name $Name -RRType A -ErrorAction SilentlyContinue)
$addresses = @($records | ForEach-Object { "$($_.RecordData.IPv4Address)" })
if ($addresses.Count -eq 1 -and $addresses[0] -eq $Address) {
    "$Name.$zone is there already"
} else {
    if ($records) { Remove-DnsServerResourceRecord -ZoneName $zone -Name $Name -RRType A -Force }
    Add-DnsServerResourceRecordA -ZoneName $zone -Name $Name -IPv4Address $Address
    "$Name.$zone is recorded"
}
} *>&1 | Tee-Object -FilePath 'C:\scoot\domain.log' -Append
