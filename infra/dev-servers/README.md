# Dev servers

Terraform and install scripts for three Linux servers on Azure that scoot is
measured against, where the source is another server than the target:

| Server | Size | Data disk | Runs |
|---|---|---|---|
| `target` | `Standard_D8as_v5` | 256 GB premium | SQL Server 2022 Developer |
| `mssql` | `Standard_D4as_v5` | 128 GB premium | SQL Server 2022 Developer, as a source |
| `oracle` | `Standard_D2as_v5` | 64 GB premium | Oracle Free 26ai in a container, as a source |

Scoot itself runs on the dev machine. `-var runner=true` adds a fourth, bare
server inside the network to run it on instead.

Agents: read `docs/agents/dev-servers.md` first. It says what may and may not
be done with these servers.

Nothing that identifies the servers is in this directory. The subscription id,
the dev machine's IP, the passwords and the Terraform state all live in
`~/dev-servers/` on the dev machine. `terraform.tfvars.example` shows what
`~/dev-servers/terraform.tfvars` holds, with made-up values.

## Building them

The owner runs `./setup-wizard.sh`. It writes `~/dev-servers/terraform.tfvars`,
shows the plan and asks before it applies, waits for the databases to install,
writes `~/dev-servers/connection.env` and offers to deallocate. It can be run
again at any point, and after every destroy. The sections below are the same
steps by hand.

## Terraform

Run from this directory.

```
terraform init -backend-config="path=$HOME/dev-servers/terraform.tfstate"
terraform plan -var-file="$HOME/dev-servers/terraform.tfvars"
```

`terraform apply` and `terraform destroy` are run by the owner only.

## After an apply

Each database server installs itself on its first boot, from the script in
`cloud-init/`. SQL Server takes about 5 minutes and Oracle about 10. To wait
for one and see how it went:

```
ssh <admin>@<address> 'cloud-init status --wait; sudo tail -n 5 /var/log/scoot-install.log; ls /var/lib/scoot-install.done'
```

Then write the file scoot and the tests load, which prints no value:

```
./write-connection-env.sh
```

It writes `~/dev-servers/connection.env`. Run it again after every rebuild:
the addresses and the passwords are new each time.

The install scripts have been checked for syntax and the configuration
planned, and no more: until the first apply nobody has seen them run.

## Destroy and rebuild

The servers hold nothing that a script cannot load again, so they are meant to
be destroyed when a round of measuring ends and built again for the next.
Deallocated they still cost about 86 USD a month, for disks and addresses;
destroyed they cost nothing.

If the test domain's network is joined to this one (`infra/ssas-domain`,
"Reaching the dev servers"), part them there before a destroy here.

A change to a script in `cloud-init/` replaces that server at the next apply,
data and all.

## Starting and stopping

```
az vm list -g scoot-dev-rg -d --query "[].{name:name, state:powerState}" -o table
az vm start      --ids $(az vm list -g scoot-dev-rg --query "[].id" -o tsv)
az vm deallocate --ids $(az vm list -g scoot-dev-rg --query "[].id" -o tsv)
```

Deallocate, never just shut down: a VM stopped from inside Linux still bills.
After a start, SQL Server answers within a minute and Oracle within a few.

## Connecting

- **SQL Server**: port 1433, login `sa`. Every session is encrypted with a
  certificate SQL Server makes for itself, and makes anew at each start, so a
  scoot connection sets `trust_server_certificate: true`.
- **Oracle**: port 1521, service `FREEPDB1`, user `system`. The listener
  refuses a session without native encryption and checksums; scoot's default,
  `accepted`, gives it both.
- **SSH**: the dev machine's key, as the account in `admin_username`.
