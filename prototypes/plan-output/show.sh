#!/bin/sh
d=$(dirname "$0")
case "$1" in a|b|c) cat "$d/variant-$1.txt";; json) cat "$d/plan.json";; *) echo "usage: show.sh a|b|c|json";; esac
