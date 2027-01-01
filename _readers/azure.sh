#!/usr/bin/env bash
# azure.sh STEP [ARGUMENT...]
#
# The steps of the network timing (#550) that run inside an Azure VM, through
# `az vm run-command`. Read docs/agents/ssas-vm.md first: each step but the
# two that only look changes a machine and is the owner's yes. No password
# passes through here.
#
#   bench ROWS DATABASE READERS   the SSAS VM: make a Tabular bench database
#   client-provider               the client: install MSOLAP and make C:\scoot-ssas writable
#   client-build COMMIT           the client: build the harness's programs from the public repository
#   restore-cube URL READERS      the SSAS VM: restore the larger cube's backup from inside the network
#   sampler-start [HOURS]         the SSAS VM: start the sampler of the server's CPU
#   sampler-stop                  the SSAS VM: stop it and remove its files
#   server-cpu WINDOWS            the SSAS VM: the CPU used in each stretch (looks only)
#   fetch ssas|client PATH OUT    either VM: copy a small file here (looks only)
set -euo pipefail
cd "$(dirname "$0")"
ssas=(--resource-group scoot-ssas-rg --name scoot-ssas-vm)
client=(--resource-group scoot-ssas-domain-rg --name scoot-ssas-domain-client)

run() { # run ssas|client SCRIPT [NAME=VALUE...]
    local -n vm=$1
    local script=$2
    shift 2
    local parameters=()
    [ $# -eq 0 ] || parameters=(--parameters "$@")
    az vm run-command invoke "${vm[@]}" --command-id RunPowerShellScript --scripts "@$script" "${parameters[@]}" --query 'value[].message' --output tsv
}

step=${1:-}
shift || true
case "$step" in
    bench) run ssas bench-databases.ps1 "Rows=$1" "Database=$2" "Readers=$3" ;;
    client-provider) run client azure/client-provider.ps1 ;;
    client-build) run client client-setup.ps1 "Commit=$1" ;;
    restore-cube) run ssas azure/restore-cube.ps1 "Url=$1" "Readers=$2" ;;
    sampler-start) run ssas azure/sampler-start.ps1 "Hours=${1:-8}" ;;
    sampler-stop) run ssas azure/sampler-stop.ps1 ;;
    server-cpu) run ssas azure/server-cpu.ps1 "Windows=$1" ;;
    fetch)
        machine=$1 path=$2 out=$3
        first=$(run "$machine" azure/fetch.ps1 "Path=$path" Piece=0)
        pieces=$(printf '%s\n' "$first" | sed -n 's/^PIECE 0 OF \([0-9]*\).*/\1/p' | head -1)
        [ -n "$pieces" ] || { echo "azure.sh: the file was not read: $first" >&2; exit 1; }
        text=$(printf '%s\n' "$first" | grep -v '^PIECE' | tr -d '\r\n ')
        for ((i = 1; i < pieces; i++)); do
            text+=$(run "$machine" azure/fetch.ps1 "Path=$path" "Piece=$i" | grep -v '^PIECE' | tr -d '\r\n ')
        done
        printf '%s' "$text" | base64 -d | gunzip >"$out"
        echo "read $(wc -c <"$out") bytes in $pieces pieces"
        ;;
    *) sed -n '2,17p' "$0" >&2; exit 2 ;;
esac
