#!/usr/bin/env bash
# Refuses to go on when compose would recreate a test database that is already
# there. The containers serve every worktree and every agent on the machine,
# and compose recreates one, with its data, as soon as a port, the memory, the
# password or compose.yaml itself differs from what it was made with.
# `make databases` runs it before it starts them.
#
#   scripts/databases-guard.sh COMPOSE-COMMAND...
#
# RECREATE=1 lets it happen. Containers that are not there yet are no concern
# of this check, so a clean machine and GitHub Actions always pass.
set -euo pipefail
[ $# -ge 1 ] || { sed -n '2,12p' "$0"; exit 2; }
[ "${RECREATE:-}" != 1 ] || exit 0

project=$("$@" config --format json | jq -r .name)
there=$(docker ps --all --filter "label=com.docker.compose.project=$project" \
  --format '{{.Label "com.docker.compose.service"}} {{.Label "com.docker.compose.config-hash"}}')
[ -n "$there" ] || exit 0
wanted=$("$@" config --hash '*')

changed=""
while read -r service hash; do
  now=$(awk -v s="$service" '$1 == s { print $2 }' <<<"$wanted")
  # A service this command does not start (another profile) is left alone.
  if [ -n "$now" ] && [ "$now" != "$hash" ]; then changed="$changed $service"; fi
done <<<"$there"
[ -n "$changed" ] || exit 0

cat >&2 <<MESSAGE
STOP this would recreate test databases that are in use by every worktree of
this machine (compose project $project):$changed
Their definition differs from the one they were made with: a SCOOT_TEST_*
variable is set, or compose.yaml has changed.
  - For databases of your own, leave these alone and use another set:
      make <target> DATABASE_SET=2
  - To recreate these, when nobody is using them:
      make databases RECREATE=1
MESSAGE
exit 1
