# The Windows client's reads of the network timing (#550), on a machine that
# is not the server: both server modes, the full size and then the small
# database with its rates held. Run by the owner, signed in to the client as
# the domain account that reads (the reference logs in as whoever runs it):
#
#   .\client.ps1 -Server scoot-ssas -Programs C:\readers
#
# It asks for that account's password, for scoot's own login, and keeps it in
# this process's variables only: it is not written, printed or passed on a
# command line. Results go to C:\scoot-ssas\550\<mode>[-small]; the lines hold
# no address, account or password.
param(
    [Parameter(Mandatory)][string]$Server,
    [Parameter(Mandatory)][string]$Programs,
    [int]$TabularPort = 2383,
    [int]$MultidimensionalPort = 2384,
    [string]$MultidimensionalDatabase = 'awmd',
    [int]$Rounds = 5,
    # Read the larger cube benchmd too, once it has been restored on the server.
    [switch]$Cube,
    [ValidateSet('mdx', 'reference', 'dax')][string]$Part = 'mdx',
    [string]$NotAfter = '20:30'
)
$ErrorActionPreference = 'Stop'
$env:SCOOT_TEST_SSAS_USER = "$env:USERDOMAIN\$env:USERNAME"
$secure = Read-Host -AsSecureString "Password of $env:SCOOT_TEST_SSAS_USER"
$env:SCOOT_TEST_SSAS_PASSWORD = [Net.NetworkCredential]::new('', $secure).Password
try {
    $root = 'C:\scoot-ssas\550'
    $common = @{ Programs = $Programs; Server = $Server; NotAfter = $NotAfter }
    $tabular = @{ Mode = 'tabular'; Port = $TabularPort }
    $multidimensional = @{ Mode = 'multidimensional'; Port = $MultidimensionalPort }
    switch ($Part) {
        # The MDX statements first, in both modes, then rates held on the
        # small database. If the day runs out, what is lost is the rates.
        'mdx' {
            & "$PSScriptRoot\measure.ps1" @common @tabular -Database bench -Rows 5000000 -Rounds $Rounds -Only '*.mdx' -Work "$root\tabular"
            & "$PSScriptRoot\measure.ps1" @common @multidimensional -Database $MultidimensionalDatabase -Rounds $Rounds -Only '*.mdx' -Work "$root\multidimensional"
            if ($Cube) { & "$PSScriptRoot\measure.ps1" @common @multidimensional -Database benchmd -Statements benchmd -Rows 2000000 -Rounds $Rounds -Work "$root\cube" }
            & "$PSScriptRoot\measure.ps1" @common @tabular -Database bench1m -Rows 1000000 -Rounds 3 -ReferenceRounds 1 -Only '*.mdx' -Rates 1000, 100, 25 -Work "$root\tabular-small"
        }
        # The reference alone on the MDX statements: its reads of the first
        # pass were mostly not recorded.
        'reference' {
            & "$PSScriptRoot\measure.ps1" @common @tabular -Database bench -Rows 5000000 -Only '*.mdx' -ReferenceOnly -Work "$root\tabular-reference"
            & "$PSScriptRoot\measure.ps1" @common @multidimensional -Database $MultidimensionalDatabase -Only '*.mdx' -ReferenceOnly -Work "$root\multidimensional-reference"
            if ($Cube) { & "$PSScriptRoot\measure.ps1" @common @multidimensional -Database benchmd -Statements benchmd -Rows 2000000 -ReferenceOnly -Work "$root\cube-reference" }
        }
        # The DAX tables, reported beside the answer.
        'dax' {
            & "$PSScriptRoot\measure.ps1" @common @tabular -Database bench -Rows 5000000 -BesideRounds 2 -Only '*.dax' -Work "$root\tabular-dax"
        }
    }
} finally {
    $env:SCOOT_TEST_SSAS_PASSWORD = $null
}
