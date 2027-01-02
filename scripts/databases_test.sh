#!/usr/bin/env bash
# Tests that the services of compose.yaml are the same from every worktree:
# two copies of the tree at the same commit give compose the same
# configuration hash for each service, which is what it compares to decide
# whether to recreate a container, and every file a service mounts is one
# `make databases-fixtures` put in place; and that `make databases` refuses to
# recreate a container that is there; and that a health check polls fast only
# while its service starts. Needs docker compose, jq and make; starts no
# container. Run: scripts/databases_test.sh
# Each check is given the status of the command or condition just before it,
# on purpose: the $? that SC2319 and SC2181 flag is what the check reads.
# shellcheck disable=SC2319,SC2181
set -uo pipefail
root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
fails=0
ran=0
check() { # check DESCRIPTION CONDITION-EXIT-STATUS
  ran=$((ran+1))
  if [ "$2" -eq 0 ]; then echo "ok   $1"; else echo "FAIL $1"; fails=$((fails+1)); fi
}
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT

# Two trees at the same commit, as two worktrees are.
for tree in a b; do
  mkdir -p "$T/$tree"
  (cd "$root" && git ls-files -z compose.yaml Makefile scripts internal/testdb/testdata \
    | tar --null -T - -cf -) | tar -xf - -C "$T/$tree"
done

# With the home the tests give compose, nothing else from this machine.
compose() { # compose TREE ARGS...
  local tree=$1; shift
  env -u SCOOT_TEST_FIXTURES -u XDG_CACHE_HOME HOME="$T/home" \
    docker compose -f "$T/$tree/compose.yaml" "$@"
}

compose a config --hash '*' >"$T/hash-a" && compose b config --hash '*' >"$T/hash-b"
check "compose reads compose.yaml" $?
[ -s "$T/hash-a" ] && cmp -s "$T/hash-a" "$T/hash-b"
check "every service has the same configuration hash from two trees" $?
if ! cmp -s "$T/hash-a" "$T/hash-b"; then diff "$T/hash-a" "$T/hash-b"; fi

# Every bind mount of a service `make databases` starts, as compose resolves it.
compose a config --format json >"$T/config.json"
jq -r '.services[] | (.volumes // [])[] | select(.type == "bind") | .source' "$T/config.json" >"$T/sources"
[ -s "$T/sources" ]
check "the services mount fixtures" $?
! grep -q "^$T/[ab]/" "$T/sources"
check "no service mounts a path inside the tree" $?

env -u SCOOT_TEST_FIXTURES -u XDG_CACHE_HOME HOME="$T/home" make -s -C "$T/a" databases-fixtures
check "make databases-fixtures fills the directory compose mounts" $?
missing=0
while read -r source; do
  [ -e "$source" ] || { echo "     missing: $source"; missing=1; }
done <"$T/sources"
check "every path a service mounts exists" "$missing"

# Each mounted file is the tree's fixture, byte for byte.
same=0
while read -r source; do
  rel=${source#"$T/home/.cache/scoot-test/"}
  if [ -d "$source" ]; then
    diff -r "$source" "$T/a/internal/testdb/testdata/$rel" >/dev/null || same=1
  else
    cmp -s "$source" "$T/a/internal/testdb/testdata/$rel" || same=1
  fi
done <"$T/sources"
check "each mounted path is the tree's fixture" "$same"

# A running container holds each file it mounts by inode: filling again, from
# another tree or after a fixture changes, writes in place.
file=$(while read -r s; do [ -f "$s" ] && echo "$s"; done <"$T/sources" | head -n 1)
[ -n "$file" ] || file=$T/none
before=$(stat -c %i "$file" 2>/dev/null || stat -f %i "$file")
rel=${file#"$T/home/.cache/scoot-test/"}
echo "# changed" >>"$T/b/internal/testdb/testdata/$rel"
env -u SCOOT_TEST_FIXTURES -u XDG_CACHE_HOME HOME="$T/home" make -s -C "$T/b" databases-fixtures
after=$(stat -c %i "$file" 2>/dev/null || stat -f %i "$file")
[ "$before" = "$after" ] && cmp -s "$file" "$T/b/internal/testdb/testdata/$rel"
check "filling again writes each file in place" $?

# SCOOT_TEST_FIXTURES moves the directory, for make and compose together.
SCOOT_TEST_FIXTURES="$T/elsewhere" make -s -C "$T/a" databases-fixtures \
  && SCOOT_TEST_FIXTURES="$T/elsewhere" docker compose -f "$T/a/compose.yaml" config --format json \
    | jq -r '.services[] | (.volumes // [])[] | select(.type == "bind") | .source' >"$T/moved"
moved=0
[ -s "$T/moved" ] || moved=1
while read -r source; do
  case $source in "$T/elsewhere/"*) [ -e "$source" ] || moved=1 ;; *) moved=1 ;; esac
done <"$T/moved"
check "SCOOT_TEST_FIXTURES moves the directory" "$moved"

# Each poll of a health check is a `docker exec`, for as long as the containers
# run, which is days: fast while a service starts, so that `make databases`
# does not wait for nothing, and slow once it is healthy. Of every service,
# the opt-in ones too. compose prints a duration as 1h2m3s.
compose a --profile '*' config --format json >"$T/all.json"
jq -r 'def seconds: [scan("([0-9.]+)(ms|h|m|s)") | (.[0] | tonumber) * {"h":3600,"m":60,"s":1,"ms":0.001}[.[1]]] | add // 0;
  .services | to_entries[] | .key as $name | (.value.healthcheck // {})
  | select(((.interval // "") | seconds) < 30 or ((.interval // "") | seconds) > 60
      or ((.start_interval // "") | seconds) < 2 or ((.start_interval // "") | seconds) > 5
      or ((.start_period // "") | seconds) < 60)
  | "     \($name): interval \(.interval), start_interval \(.start_interval), start_period \(.start_period)"' \
  "$T/all.json" >"$T/polls"
[ $? -eq 0 ] && [ "$(jq '.services | length' "$T/all.json")" -gt 9 ] && [ ! -s "$T/polls" ]
check "every health check polls each 2 to 5 s while its service starts, and each 30 to 60 s after" $?
cat "$T/polls"

# SQL Server is the first process of its container and reaps no child that is
# not its own, so a health check's sqlcmd that timed out would stay a zombie.
[ "$(jq -r '[.services[] | select(.image | test("mssql/server")) | .init] | tostring' "$T/all.json")" = '[true,true]' ]
check "each SQL Server runs under an init that reaps its health check" $?

# The guard, with a docker whose `ps` lists what the test says is there.
real=$(command -v docker)
mkdir -p "$T/bin"
cat >"$T/bin/docker" <<D
#!/usr/bin/env bash
if [ "\$1" = ps ]; then echo "\$*" >>"$T/ps"; cat "$T/there"; else exec "$real" "\$@"; fi
D
chmod +x "$T/bin/docker"
guard() { # guard VAR=VALUE...: make databases-guard in a tree, as a caller would
  env -u SCOOT_TEST_FIXTURES -u XDG_CACHE_HOME -u COMPOSE_PROJECT_NAME HOME="$T/home" PATH="$T/bin:$PATH" \
    make -s -C "$T/a" databases-guard "$@" >"$T/guard" 2>&1
}
: >"$T/there"
guard; check "guard: nothing there passes" $?
cp "$T/hash-a" "$T/there"
guard; check "guard: the same containers pass" $?
SCOOT_TEST_MSSQL_MEMORY_MB=16384 guard; [ $? -ne 0 ] && grep -q 'mssql2019' "$T/guard"
check "guard: another memory is refused, and the service named" $?
guard SCOOT_TEST_MSSQL_PORT=12433; [ $? -ne 0 ]
check "guard: another port is refused" $?
SCOOT_TEST_MSSQL_MEMORY_MB=16384 guard RECREATE=1
check "guard: RECREATE=1 lets it" $?
: >"$T/ps"; : >"$T/there"
guard DATABASE_SET=2 && grep -q 'compose.project=scoot-test-2 ' "$T/ps"
check "guard: DATABASE_SET=2 looks at a project of its own" $?
make -s -C "$T/a" databases-guard DATABASE_SET=12 >/dev/null 2>&1; [ $? -ne 0 ]
check "DATABASE_SET is 1 to 9" $?
grep -q 'SCOOT_TEST_MSSQL_PORT=12433 SCOOT_TEST_MSSQL2017_PORT=12434 SCOOT_TEST_ORACLE_PORT=12521' <<<"$(make -n -C "$T/a" databases DATABASE_SET=2 2>/dev/null)"
check "DATABASE_SET=2 has ports of its own" $?

# The opt-in Oracle: stop keeps its container and data, and down removes both
# and nothing of another service.
recipe() { make -n -C "$T/a" "$@" 2>/dev/null | grep 'docker compose'; }
grep -q ' stop oracle-codepage$' <<<"$(recipe database-codepage-stop)"
check "database-codepage-stop stops the opt-in Oracle alone and removes nothing" $?
grep -q ' down --volumes oracle-codepage$' <<<"$(recipe database-codepage-down)"
check "database-codepage-down removes the opt-in Oracle alone, with its data" $?

[ "$ran" -gt 0 ] || { echo "no check ran"; exit 1; }
[ "$fails" -eq 0 ] && echo pass
exit "$fails"
