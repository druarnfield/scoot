#!/usr/bin/env bash
# Tests ssas-documents.sh against throwaway modules: it passes only when the
# committed cases are what the program makes. Needs go.
# Run: scripts/ssas-documents_test.sh
set -uo pipefail
script=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/ssas-documents.sh
fails=0
ran=0
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT

# module NAME IMPORT BODY: a module whose program runs BODY with the folder
# it is given in dir.
module() {
  mkdir -p "$T/$1"
  printf 'module example.test/%s\n\ngo 1.24\n' "$1" >"$T/$1/go.mod"
  cat >"$T/$1/main.go" <<GO
package main

import (
	"os"
	"path/filepath"
	$2
)

func main() {
	dir := os.Args[1]
	_ = filepath.Join
	$3
}
GO
}

two='_ = os.MkdirAll(filepath.Join(dir, "decompress"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "decompress", "one.compressed"), []byte{1, 2}, 0o644)
	_ = os.WriteFile(filepath.Join(dir, "decompress", "one.original"), nil, 0o644)'
module good '' "$two"
module silent '' ''
module outside '"golang.org/x/text/width"' "_ = width.Narrow
	$two"

# committed NAME: a folder of committed cases as the good program makes them,
# with the README.md and the .gitattributes that are the repository's.
committed() {
  mkdir -p "$T/$1/decompress"
  printf '\001\002' >"$T/$1/decompress/one.compressed"
  : >"$T/$1/decompress/one.original"
  echo "what a case is" >"$T/$1/README.md"
  echo "decompress/* binary" >"$T/$1/.gitattributes"
}

# expect WANT DESCRIPTION MODULE CASES: WANT is pass or fail.
expect() {
  local want=$1 what=$2 got=pass out
  ran=$((ran+1))
  out=$("$script" "$T/$3" "$T/$4" 2>&1) || got=fail
  if [ "$got" = "$want" ]; then echo "ok   $what"
  else echo "FAIL $what: it was a $got, want a $want: $out"; fails=$((fails+1)); fi
}

committed same
expect pass "the committed cases are what the program makes" good same

committed changed; printf '\001\003' >"$T/changed/decompress/one.compressed"
expect fail "a committed case differs" good changed

committed fewer; rm "$T/fewer/decompress/one.original"
expect fail "a case the program makes is not committed" good fewer

committed more; : >"$T/more/decompress/two.original"
expect fail "a committed case the program does not make" good more

expect fail "the program writes no case" silent same
expect fail "the module imports outside the standard library" outside same
expect fail "there is no module" nowhere same

echo "$ran cases, $fails failed"
[ "$ran" -eq 7 ] && [ "$fails" -eq 0 ]
