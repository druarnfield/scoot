#!/usr/bin/env bash
# runner.sh
#
# Serve full-run requests: an implementer touches $AGENT_STATE/queue/<ticket>;
# this removes the file and starts ci.sh for that ticket in the background.
# Runs go in parallel (they run on GitHub Actions, not on this machine).
# Leave it running in its own pane for the length of the run; Ctrl-C stops it.
#
# Environment: AGENT_STATE (required), SCOOT_REPO, SSH_AUTH_SOCK.
set -euo pipefail
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
# shellcheck source=lib.sh
. "$here/lib.sh"
while :; do
  for req in "$AGENT_STATE"/queue/*; do
    [ -e "$req" ] || continue
    n=$(basename "$req")
    rm -f "$req"
    bash "$here/ci.sh" "$n" >>"$AGENT_STATE/logs/ci.log" 2>&1 &
  done
  sleep 10
done
