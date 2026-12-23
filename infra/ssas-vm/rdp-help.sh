#!/bin/sh
# Prints what is needed to reach the VM over remote desktop from a laptop.
# Run it on the dev machine. The firewall admits only the dev machine, so the
# laptop tunnels through it over SSH. Nothing is changed and nothing is saved.
set -eu
cd "$(dirname "$0")"

vm_ip=$(terraform output -raw public_ip)
vm_user=$(terraform output -raw admin_username)

# Optional defaults, kept outside the repo: SSH_TARGET=user@host and SSH_PORT=n.
SSH_TARGET="$USER@$(hostname)"
SSH_PORT=22
# shellcheck source=/dev/null  # the file is the user's, outside the repository
[ ! -f "$HOME/ssas/rdp-help.env" ] || . "$HOME/ssas/rdp-help.env"

printf 'How do you SSH to this dev machine from the laptop (user@host)? [%s] ' "$SSH_TARGET"
read -r ssh_target
[ -n "$ssh_target" ] || ssh_target=$SSH_TARGET

printf 'SSH port of this dev machine? [%s] ' "$SSH_PORT"
read -r ssh_port
[ -n "$ssh_port" ] || ssh_port=$SSH_PORT

printf 'Local port on the laptop for the tunnel? [13389] '
read -r local_port
[ -n "$local_port" ] || local_port=13389

printf 'Print the Windows admin password to this terminal? [y/N] '
read -r show_password

echo
echo '1. On the laptop, open the tunnel and leave it running (Ctrl-C closes it):'
echo
echo "   ssh -N -p $ssh_port -L $local_port:$vm_ip:3389 $ssh_target"
echo
echo '2. In Windows App on the laptop, choose + then Add PC:'
echo
echo "   PC name:   localhost:$local_port"
echo "   Username:  $vm_user"
case "$show_password" in
    y | Y | yes) echo "   Password:  $(terraform output -raw admin_password)" ;;
    *) echo '   Password:  terraform output -raw admin_password' ;;
esac
echo
echo '3. On the VM, in PowerShell, follow the install log:'
echo
echo '   Get-Content C:\scoot\install.log -Wait -Tail 30'
echo
echo 'Close the window to leave. Do not shut Windows down from the Start menu.'
