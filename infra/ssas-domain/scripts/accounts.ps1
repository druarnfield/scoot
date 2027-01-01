# Makes the domain's two accounts and points its DNS server at Azure's
# resolver for every other name. Run by the owner on the domain controller,
# through `../domain.sh accounts`, once it has restarted after the promotion.
# Safe to run again: an account that is there is given the password anew.
# The log is C:\scoot\domain.log.
param(
    [Parameter(Mandatory)][string]$ReaderPassword,
    [Parameter(Mandatory)][string]$JoinPassword,
    [string]$ReaderUser = 'scootreader',
    [string]$JoinUser = 'scootjoin',
    [string]$Forwarder = '168.63.129.16'
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
New-Item -ItemType Directory -Force 'C:\scoot' | Out-Null

& {
"--- accounts started $(Get-Date -Format s)"
Import-Module ActiveDirectory

# The directory takes a few minutes to answer after the restart.
$deadline = (Get-Date).AddMinutes(10)
while ($true) {
    try { $domain = Get-ADDomain; break }
    catch {
        if ((Get-Date) -gt $deadline) { throw }
        'the directory does not answer yet'
        Start-Sleep -Seconds 15
    }
}

# Both are ordinary users: in Domain Users and nothing else.
function Set-Account([string]$Name, [string]$Password, [string]$Description) {
    $secure = ConvertTo-SecureString $Password -AsPlainText -Force
    if (Get-ADUser -Filter "SamAccountName -eq '$Name'") {
        Set-ADAccountPassword -Identity $Name -Reset -NewPassword $secure
        "$Name was there: its password is set again"
    } else {
        New-ADUser -Name $Name -SamAccountName $Name -UserPrincipalName "$Name@$($domain.DNSRoot)" `
            -AccountPassword $secure -Enabled $true -PasswordNeverExpires $true -CannotChangePassword $true `
            -Description $Description
        "made $Name"
    }
}
# The user scoot runs as on the client. Its read access to the SSAS databases
# is given on the SSAS VM, by ssas-reader-role.ps1.
Set-Account $ReaderUser $ReaderPassword 'scoot: an ordinary user, reads the SSAS databases'
# Any domain user may join up to ten machines, so the domain administrator's
# password never leaves the Terraform state. The account owns the computer
# account of each machine it joins, and can change its SPNs.
Set-Account $JoinUser $JoinPassword 'scoot: joins a machine to the domain'

# Names outside the domain go to Azure's resolver.
$forwarders = @((Get-DnsServerForwarder).IPAddress | ForEach-Object { "$_" })
if ($forwarders.Count -ne 1 -or $forwarders[0] -ne $Forwarder) {
    Set-DnsServerForwarder -IPAddress $Forwarder
}

# --- What is there now.
"domain $($domain.DNSRoot) ($($domain.NetBIOSName))"
foreach ($name in $ReaderUser, $JoinUser) {
    "${name}: member of $((Get-ADPrincipalGroupMembership $name | ForEach-Object Name) -join ', ')"
}
"DNS forwarders: $(((Get-DnsServerForwarder).IPAddress | ForEach-Object { "$_" }) -join ', ')"
'done'
} *>&1 | Tee-Object -FilePath 'C:\scoot\domain.log' -Append
