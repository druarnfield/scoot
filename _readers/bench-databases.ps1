# Makes the Tabular database the two readers are timed on (#548): three
# calculated tables at the shapes of the other read floors, every value made
# from the row's number, and the reader's role. Run by measure.ps1 in a
# process that runs as the administrator account.
param(
    [Parameter(Mandatory)][int]$Rows,
    # The accounts given the reader's role, with commas between them.
    [Parameter(Mandatory)][string]$Readers,
    [string]$Database = 'bench'
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
Import-Module SqlServer

function Send-Command([string]$Query) {
    $reply = Invoke-ASCmd -Server 'localhost' -Query $Query
    if ("$reply" -match '<(Error|Exception)\b') { throw "SSAS refused a command: $reply" }
}

# v is the row's number, from 0.
function New-Table([string]$Name, [int]$Count, [string[]]$Columns) {
    $expression = "SELECTCOLUMNS(GENERATESERIES(0, $($Count - 1)), " + ($Columns -join ', ') + ')'
    @{ name = $Name; partitions = @(@{ name = $Name; source = @{ type = 'calculated'; expression = $expression } }) }
}
$v = '[Value]'
$day = "MOD(QUOTIENT($v, 2000), 500)"

# The fact table: 10 columns.
$fact = New-Table 'bench_fact' $Rows @(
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
$fact.measures = @(
    @{ name = 'Total Amount'; expression = 'SUM(bench_fact[amount])' },
    @{ name = 'Total Quantity'; expression = 'SUM(bench_fact[quantity])' },
    @{ name = 'Orders'; expression = 'COUNTROWS(bench_fact)' },
    # Blank for three customers in four: a customer has one channel. Columns
    # of one table exist together or not at all in MDX, so a mostly empty
    # result over this table is made of measures that are blank.
    @{ name = 'Web Amount'; expression = 'CALCULATE(SUM(bench_fact[amount]), bench_fact[channel] = "web")' },
    @{ name = 'Web Quantity'; expression = 'CALCULATE(SUM(bench_fact[quantity]), bench_fact[channel] = "web")' },
    @{ name = 'Web Orders'; expression = 'CALCULATE(COUNTROWS(bench_fact), bench_fact[channel] = "web")' }
)

# The wide table: 30 columns, two rows for each five of the fact.
$columns = @("`"id`", $v")
foreach ($i in 1..8) { $columns += "`"i$i`", MOD($v * $($i * 2 + 1), $(1000 * $i + 7))" }
foreach ($i in 1..4) { $columns += "`"c$i`", CURRENCY(MOD($v * $($i + 40), 10000019) / 100)" }
foreach ($i in 1..6) { $columns += "`"d$i`", MOD($v * $($i + 10), 99991) / $($i * 7)" }
foreach ($i in 1..8) { $columns += "`"s$i`", IF(MOD($v, $($i + 6)) = 0, BLANK(), `"text $i of row `" & MOD($v * $i, 100003))" }
foreach ($i in 1..2) { $columns += "`"t$i`", DATE(2000, 1, 1) + MOD($v * $i, 9000) + MOD($v * 7, 86400) / 86400" }
$columns += "`"b1`", MOD($v, 3) = 0"
$wide = New-Table 'bench_wide' ([int]($Rows * 2 / 5)) $columns

# The table of dates: 9 columns.
$columns = @("`"id`", $v")
foreach ($i in 1..6) { $columns += "`"t$i`", DATE(1990, 1, 1) + MOD($v * $i, 15000) + MOD($v * $($i + 2), 86400) / 86400" }
foreach ($i in 7..8) { $columns += "`"t$i`", IF(MOD($v, $i) = 0, BLANK(), DATE(2010, 1, 1) + MOD($v * $i, 5000))" }
$dates = New-Table 'bench_dates' ([int]($Rows * 2 / 5)) $columns

$create = [ordered]@{
    createOrReplace = [ordered]@{
        object   = @{ database = $Database }
        database = [ordered]@{
            name               = $Database
            compatibilityLevel = 1600
            model              = [ordered]@{
                culture = 'en-US'
                tables  = @($fact, $wide, $dates)
                roles   = @(@{ name = 'reader'; modelPermission = 'read'; members = @($Readers -split ',' | ForEach-Object { @{ memberName = $_.Trim() } }) })
            }
        }
    }
}
$watch = [Diagnostics.Stopwatch]::StartNew()
Send-Command ($create | ConvertTo-Json -Depth 12)
Send-Command (@{ refresh = @{ type = 'full'; objects = @(@{ database = $Database }) } } | ConvertTo-Json -Depth 8)
"the database $Database of $Rows fact rows was made in $([int]$watch.Elapsed.TotalSeconds)s"

$connection = New-Object Microsoft.AnalysisServices.Server
$connection.Connect('localhost')
$database = $connection.Databases.FindByName($Database)
"its estimated size is $([int]($database.EstimatedSize / 1MB)) MiB"
$connection.Disconnect()
