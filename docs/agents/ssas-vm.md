# The SSAS test VM

A Windows VM on Azure that runs SSAS for the XMLA client's tests. It is the only SSAS server the dev machine can reach, and it costs money for every hour it runs.

- **Tabular**: default instance, port 2383, sample database `awtab`.
- **Multidimensional**: named instance `SCOOTMD`, fixed port 2384, sample database `awmd`. The instance lookup answers on port 2382.
- **Built from**: `infra/ssas-vm/` (Terraform and `install.ps1`). Its README has the owner's commands.

The firewall admits the dev machine's IP only. Nothing else can connect, and a test run from anywhere else will time out.

## Credentials

Everything that identifies or unlocks the VM is in `~/ssas/` on the dev machine, as the SQL Server and Oracle dev servers use `~/mssql` and `~/oracle`.

- `~/ssas/connection.env`: host, NTLM account, password, ports and database names. Load it with `set -a; . ~/ssas/connection.env; set +a`.
- `~/ssas/terraform.tfvars` and `~/ssas/terraform.tfstate`: the owner's. Do not read values out of them into anything else.

To run the tests, use `make test-ssas`, `make test-ssas-large`, `make test-ssas-dropped` and, for the parity harness, `make test-ssas-parity` (`docs/maintainers/testing.md`): they load the variables themselves and take the address, account and password out of the output. Prefer them to loading the file into a shell: a command run bare prints the address and the account as they are.

Read these files to connect. Never copy a value from them anywhere.

## Starting and stopping

An agent may start the VM when its task needs SSAS, and may deallocate it. Check first; it may already be running.

```
az vm get-instance-view -g scoot-ssas-rg -n scoot-ssas-vm --query "instanceView.statuses[1].displayStatus" -o tsv
az vm start -g scoot-ssas-rg -n scoot-ssas-vm
az vm deallocate -g scoot-ssas-rg -n scoot-ssas-vm
```

Always **deallocate**. Shutting Windows down from inside the VM, or `az vm stop`, leaves it allocated and billing at the full rate. A start takes a few minutes before the SSAS ports answer.

## At the end of every use

Before finishing a task that used the VM, work out whether this may be its last use for now: no further step in this task needs it, and no other session is known to be using it. Then ask the owner whether to deallocate it, saying what you found. Do not end the session with the VM running and the question unasked.

If the owner cannot be asked, deallocate. A wrongly stopped VM costs a few minutes; a forgotten one costs the credit.

## Never

- Leave the VM running without having asked.
- Change the firewall rule, add a port, or widen the address it admits.
- Run `terraform apply` or `terraform destroy`, or any `az` command that creates, changes or deletes a resource. Start and deallocate, above, are the only exceptions. `terraform plan` is allowed.
- Put the VM's address, the subscription id, a password, or any other value from `~/ssas/` in the repo, a commit message, an issue, a pull request or a log that is kept.
- Print the password or pass it where it is recorded. A PowerShell transcript and a pasted log have each exposed it once; both times it had to be replaced.
- Resize the VM or change its disk. Ask the owner.

If the password is exposed, tell the owner at once. Replacing it is theirs to do.

## Spend guards

- **Auto-shutdown**: the VM is deallocated at 21:30 Brisbane time every day if it is still running. It is a backstop, not a reason to leave it on.
- **Budget alert**: the owner is emailed at 50% and 80% of a 250 AUD monthly budget, and when the forecast reaches 100%.
- **Spending limit**: the subscription is on Azure's free plan. When the credit runs out the subscription is disabled, VM and all.
- **Expiry**: the credit ends on 18 January 2027. After that the VM exists only if the owner has moved the subscription to pay-as-you-go.

## Cost

- Running: 0.408 USD an hour (`Standard_D4as_v5`, Windows), about 9.80 USD for a full day.
- Deallocated: the disk and the public address only, roughly 15 USD a month.
