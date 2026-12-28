#!/usr/bin/env bash
# The proof of the Excel format reader outside the pull-request suite (ADR
# 0027): the public workbooks of internal/workbook/proof/files.tsv, fetched
# against their checksums into DIR and never committed, read by scoot's
# reader both ways (the tokenizer and encoding/xml), and compared cell by
# cell with a parser that shares no code with any Go reader. The encrypted
# ones among them are decrypted, each to the hash stored beside it, which is
# what another implementation decrypts it to.
#
# Run: scripts/workbook-proof.sh DIR
# DIR must be outside every git repository. It needs the network and
# python3, and takes a few minutes. It exits 0 only if every file was
# fetched, read and compared with no difference.
set -euo pipefail
dir=${1:?usage: scripts/workbook-proof.sh DIR (a folder outside the repo)}
root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
proof="$root/internal/workbook/proof"
mkdir -p "$dir"
dir=$(cd "$dir" && pwd)

echo "== fetching the public workbooks into $dir/files"
python3 -I "$proof/fetch.py" "$dir/files"

echo "== reading each by the tokenizer and through encoding/xml"
rm -rf "$dir/dumps"
mkdir -p "$dir/dumps"
(cd "$root" && SCOOT_WORKBOOKS="$dir/files" SCOOT_WORKBOOK_DUMPS="$dir/dumps" \
  go test ./internal/workbook -count=1 -timeout 30m -v \
  -run '^TestThePublicWorkbooksReadTheSameByTheTokenizerAndThroughEncodingXML$' |
  tee "$dir/go-test.log" | grep -E '^(---|ok|FAIL|panic|\s+public_test\.go)')
# A skipped test is no proof.
grep -q -- '^--- PASS: TestThePublicWorkbooksReadTheSameByTheTokenizerAndThroughEncodingXML' "$dir/go-test.log" ||
  { echo "the reader's test did not pass: see $dir/go-test.log" >&2; exit 1; }

echo "== decrypting each real encrypted workbook to its stored hash"
(cd "$root" && SCOOT_WORKBOOKS="$dir/files" \
  go test ./internal/workbook -count=1 -timeout 10m -v \
  -run '^TestTheRealEncryptedWorkbooksDecryptToTheirStoredHashes$' |
  tee "$dir/go-test-encrypted.log" | grep -E '^(---|ok|FAIL|panic|\s+encrypted_public_test\.go)')
grep -q -- '^--- PASS: TestTheRealEncryptedWorkbooksDecryptToTheirStoredHashes' "$dir/go-test-encrypted.log" ||
  { echo "the encrypted workbooks' test did not pass: see $dir/go-test-encrypted.log" >&2; exit 1; }

echo "== comparing each with the independent parser"
python3 -I "$proof/compare.py" "$dir/files" "$dir/dumps"
