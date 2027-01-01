# Writes, each second, the CPU time the SSAS servers have used and the
# machine's, to a file on the server, for the reads of the network timing to
# be joined to by time (#550). It changes nothing else and ends by itself.
# Started on the SSAS VM, which is the owner's yes (docs/agents/ssas-vm.md).
param(
    [int]$Hours = 6,
    [string]$Out = 'C:\scoot-ssas\sampler.csv'
)
New-Item -ItemType Directory -Force (Split-Path $Out) | Out-Null
'utc,process_id,instance_cpu_s,working_set,machine_cpu_percent' > $Out
$until = (Get-Date).AddHours($Hours)
while ((Get-Date) -lt $until) {
    $machine = (Get-CimInstance Win32_PerfFormattedData_PerfOS_Processor -Filter "Name='_Total'").PercentProcessorTime
    $now = (Get-Date).ToUniversalTime().ToString('o')
    Get-Process msmdsrv -ErrorAction SilentlyContinue | ForEach-Object {
        "$now,$($_.Id),$($_.TotalProcessorTime.TotalSeconds),$($_.WorkingSet64),$machine" >> $Out
    }
    Start-Sleep -Seconds 1
}
