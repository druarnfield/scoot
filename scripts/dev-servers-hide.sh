# shellcheck shell=bash
# Sourced by the scripts that keep the dev servers' addresses and passwords out
# of what they print: an address reads as the server's name, a password and the
# SSH user as (hidden). The values are the SCOOT_DEV_* of connection.env, which
# the script that sources this has exported.

# Reads the values from its environment, so that no process has one among its
# arguments. The longest goes first: one address can start another. An
# interrupt is for the command, whose last words are still to be printed.
hide() {
  trap '' INT TERM
  exec awk '
    function hides(name, as) { if (ENVIRON[name] != "") { value[++n] = ENVIRON[name]; word[n] = as } }
    BEGIN {
      hides("SCOOT_DEV_TARGET_HOST", "target"); hides("SCOOT_DEV_MSSQL_HOST", "mssql"); hides("SCOOT_DEV_ORACLE_HOST", "oracle")
      hides("SCOOT_DEV_TARGET_PASSWORD", "(hidden)"); hides("SCOOT_DEV_MSSQL_PASSWORD", "(hidden)")
      hides("SCOOT_DEV_ORACLE_PASSWORD", "(hidden)"); hides("SCOOT_DEV_SSH_USER", "(hidden)")
      for (i = 1; i <= n; i++) for (j = i + 1; j <= n; j++) if (length(value[j]) > length(value[i])) {
        t = value[i]; value[i] = value[j]; value[j] = t; t = word[i]; word[i] = word[j]; word[j] = t
      }
    }
    {
      line = $0
      for (i = 1; i <= n; i++) {
        done = ""
        while (at = index(line, value[i])) { done = done substr(line, 1, at - 1) word[i]; line = substr(line, at + length(value[i])) }
        line = done line
      }
      print line; fflush()
    }'
}
# Runs a command with each of its two outputs hidden, and each still its own.
# With pipefail set, as the caller must have it, the status is the command's.
hidden() {
  { "$@" 2>&1 1>&3 3>&- | hide >&2 3>&-; } 3>&1 | hide
}
