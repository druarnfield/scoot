#!/usr/bin/env bash
# PROTOTYPE. Usage: ./run.sh tab|md|lookup <probe flags...>. Reads ~/ssas/connection.env; prints nothing from it.
set -eu
set -a; . ~/ssas/connection.env; set +a
target=$1; shift
case $target in
  tab)    exec "${PROBE:-./probe}" -addr "$SSAS_HOST:$SSAS_TABULAR_PORT" -catalog "$SSAS_TABULAR_DATABASE" -mode tabular "$@" ;;
  md)     exec "${PROBE:-./probe}" -addr "$SSAS_HOST:$SSAS_MULTIDIMENSIONAL_PORT" -catalog "$SSAS_MULTIDIMENSIONAL_DATABASE" -mode md "$@" ;;
  lookup) exec "${PROBE:-./probe}" -addr "$SSAS_HOST:$SSAS_LOOKUP_PORT" "$@" ;;
esac
