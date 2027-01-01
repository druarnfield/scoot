# Starts the sampler of the server's CPU (#550) as a task of its own on the
# SSAS VM, so that it outlives the command that started it. It writes one
# line a second for each SSAS server to C:\scoot-ssas\sampler.csv and ends by
# itself after the hours given. Nothing else on the machine is changed; the
# task is removed by sampler-stop.ps1.
param([string]$Hours = '8')
$dir = 'C:\scoot-ssas'
New-Item -ItemType Directory -Force $dir | Out-Null
@'
param([int]$Hours)
$out = 'C:\scoot-ssas\sampler.csv'
$until = (Get-Date).AddHours($Hours)
while ((Get-Date) -lt $until) {
    $now = [DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()
    $cpu = (Get-Process msmdsrv -ErrorAction SilentlyContinue | Measure-Object -Sum { $_.TotalProcessorTime.TotalSeconds }).Sum
    "$now,$cpu" >> $out
    Start-Sleep -Milliseconds 500
}
'@ | Set-Content "$dir\sampler.ps1"
Unregister-ScheduledTask -TaskName scoot-sampler -Confirm:$false -ErrorAction SilentlyContinue
Remove-Item "$dir\sampler.csv" -ErrorAction SilentlyContinue
$action = New-ScheduledTaskAction -Execute 'powershell.exe' -Argument "-NoProfile -NonInteractive -ExecutionPolicy Bypass -File $dir\sampler.ps1 -Hours $Hours"
Register-ScheduledTask -TaskName scoot-sampler -Action $action -User SYSTEM -RunLevel Highest | Out-Null
Start-ScheduledTask -TaskName scoot-sampler
Start-Sleep -Seconds 5
"the sampler is $((Get-ScheduledTask -TaskName scoot-sampler).State); lines so far: $((Get-Content "$dir\sampler.csv" -ErrorAction SilentlyContinue | Measure-Object).Count)"
