#!/bin/bash
# Proves on a Mac, with Apple's own codesign, that a staged Mac package's binaries are signed and that Apple notarized
# them, whichever machine signed them (#hhxxbsy).
#
#     check-mac-signature.sh <platform>          reads ./dist/cohere-<platform>/bin
#
# Each case prints `PASS` or `FAIL`: both binaries carry a signature that verifies, by a Developer ID certificate, with
# the hardened runtime, and meet the requirement `notarized`, which codesign asks Apple about; and a copy of cohere
# signed ad hoc is refused, so the check is seen refusing on every release that passes it.
set -euo pipefail

binaries="dist/cohere-$1/bin"
failed=0

# notarized says whether codesign finds a file signed and notarized. codesign asks Apple over the network, so a refusal
# is asked once more, and one that holds is said in the second answer's words.
notarized() {
    codesign --verify --strict --check-notarization -R=notarized "$1" > /dev/null 2>&1 && return 0
    sleep "${NOTARIZED_RETRY_SECONDS:-10}"
    codesign --verify --strict --check-notarization -R=notarized "$1" 2>&1
}

for binary in cohere cohere-swift; do
    said=$(codesign --display --verbose=2 "$binaries/$binary" 2>&1) || true
    if ! grep -q '^Authority=Developer ID Application: ' <<< "$said" || ! grep -q 'flags=.*(runtime)' <<< "$said"; then
        echo "FAIL $binary is not signed by a Developer ID certificate for the hardened runtime:"
        echo "$said"
        failed=1
    elif ! refusal=$(notarized "$binaries/$binary"); then
        echo "FAIL $binary is signed and not notarized: $refusal"
        failed=1
    else
        echo "PASS $binary is signed with a Developer ID, for the hardened runtime, and notarized by Apple"
    fi
done

copy=$(mktemp)
cp "$binaries/cohere" "$copy"
codesign --force --sign - "$copy" 2> /dev/null
if notarized "$copy" > /dev/null; then
    echo "FAIL a copy signed ad hoc passes as notarized, so the check above shows nothing"
    failed=1
else
    echo "PASS a copy signed ad hoc is refused"
fi
rm "$copy"

exit "$failed"
