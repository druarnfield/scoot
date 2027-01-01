# SSAS test VM

Terraform and an install script for the Windows VM on Azure that runs SSAS for
the XMLA client's tests: a Tabular default instance and a Multidimensional
named instance.

Agents: read `docs/agents/ssas-vm.md` first. It says what may and may not be
done with this VM.

Nothing that identifies the instance is in this directory. The subscription id,
the dev machine's IP, the passwords and the Terraform state all live in
`~/ssas/` on the dev machine.

## Terraform

Run from this directory.

```
terraform init -backend-config="path=$HOME/ssas/terraform.tfstate"
terraform plan -var-file="$HOME/ssas/terraform.tfvars"
```

`terraform apply` and `terraform destroy` are run by the owner only.

While the test domain of `infra/ssas-domain` exists, its two machines sit in
this network, and Azure will not destroy the network under them: destroy that
configuration first. If the VM here is rebuilt while it is a member of that
domain, it is removed from the domain and joined again, as that README says.

## Installing SSAS

Once, after the VM is first built, and again after any change to `install.ps1`.
Run by the owner. It takes 20 to 30 minutes.

```
az vm run-command invoke \
  --resource-group scoot-ssas-rg --name scoot-ssas-vm \
  --command-id RunPowerShellScript --scripts @install.ps1 \
  --parameters "NtlmPassword=$(terraform output -raw ssas_password)"
```

## After a rebuild or a new password

`~/ssas/connection.env` holds the address and the NTLM account for tests. It is
written by hand from `terraform output`; rewrite it when either changes.

## Remote desktop

`./rdp-help.sh` prints the SSH tunnel and the settings for a laptop. The
firewall admits only the dev machine, so the laptop goes through it.

## Starting and stopping

```
az vm start      --resource-group scoot-ssas-rg --name scoot-ssas-vm
az vm deallocate --resource-group scoot-ssas-rg --name scoot-ssas-vm
```

Deallocate, never just shut down: a VM stopped from inside Windows still bills.
