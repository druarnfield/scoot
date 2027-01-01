# The SSAS test VM

A Windows VM on Azure that runs SSAS for the XMLA client's tests. It is the only SSAS server the dev machine can reach, and it costs money for every hour it runs.

- **Tabular**: default instance, port 2383, sample database `awtab`.
- **Multidimensional**: named instance `SCOOTMD`, fixed port 2384, sample database `awmd`. The instance lookup answers on port 2382.
- **Built from**: `infra/ssas-vm/` (Terraform and `install.ps1`). Its README has the owner's commands.

The firewall admits the dev machine's IP only. Nothing else outside Azure can connect, and a test run from anywhere else will time out. Inside, the machines of the test domain share the VM's network, and while the owner has joined that network to the dev servers', those servers reach it too: [the test domain](#the-test-domain).

## Credentials

Everything that identifies or unlocks the VM is in `~/ssas/` on the dev machine, as the SQL Server and Oracle dev servers use `~/mssql` and `~/oracle`.

- `~/ssas/connection.env`: host, NTLM account, password, ports and database names. Load it with `set -a; . ~/ssas/connection.env; set +a`.
- `~/ssas/terraform.tfvars` and `~/ssas/terraform.tfstate`: the owner's. Do not read values out of them into anything else.

To run the tests, use `make test-ssas`, `make test-ssas-large`, `make test-ssas-dropped` and, for the parity harness, `make test-ssas-parity` (`docs/maintainers/testing.md`): they load the variables themselves and take the address, account and password out of the output. Prefer them to loading the file into a shell: a command run bare prints the address and the account as they are.

Read these files to connect. Never copy a value from them anywhere.

## Starting and stopping

**Ask the owner before you start the VM, and before you deallocate it.** Check first whether it is running, then say what it is for and about how long:

```
az vm get-instance-view -g scoot-ssas-rg -n scoot-ssas-vm --query "instanceView.statuses[1].displayStatus" -o tsv
```

Once the owner has said yes, to that request:

```
az vm start -g scoot-ssas-rg -n scoot-ssas-vm
az vm deallocate -g scoot-ssas-rg -n scoot-ssas-vm
```

- **A yes covers what was asked**: that task. It is not a yes for the next task or another session, and one written down by an earlier session does not count.
- **Always deallocate.** Shutting Windows down from inside the VM, or `az vm stop`, leaves it allocated and billing at the full rate.
- A start takes a few minutes before the SSAS ports answer.

### An orchestrator

An agent that runs other agents (`docs/agents/parallel-runs.md`) asks once. When the owner has said, in that session, that it may run the VM, it starts and deallocates it as the work needs for the rest of that session, without asking again.

- **The yes is the orchestrator's alone, and that session's.** A new session asks again.
- **Implementers do not start or deallocate, and do not ask the owner.** They tell the orchestrator what they need, and it runs the VM and knows who is using it.
- **It keeps the VM up no longer than the work needs.**

## At the end of every use

Before finishing a task that used the VM, work out whether this may be its last use for now: no further step in this task needs it, and no other session is known to be using it. Then ask the owner whether to deallocate it, saying what you found. Do not end the session with the VM running and the question unasked.

An orchestrator the owner has said may run the VM does not ask: it deallocates it when its run is over, and says so in its last report.

If the owner cannot be asked, deallocate. It is the one thing done without a yes: a wrongly stopped VM costs a few minutes, and a forgotten one is charged to the owner's card.

## Never

- Start or deallocate the VM without the owner's yes, unless you are an orchestrator that has it for this session, or the owner cannot be asked and you are deallocating.
- Leave the VM running without having asked.
- Change the firewall rule, add a port, or widen the address it admits.
- Run `terraform apply` or `terraform destroy`, or any `az` command that creates, changes or deletes a resource. Start and deallocate, under the rules above, are the only exceptions. `terraform plan` is allowed.
- Put the VM's address, the subscription id, a password, or any other value from `~/ssas/` in the repo, a commit message, an issue, a pull request or a log that is kept.
- Print the password or pass it where it is recorded. A PowerShell transcript and a pasted log have each exposed it once; both times it had to be replaced.
- Resize the VM or change its disk. Ask the owner.

If the password is exposed, tell the owner at once. Replacing it is theirs to do.

## The test domain

Two more Windows VMs in the same network, for running a login to SSAS with Windows authentication from another machine: a domain controller, `scoot-ssas-domain-dc`, and a client, `scoot-ssas-domain-client`, both in the resource group `scoot-ssas-domain-rg`. They may not exist: the owner builds and destroys them.

- **Built from**: `infra/ssas-domain/` (Terraform, `domain.sh` and the scripts it runs inside the VMs). Its README has the owner's commands, and the order to start things in.
- **The domain** is `ad.scoot.test`, short name `SCOOTAD`. Its ordinary user, `SCOOTAD\scootreader`, reads the two sample databases and is an administrator of nothing.
- **The SSAS VM is a member of the domain**, since 1 January 2027, unless the owner has taken it out. Joined or not, it is used as this page says: the NTLM account, the ports and `make test-ssas` are the same, and the old tests need neither new machine running.
- **Domain Admins are administrators of the SSAS VM** since it joined, and so of both SSAS servers: the domain controller's administrator password unlocks SSAS.
- **The way to the dev servers** is off unless the owner has applied it. While it is on, every machine here and every dev server reach each other on every port, both ways. It is the owner's to join and to part, and it is parted before either side is destroyed.
- **A run on the client as `scootreader`** is the owner at a remote desktop: the binary goes in and the log comes out through that session. An agent hands the owner the files and the steps, and reads the log the owner brings back.
- **Credentials**: every password of the domain is in `~/ssas/domain.tfstate`, the owner's. There is no connection file: nothing on the dev machine logs in to the domain. A run on the client is started by the owner.

Every rule of this page holds for the two new VMs as for the SSAS VM: ask before starting or deallocating one, naming each machine; always deallocate; ask again at the end of a use. And beside the list below, never:

- Run `infra/ssas-domain/domain.sh`. Every step of it is the owner's, the ones that only look included: it runs commands inside a VM.
- Join the SSAS VM to the domain, take it out, or change its DNS, its SPNs or its roles.

Cost, at list prices: 0.217 USD an hour for each new VM while it runs, and about 10 USD a month for both deallocated. After 18 January 2027 both are charged to the owner's card for as long as the domain is kept.

## Spend guards

- **Auto-shutdown**: the VM, and each VM of the test domain, is deallocated at 21:30 Brisbane time every day if it is still running. It is a backstop, not a reason to leave it on.
- **Budget alert**: the owner is emailed at 50% and 80% of a 250 AUD monthly budget, and when the forecast reaches 100%.
- **No spending limit**: the subscription left the free plan for pay-as-you-go in December 2026. The trial's credit is spent first and ends on 18 January 2027; after that, and past the credit before it, every hour is charged to the owner's card.

## Cost

- Running: 0.408 USD an hour (`Standard_D4as_v5`, Windows), about 9.80 USD for a full day.
- Deallocated: the disk and the public address only, roughly 15 USD a month.
