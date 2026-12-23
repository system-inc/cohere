#!/bin/bash
# Lays out an installed cohere as npm does and runs launcher-review.py over it, on small projects it generates.
#
#     launcher-review.sh        run from the directory holding ./dist
#
# It judges a launcher under review and never gates anything: it prints PASS or FAIL per case and exits 0 whatever
# they say, so every leg of the rehearsal reports.
set -euo pipefail

scripts=$(cd "$(dirname "$0")" && pwd -P)
platform=$(node -p 'process.platform + "-" + process.arch')
base=$(cd "$(mktemp -d)" && pwd -P)
mkdir -p "$base/node_modules/@system-inc"
cp -R dist/cohere "dist/cohere-$platform" "$base/node_modules/@system-inc/"
if [ -f dist/cohere-dispatch ]; then cp dist/cohere-dispatch "$base/node_modules/@system-inc/"; fi

node_binary=$(node -p process.execPath)
python=python3
if [ "$(node -p process.platform)" = win32 ]; then
    base=$(cygpath -m "$base")
    python=python
fi
"$python" -X utf8 "$scripts/launcher-review.py" "$base" "$node_binary" "$platform"
