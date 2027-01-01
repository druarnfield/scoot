# The dev servers

Three Linux VMs on Azure for measuring scoot with its source on another server than its target. They cost money for every hour they run, and the subscription is pay-as-you-go: nothing stops the charge but deallocating them.

| Server | VM | Runs | Port |
|---|---|---|---|
| `target` | `scoot-dev-target` | SQL Server 2022 Developer, 8 vCPUs, 32 GB | 1433 |
| `mssql` | `scoot-dev-mssql` | SQL Server 2022 Developer as a source, 4 vCPUs, 16 GB | 1433 |
| `oracle` | `scoot-dev-oracle` | Oracle Free 26ai as a source, service `FREEPDB1`, UTF-8 | 1521 |

- **Built from**: `infra/dev-servers/` (Terraform and the install scripts in `cloud-init/`). Its README has the owner's commands.
- **They may not exist.** The owner destroys them between rounds of measuring. If `az vm list -g scoot-dev-rg` is empty or the group is not found, ask the owner to build them; do not look for another way.
- **Scoot runs on the dev machine**, about 15 ms from the servers. A VM `scoot-dev-runner` exists only if the owner asked for it.
- **Oracle Free's limits**: 2 CPU threads, 2 GB of memory and 12 GB of user data, whatever the VM has.

The firewall admits the dev machine's IP only. Nothing else outside Azure can connect, and a run from anywhere else will time out.

**The test domain may be joined to this network.** The owner can join the network of the SSAS test VM and its domain (`infra/ssas-domain/`, `docs/agents/ssas-vm.md`) to this one, so that a Windows client there loads `target`. While it is joined, every machine on each side reaches every port on the other, both ways. Joining and parting are the owner's, and the networks are parted before these servers are destroyed.

## Credentials

Everything that identifies or unlocks the servers is in `~/dev-servers/` on the dev machine.

- `~/dev-servers/connection.env`: for each server its address, port, administrator (`sa` or `system`) and password, as `SCOOT_DEV_TARGET_*`, `SCOOT_DEV_MSSQL_*` and `SCOOT_DEV_ORACLE_*`, and the SSH account as `SCOOT_DEV_SSH_USER`. Load it with `set -a; . ~/dev-servers/connection.env; set +a`.
- `~/dev-servers/terraform.tfvars` and `~/dev-servers/terraform.tfstate`: the owner's. Do not read values out of them into anything else.

Read these files to connect. Never copy a value from them anywhere.

Four scripts read the file themselves, so that no address or password is on a command line or in what they print:

- **To run SQL on one server,** as when you make a table to measure with: `scripts/dev-servers-sql.sh target|mssql|oracle`, with the statements on standard input.
- **To run the test harness against all three,** as a measurement does: `scripts/dev-servers-harness.sh COMMAND`. It sets the harness's variables for the command and hides the addresses and passwords in what that prints. `make measure-sweep-dev-servers` runs through it.
- **To make the dataset of the how-to guides,** `scripts/adventure-works-dataset.sh FOLDER`. It reads the file through the two above, and is the one script that connects over SSH.
- **To give a `docker run` the variables the how-to pages name,** as a cold reader's commands need: `scripts/dev-servers-docker-run.sh ARGUMENT-OF-DOCKER-RUN...`. It sets `WAREHOUSE_*`, `AW_SQLSERVER_*` and `AW_ORACLE_*` in the container and hides the addresses, the logins and the passwords in what that prints: [the cold read](../maintainers/the-cold-read.md#the-pages-that-need-a-server).

A scoot project that points at these servers takes each value as `{env: NAME}`, so the project itself can be kept.

Connecting from scoot:

- **SQL Server**: set `trust_server_certificate: true`. The server encrypts every session with a certificate it makes for itself at each start, which no CA has signed.
- **Oracle**: set nothing. The listener requires native encryption and checksums, and scoot's default gives both. `native_encryption: rejected` is refused.

## What is yours to change

The databases hold nothing that matters. Create, load, alter and drop databases, schemas, tables and logins as the task needs, without asking. Say in your report what you left behind that is large.

Over SSH you may read logs and look at the machine (`/var/log/scoot-install.log`, `docker logs oracle`, `journalctl -u mssql-server`). Do not change how a server is installed or configured there: that belongs in `cloud-init/`, as a change the owner applies.

The one write over SSH is that of `scripts/adventure-works-dataset.sh`: it puts Microsoft's backup in `/tmp` on `mssql` for the length of a restore, and removes it.

## What the sources hold

`mssql` holds the database `AdventureWorks2022` and `oracle` the schema `ADVENTUREWORKS`, both made by `scripts/adventure-works-dataset.sh`. The how-to pages and the release procedure's step rely on both, so leave them, and make them again with that script after the servers are built again: [the dataset](../maintainers/the-dataset.md).

## Starting and stopping

**Ask the owner before you start a server, and before you deallocate one.** Check first what is running, then say which servers, what for, and about how long:

```
az vm list -g scoot-dev-rg -d --query "[].{name:name, state:powerState}" -o table
```

Once the owner has said yes, to that request:

```
az vm start      -g scoot-dev-rg -n scoot-dev-target
az vm deallocate -g scoot-dev-rg -n scoot-dev-target
```

- **A yes covers what was asked**: those servers, for that task. It is not a yes for the next task or another session, and one written down by an earlier session does not count.
- **Start only the servers the task needs.**
- **Always deallocate.** Shutting Linux down from inside the VM, or `az vm stop`, leaves it allocated and billing at the full rate.
- After a start SQL Server answers within a minute and Oracle within a few.

### An orchestrator

An agent that runs other agents (`docs/agents/parallel-runs.md`) asks once. When the owner has said, in that session, that it may run the servers, it starts and deallocates them as the work needs for the rest of that session, without asking again.

- **The yes is the orchestrator's alone, and that session's.** A new session asks again.
- **Implementers do not start or deallocate, and do not ask the owner.** They tell the orchestrator what they need, and it runs the servers and knows who is using them.
- **It keeps them up no longer than the work needs**, and deallocates between stretches of work that are far apart.

## At the end of every use

Before finishing a task that used a server, work out whether this may be its last use for now: no further step in this task needs it, and no other session is known to be using it. Then ask the owner whether to deallocate, saying what you found and which servers are running. Do not end the session with a server running and the question unasked.

An orchestrator the owner has said may run the servers does not ask: it deallocates them when its run is over, and says so in its last report.

If the owner cannot be asked, deallocate. It is the one thing done without a yes: a wrongly stopped server costs a few minutes, and a forgotten one is charged to the owner's card.

## Never

- Start or deallocate a server without the owner's yes, unless you are an orchestrator that has it for this session, or the owner cannot be asked and you are deallocating.
- Leave a server running without having asked.
- Change the firewall rule, add a port, or widen the address it admits.
- Run `terraform apply` or `terraform destroy`, or any `az` command that creates, changes or deletes a resource. Start and deallocate, under the rules above, are the only exceptions. `terraform plan` is allowed.
- Put a server's address, the subscription id, a password, or any other value from `~/dev-servers/` in the repo, a commit message, an issue, a pull request or a log that is kept. A measurement's results may name the servers as `target`, `mssql` and `oracle`.
- Print a password or pass it where it is recorded.
- Resize a VM or change a disk. Ask the owner.

If a password is exposed, tell the owner at once. Replacing it is theirs to do.

## Measuring

- **A sweep across servers** has a command of its own, `make measure-sweep-dev-servers`, which reads `connection.env` itself and prints no address: [how to run it](../maintainers/merge-on-a-large-target.md#measuring-a-sweep-across-servers).
- **How many rows Oracle sends at a time** has one too, `make measure-oracle-fetch-dev-servers`, which needs `oracle` alone: [how to run it](../maintainers/oracle-rows-a-fetch.md#measuring-again).
- **The dev machine is shared.** Other sessions and the test databases run on it, and they can disturb a timing. Say in a result what else was running, and repeat a figure that decides something.
- **Rows that leave Azure are billed**, about 0.12 USD a GB after the first 100 GB of a month. Reading a source from the dev machine counts. At ten million narrow rows it is cents; say so to the owner before a run that would move hundreds of GB.
- **A long measurement** goes to the owner first, as `docs/agents/parallel-runs.md` says.

## Spend guards

- **Auto-shutdown**: every server is deallocated at 21:30 Brisbane time each day if it is still running. It is a backstop, not a reason to leave one on, and it will end a measurement that runs past it.
- **Budget alert**: the owner is emailed at 50% and 80% of a 200 AUD monthly budget on the resource group, and when the forecast reaches 100%. It stops nothing.
- **No spending limit**: the subscription left the free plan in December 2026.

## Cost

List prices for Australia Southeast, in USD.

- Running, all three: about 0.78 an hour (`target` 0.447, `mssql` 0.224, `oracle` 0.112). The runner adds 0.112.
- Deallocated: disks and public addresses only, roughly 86 a month.
- Destroyed: nothing.
