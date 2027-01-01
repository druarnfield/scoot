# Gives the CPU the SSAS servers used in each of a list of stretches of time,
# from the sampler's file (#550). Windows is "start-end;start-end;..." in
# seconds since 1970 UTC; the reply is the seconds of CPU for each, in order.
param([string]$Windows)
$samples = Get-Content 'C:\scoot-ssas\sampler.csv' | ForEach-Object { $p = $_ -split ','; , @([double]$p[0] / 1000, [double]$p[1]) }
function At([double]$t) {
    $lo, $hi = 0, ($samples.Count - 1)
    while ($lo -lt $hi) { $mid = [int][math]::Floor(($lo + $hi) / 2); if ($samples[$mid][0] -lt $t) { $lo = $mid + 1 } else { $hi = $mid } }
    $samples[$lo][1]
}
(($Windows -split ';') | ForEach-Object { $w = $_ -split '-'; '{0:f2}' -f ((At ([double]$w[1])) - (At ([double]$w[0]))) }) -join ','
