# A Windows domain for login tests

Terraform and scripts for a small Windows domain beside the SSAS test VM, in
which a login to SSAS with Windows authentication can be run from another
machine, as an ordinary domain user:

| Machine | VM | Windows name | What it is |
|---|---|---|---|
| `dc` | `scoot-ssas-domain-dc` | `scoot-dc` | The domain controller and the domain's DNS server. Nothing else. |
| `client` | `scoot-ssas-domain-client` | `scoot-client` | A member. scoot's Windows binary runs here as `scootreader`. |
| `ssas` | `scoot-ssas-vm` | `scoot-ssas` | The SSAS test VM of `infra/ssas-vm`, once it has joined. |

The domain is `ad.scoot.test`, short name `SCOOTAD`.

Agents: read `docs/agents/ssas-vm.md` first. Every command on this page that
changes anything is the owner's. `terraform plan` is allowed.

Nothing that identifies or unlocks a machine is in this directory. The state,
with every password, is `~/ssas/domain.tfstate` on the dev machine. The two
values Terraform is given, the subscription id and the administrator's name,
are the ones `~/ssas/terraform.tfvars` already holds for `infra/ssas-vm`.

## How it is put together

- **A configuration of its own.** `infra/ssas-vm` is not changed and its state
  is not shared: the SSAS VM's network is looked up, not managed. Applying or
  destroying here cannot touch the SSAS VM.
- **The same subnet and firewall.** No rule is added. From outside, the dev
  machine alone gets in, on the SSAS ports and remote desktop. Inside the
  subnet the three machines reach each other on every port.
- **DNS.** Every member keeps Azure's resolver, and no network interface of a
  member is changed. `join.ps1` adds one rule in Windows that sends names
  under `ad.scoot.test` to the domain controller, at its fixed address
  `10.20.0.10`. With the domain controller deallocated a member starts and
  resolves every other name as before; only the domain's names fail.
  The domain controller asks itself, and passes other names to Azure.
- **Accounts.** The domain administrator is the domain controller's Windows
  administrator. Joining puts Domain Admins among a member's administrators,
  and the SSAS VM's administrators are SSAS server administrators: that
  account's password unlocks SSAS too. `scootjoin` is an ordinary user that
  joins machines. It owns the computer account of each machine it joined, so
  it can change that account's SPNs and delegation settings.
  `scootreader` is the ordinary user scoot runs as: a role gives it read
  access to `awtab` and `awmd`, and it is an administrator of nothing.
- **SPNs.** SSAS never registers its own. `spn.ps1` puts four on the SSAS
  VM's computer account (the services run as virtual accounts, which are the
  machine on the network): `MSOLAPSvc.3/` with the short and the full machine
  name, for the default instance and for `:SCOOTMD`. Its header says which
  are left out on purpose.

## Terraform

Run from this directory.

```
terraform init -backend-config="path=$HOME/ssas/domain.tfstate"
terraform plan -var-file="$HOME/ssas/terraform.tfvars"
```

Terraform warns that the file has values this configuration does not declare.
That is expected. `terraform apply` and `terraform destroy` are run by the
owner only.

## Building the domain

The owner's, in this order. Nothing here touches the SSAS VM, which can stay
deallocated. `./domain.sh` with no argument lists its steps.

1. `terraform apply -var-file="$HOME/ssas/terraform.tfvars"`. Both VMs are
   running, and billing, when it returns.
2. `./domain.sh promote`. About ten minutes; the domain controller restarts
   at the end. Wait five minutes more.
3. `./domain.sh accounts`, then `./domain.sh status`. The status shows the
   domain, the shares `SYSVOL` and `NETLOGON`, the two users in
   `Domain Users` alone, and the forwarder `168.63.129.16`.
4. `./domain.sh join-client`. The client restarts; wait three minutes.
5. `./domain.sh client-setup`. It ends by listing who may log on.
6. Deallocate both (below) unless a run follows.

Every script is safe to run again, and logs to `C:\scoot\domain.log` on its
machine.

## Joining the SSAS VM

This changes the only SSAS server the live tests and the network timing use.
It waits for the owner's word, and for the figures of the network timing
(#550) unless the owner says otherwise.

The live suite is run in each state, and `./domain.sh ssas-status` beside it:

| State | The SSAS VM | The domain controller |
|---|---|---|
| A | in its workgroup, as it is today; the suite twice | either |
| C | joined | running |
| D | joined, started from deallocated | deallocated |
| E | out of the domain again (when the way back is taken) | either |

```
make test-ssas 2>&1 | tee state-A1.log
grep -E '^\s*--- (PASS|FAIL|SKIP)' state-A1.log | sed 's/ (.*//' | sort > state-A1.verdicts
```

The join has not hurt the old logins when every state's verdicts are the same
as A's, test for test, skips included, and no state is markedly slower than
the two runs of A differ from each other. The logs carry nothing secret
(`make test-ssas` takes the address and the account out), but they stay out
of the repo; the verdicts and the times go on the ticket.

The steps, with the SSAS VM and the domain controller both running:

1. State A: the suite twice, and `./domain.sh ssas-status`.
2. `./domain.sh join-ssas`. It asks before it acts. The SSAS VM restarts;
   wait five minutes.
3. `./domain.sh spns add` and `./domain.sh ssas-roles`.
4. State C: the suite, and `./domain.sh ssas-status`.
5. Deallocate the SSAS VM and the domain controller. Start the SSAS VM alone.
   State D: the suite, and `./domain.sh ssas-status`.

With its domain controller deallocated the SSAS VM cannot name the domain's
groups, so `ssas-status` says its administrators cannot be listed. That is
expected, and the suite does not depend on it.

What `ssas-status` is read for: the firewall rule's profile is `Any`; the
SSAS services run as before; the local account's password does not expire (a
domain's password policy reaches a member's local accounts); and the suite's
logins arrive as the machine's own account, by NTLM.

## The way back

With the SSAS VM running. The domain controller need not exist.

1. `./domain.sh ssas-roles remove`, if the domain controller is running. If it
   is not, the roles stay, naming an account nobody can log in as.
2. `./domain.sh unjoin-ssas`. It asks the domain for nothing: the machine
   forgets the domain on its own side, removes the DNS rule, and restarts.
3. State E: the suite, and `./domain.sh ssas-status`.
4. `./domain.sh forget-ssas`, if the domain controller is running. It removes
   the machine's account and its SPNs. Do this before joining again: Windows
   refuses to reuse an account that another user made.

If that fails, the SSAS VM is rebuilt from `infra/ssas-vm`, as after any loss.

A member's name in the domain's DNS is a record made by hand at its join, for
a private address Azure chose. A member that is rebuilt is removed from the
domain (`forget-ssas`, for the SSAS VM) and joined again, which makes the
record anew.

## Reaching the dev servers

A run that loads the target SQL Server from the client needs a way to it. With
the dev servers built (`infra/dev-servers`):

```
terraform apply -var-file="$HOME/ssas/terraform.tfvars" -var peer_dev_servers=true
```

joins the two networks, and the client reaches `target` on its private
address, port 1433 (`terraform output -json private_ips` in
`infra/dev-servers`).

**While the networks are joined, every machine on each side reaches every
port on the other, both ways:** the three machines here reach all of the dev
servers, and the dev servers reach all three here. Neither firewall is
changed; Azure's default rule admits a joined network. From outside, both
still admit the dev machine alone.

Part them when the run is over, with the same apply without the `-var`. **Part
them before the dev servers are destroyed**, or before this configuration is:
a network that is destroyed while joined leaves the other side's half behind.

## Running scoot on the client

A run as `scootreader` is the owner at a remote desktop on the client: nothing
here starts a program as that user, because that would put its password on a
command line.

- **The binary and its project reach the client** through the remote desktop
  session: copy and paste the files, or share a folder of the laptop as a
  drive. Or download them on the client, which reaches the internet. They go
  in `C:\scoot\run`, which `scootreader` may write to.
- **A password scoot needs**, such as the target SQL Server's, is typed into
  that session's environment by the owner. It is not written to a file there.
- **The log comes back** the same way: scoot writes it under `C:\scoot\run`,
  and the owner copies it out through the session. Read it before it goes
  anywhere that is kept: it names the servers.
- `./domain.sh rdp` prints how to open the session.

## Starting and stopping

```
az vm start      -g scoot-ssas-domain-rg -n scoot-ssas-domain-dc
az vm start      -g scoot-ssas-domain-rg -n scoot-ssas-domain-client
az vm deallocate -g scoot-ssas-domain-rg -n scoot-ssas-domain-dc
az vm deallocate -g scoot-ssas-domain-rg -n scoot-ssas-domain-client
```

- Start the domain controller first, and give it three minutes, whenever a
  domain login is wanted. The old NTLM tests need neither new machine.
- Deallocate, never just shut down: a VM stopped from inside Windows still
  bills. Both are deallocated at 21:30 Brisbane time if left running.
- Azure treats a deallocated domain controller, when it starts, as one put
  back from a copy. Alone in its domain it should recover by itself;
  `./domain.sh status` shows whether `SYSVOL` and `NETLOGON` are shared again.

## Remote desktop

`./domain.sh rdp` prints the tunnel and the settings for the client. The
domain controller has no public address: reach it from the client, or through
`./domain.sh`.

## Taking it down

Take the SSAS VM out first (the way back), part the networks if they are
joined, then:

```
terraform destroy -var-file="$HOME/ssas/terraform.tfvars"
```

It removes the resource group `scoot-ssas-domain-rg` and all that is in it.
Nothing of `infra/ssas-vm` is touched. `~/ssas/domain.tfstate` can then be
deleted.

## Cost

List prices for Australia Southeast, in USD. The burstable sizes are closed to
this subscription there, so both are `Standard_D2s_v4`.

- Running: 0.217 an hour each. All three machines of a run, with the SSAS VM
  at 0.408: about 0.84 an hour.
- Deallocated: two 30 GB disks and one public address, about 10 a month.
- Destroyed: nothing.

The subscription's credit ends on 18 January 2027. If the domain is kept past
that date, the 10 a month deallocated, and every hour a VM runs, are charged
to the owner's card, beside what the SSAS VM already costs.
