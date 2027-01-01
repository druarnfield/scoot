#!/bin/sh
# domain.sh STEP
#
# Runs one step of building or undoing the test domain, inside a VM, with
# `az vm run-command`. The owner's to run, and nobody else's: every step but
# the two that only look changes a machine. Read README.md for the order, and
# for what must be running. Each password is read here from `terraform output`
# and is not printed.
#
#   promote          the domain controller: make the domain, restart
#   accounts         the domain controller: the two accounts, the DNS forwarder
#   join-client      the client: join the domain, restart
#   client-setup     the client: remote desktop for the reader, the Microsoft client
#   join-ssas        the SSAS VM: join the domain, restart
#   spns add|remove|list|add-browser
#                    the domain controller: the SPNs of the SSAS services
#   ssas-roles [remove]
#                    the SSAS VM: the reader's role on each sample database
#   unjoin-ssas      the SSAS VM: leave the domain, restart
#   forget-ssas      the domain controller: remove the SSAS VM's account
#   status           the domain controller: what the domain holds (looks only)
#   ssas-status      the SSAS VM: what bears on its old logins (looks only)
#   rdp              how to reach the client over remote desktop (prints only)
set -eu
cd "$(dirname "$0")"

usage() {
    sed -n '2,24p' "$0" >&2
    exit 2
}
[ $# -ge 1 ] || usage
step=$1
shift

out() { terraform output -raw "$1"; }
out_of() { terraform output -json "$1" | jq -er ".$2"; }

# run MACHINE SCRIPT [NAME=VALUE...]: runs scripts/SCRIPT on dc, client or ssas.
run() {
    machine=$1
    script=$2
    shift 2
    case "$machine" in
        ssas)
            group=$(out ssas_resource_group)
            vm=$(out ssas_vm_name)
            ;;
        *)
            group=$(out resource_group)
            vm=$(out_of vm_names "$machine")
            ;;
    esac
    echo "--- $script on $vm" >&2
    if [ $# -gt 0 ]; then
        az vm run-command invoke --resource-group "$group" --name "$vm" \
            --command-id RunPowerShellScript --scripts "@scripts/$script" \
            --parameters "$@" --query 'value[].message' --output tsv
    else
        az vm run-command invoke --resource-group "$group" --name "$vm" \
            --command-id RunPowerShellScript --scripts "@scripts/$script" \
            --query 'value[].message' --output tsv
    fi
}

confirm() {
    printf '%s [y/N] ' "$1" >&2
    read -r answer
    case "$answer" in
        y | Y | yes) ;;
        *)
            echo 'nothing was done' >&2
            exit 1
            ;;
    esac
}

join() {
    run "$1" join.ps1 "DomainName=$(out domain_name)" "DcAddress=$(out_of private_ips dc)" \
        JoinUser=scootjoin "JoinPassword=$(out_of domain_passwords join)"
    run dc host-record.ps1 "Name=$2" "Address=$(out_of private_ips "$1")"
}

case "$step" in
    promote)
        run dc promote.ps1 "DomainName=$(out domain_name)" "NetbiosName=$(out domain_netbios_name)" \
            "DsrmPassword=$(out_of domain_passwords dsrm)"
        ;;
    accounts)
        run dc accounts.ps1 "ReaderPassword=$(out_of domain_passwords reader)" \
            "JoinPassword=$(out_of domain_passwords join)"
        ;;
    join-client)
        join client scoot-client
        ;;
    client-setup)
        run client client-setup.ps1 "NetbiosName=$(out domain_netbios_name)"
        ;;
    join-ssas)
        echo 'This changes the only SSAS server the live tests and the network timing use.' >&2
        echo 'README.md, "Joining the SSAS VM", has what comes before it.' >&2
        confirm 'Join the SSAS VM to the domain and restart it?'
        join ssas "$(out ssas_computer_name)"
        ;;
    spns)
        case "${1:-}" in
            add | remove | list) run dc spn.ps1 "Action=$1" "Computer=$(out ssas_computer_name)" ;;
            add-browser) run dc spn.ps1 Action=add "Computer=$(out ssas_computer_name)" Browser=true ;;
            *) usage ;;
        esac
        ;;
    ssas-roles)
        member="$(out domain_netbios_name)\\scootreader"
        case "${1:-}" in
            '') run ssas ssas-reader-role.ps1 "Member=$member" ;;
            remove) run ssas ssas-reader-role.ps1 "Member=$member" Remove=true ;;
            *) usage ;;
        esac
        ;;
    unjoin-ssas)
        confirm 'Take the SSAS VM out of the domain and restart it?'
        run ssas unjoin.ps1
        ;;
    forget-ssas)
        run dc forget.ps1 "Computer=$(out ssas_computer_name)"
        ;;
    status)
        run dc status.ps1
        ;;
    ssas-status)
        run ssas member-status.ps1
        ;;
    rdp)
        cat <<TEXT
The firewall admits only the dev machine, so a laptop tunnels through it.

1. On the laptop, open the tunnel and leave it running:

   ssh -N -L 13390:$(out client_public_ip):3389 <user>@<the dev machine>

2. In Windows App, add a PC:

   PC name:   localhost:13390
   Username:  $(out domain_netbios_name)\\scootreader  (the ordinary user scoot runs as)
              or $(out admin_username)  (the client's own administrator)
   Password:  terraform output -json domain_passwords | jq -r .reader
              or terraform output -json admin_passwords | jq -r .client

The domain controller must be running for the domain user to log on.
Close the window to leave. Do not shut Windows down from the Start menu.
TEXT
        ;;
    *) usage ;;
esac
