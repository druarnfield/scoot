#!/usr/bin/env bash
# linux.sh MODE WORK [ROUNDS] [DATABASE]
#
# The Linux binary's reads of the network timing (#550), from the dev machine
# against the SSAS test VM: scoot's four arms on each statement of a mode,
# one line of JSON a read in WORK/results.jsonl. Run through the VM's wrapper,
# which gives the address and the account and keeps both out of what is
# printed:
#
#   scripts/ssas-vm.sh --file-variables _readers/linux.sh tabular /path/to/work 3 bench1m
#
# Read docs/agents/ssas-vm.md first: the VM must be running, which is the
# owner's yes, and every byte read leaves Azure. WORK is outside the repo:
# the lines hold no address, but the programs are large.
#
# With CLIENT set to user@host of a Linux VM inside Azure (a dev server,
# docs/agents/dev-servers.md, over the peering of infra/ssas-domain), the
# programs are built here, copied to /tmp/scoot-550 there and each read is
# run there over SSH, against SERVER, the SSAS VM's private address. The
# account and its password go down the SSH session's input for each read:
# they are on no command line and in no file there. ONLY is a pattern of
# statement file names ("*.mdx"), STATEMENTS another directory of them. Nothing else on that VM
# is touched, and the directory is removed at the end.
set -euo pipefail
mode=$1 work=$2 rounds=${3:-3} database=${4:-}
here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/.." && pwd)
mkdir -p "$work"

case "$mode" in
    tabular) port=$SSAS_TABULAR_PORT; database=${database:-bench} ;;
    multidimensional) port=$SSAS_MULTIDIMENSIONAL_PORT; database=${database:-$SSAS_MULTIDIMENSIONAL_DATABASE} ;;
    *) echo "MODE is tabular or multidimensional" >&2; exit 2 ;;
esac

# The release's reader from its tag, and this branch's with the decode stage.
# With CLIENT they are built as the release's image is, in the base stage of
# the Dockerfile (Enterprise Linux 9, its GCC, the pinned Go), so that they
# run on an older Linux than this one.
build() { # build DIRECTORY COMMIT OUT [FLAG...]
    local directory=$1 commit=$2 out=$3
    shift 3
    if [ -z "${CLIENT:-}" ]; then
        (cd "$directory" && go build -trimpath -buildvcs=false -ldflags="-X main.commit=$commit" "$@" -o "$work/$out" ./_readers/scootread)
        return
    fi
    docker image inspect scoot-550-base >/dev/null 2>&1 || docker build -q --target base -t scoot-550-base "$root" >/dev/null
    docker run --rm -u "$(id -u):$(id -g)" -e HOME=/tmp -e GOPATH=/tmp/go -e GOCACHE=/tmp/cache -e GOFLAGS=-modcacherw \
        -v "$directory:/src" -v "$work:/out" -v scoot-550-go:/tmp/go -v scoot-550-cache:/tmp/cache -w /src scoot-550-base \
        go build -trimpath -buildvcs=false -ldflags="-X main.commit=$commit" "$@" -o "/out/$out" ./_readers/scootread
}
if [ ! -x "$work/scootread-0.3.2" ]; then
    rm -rf "$work/v032"
    git -C "$root" worktree add --detach "$work/v032" v0.3.2 >/dev/null 2>&1
    mkdir -p "$work/v032/_readers"
    cp -r "$here/scootread" "$work/v032/_readers/"
    build "$work/v032" "$(git -C "$root" rev-parse 'v0.3.2^{commit}')" scootread-0.3.2
    git -C "$root" worktree remove --force "$work/v032"
fi
build "$root" "$(git -C "$root" rev-parse HEAD)" scootread-decode -tags decode

client=${CLIENT:-}
server=${SERVER:-$SCOOT_TEST_SSAS_HOST}
there=/tmp/scoot-550
ssh_options=(-o BatchMode=yes -o StrictHostKeyChecking=accept-new -o ServerAliveInterval=30)
if [ -n "$client" ]; then
    [ -n "${SERVER:-}" ] || { echo "CLIENT needs SERVER, the SSAS VM's private address" >&2; exit 2; }
    ssh "${ssh_options[@]}" "$client" "mkdir -p $there/duck"
    scp -q "${ssh_options[@]}" "$work/scootread-0.3.2" "$work/scootread-decode" "$here/statements/${STATEMENTS:-$mode}"/* "$client:$there/"
    trap 'ssh "${ssh_options[@]}" "$client" "rm -rf $there"' EXIT
fi

# run_program PROGRAM ARGUMENT...: here, or on the client with the account
# read from its input. The result's JSON is what it prints.
run_program() {
    local program=$1
    shift
    if [ -z "$client" ]; then
        "$work/$program" -tmp "$work/duck" "$@"
        return
    fi
    local quoted
    quoted=$(printf '%q ' "$@")
    printf '%s\n%s\n' "$SCOOT_TEST_SSAS_USER" "$SCOOT_TEST_SSAS_PASSWORD" |
        ssh "${ssh_options[@]}" "$client" "IFS= read -r SCOOT_TEST_SSAS_USER; IFS= read -r SCOOT_TEST_SSAS_PASSWORD; export SCOOT_TEST_SSAS_USER SCOOT_TEST_SSAS_PASSWORD; cd $there && ./$program -tmp $there/duck $quoted"
}

arms=(0.3.2 decode xpress xpress-copies)
n=0
# read_one ARM STATEMENT KIND ROUND TURN [ARGUMENT...]
read_one() {
    local arm=$1 statement=$2 kind=$3 round=$4 turn=$5
    shift 5
    local program=scootread-decode more=()
    case "$arm" in
        0.3.2) program=scootread-0.3.2 ;;
        xpress) more=(-compress xpress) ;;
        xpress-copies) more=(-compress xpress-copies) ;;
    esac
    local language=dax
    [[ $statement == *.mdx ]] && language=mdx
    n=$((n + 1))
    local json=$work/read-$n.json started
    started=$(date -u +%Y-%m-%dT%H:%M:%SZ)
    local file=$statement
    [ -z "$client" ] || file=$(basename "$statement")
    if ! run_program "$program" -host "$server" -port "$port" -database "$database" -statement "$file" -language "$language" \
        -variant "$kind" "${more[@]}" "$@" >"$json"; then
        echo "FAILED: $arm ($kind) of $(basename "$statement")"
        echo "$(basename "$statement") $arm $kind" >>"$work/failed.txt"
        return 0
    fi
    jq -c --arg arm "$arm" --arg kind "$kind" --arg mode "$mode" --arg statement "$(basename "$statement")" --arg started "$started" \
        --argjson round "$round" --argjson turn "$turn" \
        '. + {arm: $arm, kind: $kind, mode: $mode, statement: $statement, round: $round, turn: $turn, started: $started}' "$json" >>"$work/results.jsonl"
    printf '%-14s %-22s %-16s round %2d: %9d rows in %7.2fs, %6.1f MiB received\n' "$arm" "$kind" "$(basename "$statement")" "$round" \
        "$(jq .rows "$json")" "$(jq .total_s "$json")" "$(jq '.wire_bytes / 1048576' "$json")"
}

run_program scootread-decode -mode link -host "$server" -port "$port" >"$work/link.json"
# shellcheck disable=SC2016 # the commands are for the other machine's shell
where() { if [ -n "$client" ]; then ssh "${ssh_options[@]}" "$client" "$1"; else bash -c "$1"; fi; }
jq -c --arg mode "$mode" --arg database "$database" --arg processor "$(where "grep -m1 'model name' /proc/cpuinfo | cut -d: -f2- | xargs")" \
    --argjson cores "$(where nproc)" --argjson rounds "$rounds" \
    '{mode: $mode, database: $database, processor: $processor, cores: $cores, rounds: $rounds, remote: true, connect_rtt_ms, connect_rtt_min_ms}' "$work/link.json" >"$work/machine.json"

for statement in "$here/statements/${STATEMENTS:-$mode}"/${ONLY:-*}; do
    echo "--- $(basename "$statement")"
    digests=
    for arm in "${arms[@]}"; do
        read_one "$arm" "$statement" 'values, as text' 0 0 -mode client -digest
        digests+="$(jq -r .digest "$work/read-$n.json" 2>/dev/null) "
    done
    same=$(printf '%s\n' $digests | sort -u | wc -l)
    jq -cn --arg statement "$(basename "$statement")" --arg mode "$mode" --argjson agree "$([ "$same" = 1 ] && echo true || echo false)" \
        --argjson rows "$(jq .rows "$work/read-$n.json")" '{statement: $statement, mode: $mode, rows: $rows, arms_agree: $agree}' >>"$work/values.jsonl"
    [ "$same" = 1 ] || echo "VALUES DIFFER between scoot's arms on $(basename "$statement")"
    for arm in "${arms[@]}"; do read_one "$arm" "$statement" first 0 0; done
    for round in $(seq 1 "$rounds"); do
        for i in 0 1 2 3; do
            read_one "${arms[$(((i + round - 1) % 4))]}" "$statement" counted "$round" $((i + 1))
        done
    done
    for arm in 0.3.2 xpress xpress-copies; do read_one "$arm" "$statement" 'client, rows dropped' 1 0 -mode client; done
done
(cd "$root" && go run ./_readers/summary "$work/results.jsonl" "$work/machine.json" "$work/values.jsonl") >"$work/summary.md"
echo "the tables are in summary.md of the work directory"
