#!/bin/bash
# Stages one Mac platform package on Linux: cross-builds cohere, takes the cohere-swift a Mac built, signs both and has
# Apple notarize both (#hhxxbsy).
#
#     stage-mac-on-linux.sh <steward> <rcodesign> <target> <version> <swift>
#     stage-mac-on-linux.sh "$HOME/steward-gate/steward" "$signer" darwin/arm64 0.2.1700 "$RUNNER_TEMP/built/dist"
#
# <swift> is the output of `steward release --stage swift` on a Mac. The package is written to ./dist.
#
# The certificate and the notary key come in the environment, by the names release.yml's secrets have. They are written
# to files only this account can read, in a directory of their own that is emptied as this ends, and taken out of the
# environment before anything is built, so no build step is handed them. Without a certificate it stops, since a package
# signed by nobody is not what a release asked for. Without a notary key it signs and says so, which is how a rehearsal
# runs it; the Macs that prove each package refuse one Apple hasn't notarized.
set -euo pipefail

steward=$1
signer=$2
target=$3
version=$4
swift=$5

if [ -z "${MACOS_CERTIFICATE:-}" ] || [ -z "${MACOS_CERTIFICATE_PASSWORD:-}" ]; then
    echo "stage-mac-on-linux: no certificate and password to sign with, so nothing is staged" >&2
    exit 1
fi

umask 077
secrets=$(mktemp -d)
forget() {
    rm -f "$secrets/certificate.p12" "$secrets/password" "$secrets/key.p8" "$secrets/notary.json"
    rmdir "$secrets"
}
trap forget EXIT

printf '%s' "$MACOS_CERTIFICATE" | base64 --decode > "$secrets/certificate.p12"
printf '%s\n' "$MACOS_CERTIFICATE_PASSWORD" > "$secrets/password"
signing=(--signer "$signer" --signing-certificate "$secrets/certificate.p12" --signing-password "$secrets/password")
if [ -n "${APPLE_API_KEY:-}" ]; then
    printf '%s\n' "$APPLE_API_KEY" > "$secrets/key.p8"
    "$signer" encode-app-store-connect-api-key --output-path "$secrets/notary.json" \
        "${APPLE_API_ISSUER:?the issuer of the notary key}" "${APPLE_API_KEY_ID:?the id of the notary key}" \
        "$secrets/key.p8"
    signing+=(--notary-key "$secrets/notary.json")
fi
unset MACOS_CERTIFICATE MACOS_CERTIFICATE_PASSWORD APPLE_API_KEY APPLE_API_KEY_ID APPLE_API_ISSUER

# A package's files are read by whoever installs it, so they are made as any other build's are.
umask 022
# No machine here can run the pair to hold it to one contract. darwin-x64 and arm64-proof.sh do.
"$steward" release \
    --stage build \
    --version "$version" \
    --output dist \
    --only "$target" \
    --swift-from "$swift" \
    --defer-swift-contract \
    "${signing[@]}" \
    --report "${RUNNER_TEMP:-/tmp}/steward-release.json"
