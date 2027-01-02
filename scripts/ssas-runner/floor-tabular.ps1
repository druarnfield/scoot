# Makes the Tabular database of the SSAS read floor: bench, whose one table is
# calculated, every value made from the row's number, with a role for the
# reader. Run by floor-databases.ps1, as the administrator account.
param([Parameter(Mandatory)][string]$Reader)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
Import-Module SqlServer
$rows = 5000000

# Invoke-ASCmd returns the server's reply, and an error can be a part of it.
function Send-Command([string]$Query) {
    $reply = Invoke-ASCmd -Server 'localhost' -Query $Query
    if ("$reply" -match '<(Error|Exception)\b') { throw "SSAS refused a command: $reply" }
}

# The row's number, from 0. Every customer meets every day, in five orders.
$v = '[Value]'
$day = "MOD(QUOTIENT($v, 2000), 500)"
$columns = @(
    "`"id`", $v",
    "`"customer`", MOD($v, 2000)",
    "`"day`", $day",
    "`"order_date`", DATE(2020, 1, 1) + $day",
    "`"product`", `"P-`" & MOD($v * 7, 50000)",
    "`"channel`", SWITCH(MOD($v, 4), 0, `"web`", 1, `"store`", 2, `"phone`", `"partner`")",
    "`"quantity`", MOD($v, 17) + 1",
    "`"amount`", CURRENCY(MOD($v * 31, 1000003) / 100)",
    "`"ratio`", MOD($v * 13, 9973) / 9973",
    "`"note`", IF(MOD($v, 10) = 0, BLANK(), `"order `" & $v & `" of customer `" & MOD($v, 2000))"
)
$fact = @{
    name       = 'bench_fact'
    partitions = @(@{ name = 'bench_fact'; source = @{ type = 'calculated'; expression = "SELECTCOLUMNS(GENERATESERIES(0, $($rows - 1)), $($columns -join ', '))" } })
    measures   = @(
        @{ name = 'Total Amount'; expression = 'SUM(bench_fact[amount])' },
        @{ name = 'Total Quantity'; expression = 'SUM(bench_fact[quantity])' },
        @{ name = 'Orders'; expression = 'COUNTROWS(bench_fact)' },
        # Blank for three customers in four: a customer has one channel. In
        # MDX the columns of one table exist together or not at all, so a
        # mostly empty result over it is made of measures that are blank.
        @{ name = 'Web Amount'; expression = 'CALCULATE(SUM(bench_fact[amount]), bench_fact[channel] = "web")' },
        @{ name = 'Web Quantity'; expression = 'CALCULATE(SUM(bench_fact[quantity]), bench_fact[channel] = "web")' },
        @{ name = 'Web Orders'; expression = 'CALCULATE(COUNTROWS(bench_fact), bench_fact[channel] = "web")' }
    )
}
# TMSL reads "object" before "database", so the keys are ordered.
$create = [ordered]@{
    createOrReplace = [ordered]@{
        object   = @{ database = 'bench' }
        database = [ordered]@{
            name               = 'bench'
            compatibilityLevel = 1600
            model              = [ordered]@{
                culture = 'en-US'
                tables  = @($fact)
                roles   = @(@{ name = 'reader'; modelPermission = 'read'; members = @(@{ memberName = $Reader }) })
            }
        }
    }
}
$watch = [Diagnostics.Stopwatch]::StartNew()
Send-Command ($create | ConvertTo-Json -Depth 12)
# A calculated table is empty until a refresh.
Send-Command (@{ refresh = @{ type = 'full'; objects = @(@{ database = 'bench' }) } } | ConvertTo-Json -Depth 8)
"bench, of $rows fact rows, was made in $([int]$watch.Elapsed.TotalSeconds)s"
