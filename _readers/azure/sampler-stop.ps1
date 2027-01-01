# Stops and removes the sampler's task and its files (#550).
Stop-ScheduledTask -TaskName scoot-sampler -ErrorAction SilentlyContinue
Unregister-ScheduledTask -TaskName scoot-sampler -Confirm:$false -ErrorAction SilentlyContinue
Remove-Item 'C:\scoot-ssas\sampler.ps1', 'C:\scoot-ssas\sampler.csv' -ErrorAction SilentlyContinue
'the sampler is gone'
