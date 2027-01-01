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
if [ ! -x "$work/scootread-0.3.2" ]; then
    rm -rf "$work/v032"
    git -C "$root" worktree add --detach "$work/v032" v0.3.2 >/dev/null
    mkdir -p "$work/v032/_readers"
    cp -r "$here/scootread" "$work/v032/_readers/"
    (cd "$work/v032" && go build -trimpath -buildvcs=false -ldflags="-X main.commit=$(git -C "$root" rev-parse 'v0.3.2^{commit}')" -o "$work/scootread-0.3.2" ./_readers/scootread)
    git -C "$root" worktree remove --force "$work/v032"
fi
(cd "$root" && go build -tags decode -trimpath -buildvcs=false -ldflags="-X main.commit=$(git rev-parse HEAD)" -o "$work/scootread-decode" ./_readers/scootread)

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
    if ! "$work/$program" -host "$SCOOT_TEST_SSAS_HOST" -port "$port" -database "$database" -statement "$statement" -language "$language" \
        -json "$json" -variant "$kind" -tmp "$work/duck" "${more[@]}" "$@" >/dev/null; then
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

"$work/scootread-decode" -mode link -host "$SCOOT_TEST_SSAS_HOST" -port "$port" -json "$work/link.json" >/dev/null
jq -c --arg mode "$mode" --arg database "$database" --arg processor "$(grep -m1 'model name' /proc/cpuinfo | cut -d: -f2- | xargs)" \
    --argjson cores "$(nproc)" --argjson rounds "$rounds" \
    '{mode: $mode, database: $database, processor: $processor, cores: $cores, rounds: $rounds, remote: true, connect_rtt_ms, connect_rtt_min_ms}' "$work/link.json" >"$work/machine.json"

for statement in "$here/statements/$mode"/*; do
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
