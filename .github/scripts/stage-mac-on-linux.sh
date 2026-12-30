#!/bin/bash
# Stages one Mac platform package on Linux: cross-builds cohere, takes the cohere-swift a Mac built, signs both and has
# Apple notarize both (#hhxxbsy).
#
#     stage-mac-on-linux.sh <steward> <rcodesign> <target> <version> <swift>
#     stage-mac-on-linux.sh "$HOME/steward-gate/steward" "$signer" darwin/arm64 0.2.1700 "$RUNNER_TEMP/built/dist"
#     stage-mac-on-linux.sh check <rcodesign>      the certificate it signs with is our own, whatever else its file holds
#
# <swift> is the output of `steward release --stage swift` on a Mac. The package is written to ./dist.
#
# The certificate and the notary key come in the environment, by the names release.yml's secrets have. They are written
# to files only this account can read, in a directory of their own that is emptied as this ends, and taken out of the
# environment before anything is built, so no build step is handed them. Without a certificate it stops, since a package
# signed by nobody is not what a release asked for. Without a notary key it signs and says so, which is how a rehearsal
# runs it; the Macs that prove each package refuse one Apple hasn't notarized.
#
# It needs OpenSSL 3 with its legacy ciphers, which a `.p12` from a Mac's keychain is written in.
set -euo pipefail

# keep_own_certificate <p12> <password file> <scratch file> rewrites a .p12 to hold its key and that key's certificate
# alone. rcodesign signs under the last certificate a .p12 holds, whether or not it is the key's, and ours holds Apple's
# intermediate beside our own, where a Mac's keychain finds the certificate by the key. Signed under Apple's, a binary
# carries a signature that doesn't verify. The scratch file holds the key in the clear, and is removed here.
keep_own_certificate() {
    local p12=$1 password=$2 scratch=$3 certificates
    openssl pkcs12 -legacy -in "$p12" -passin "file:$password" -nodes -clcerts -out "$scratch" || return 1
    certificates=$(grep -c '^-----BEGIN CERTIFICATE-----$' "$scratch" || true)
    if [ "$certificates" -ne 1 ]; then
        echo "stage-mac-on-linux: $certificates certificates are marked as the key's own, and one is needed" >&2
        return 1
    fi
    # It refuses a certificate that isn't this key's.
    openssl pkcs12 -legacy -export -in "$scratch" -out "$p12" -passout "file:$password" || return 1
    rm "$scratch"
}

# check makes an authority, a certificate it issued and that one's key, all thrown away, and asks the signer itself
# which certificate it reads from a .p12 of them.
check() {
    local signer=$1 made failed=0
    made=$(mktemp -d)
    # shellcheck disable=SC2064
    trap "rm -f '$made'/*; rmdir '$made'" EXIT
    echo throwaway > "$made/password"
    printf 'basicConstraints=critical,CA:false\nextendedKeyUsage=critical,codeSigning\n' > "$made/extensions"
    {
        openssl req -x509 -newkey rsa:2048 -nodes -keyout "$made/authority.key" -out "$made/authority.pem" \
            -subj "/CN=The authority" -days 2
        openssl req -newkey rsa:2048 -nodes -keyout "$made/own.key" -out "$made/own.request" -subj "/CN=Our own"
        openssl x509 -req -in "$made/own.request" -CA "$made/authority.pem" -CAkey "$made/authority.key" \
            -CAcreateserial -days 2 -extfile "$made/extensions" -out "$made/own.pem"
    } 2> "$made/log" || { cat "$made/log" >&2; return 1; }
    signs_as() {
        "$signer" analyze-certificate --config-file /dev/null --p12-file "$1" --p12-password-file "$made/password" |
            sed -n 's/^Subject CN: *//p'
    }

    openssl pkcs12 -legacy -export -inkey "$made/own.key" -in "$made/own.pem" -certfile "$made/authority.pem" \
        -out "$made/chain.p12" -passout "file:$made/password"
    if [ "$(signs_as "$made/chain.p12")" != "The authority" ]; then
        echo "stage-mac-on-linux: the signer no longer reads the wrong certificate, so this check shows nothing" >&2
        failed=1
    fi
    if ! keep_own_certificate "$made/chain.p12" "$made/password" "$made/scratch" ||
        [ "$(signs_as "$made/chain.p12")" != "Our own" ] || [ -e "$made/scratch" ]; then
        echo "stage-mac-on-linux: beside its authority's, our own certificate isn't the one signed with" >&2
        failed=1
    fi

    openssl pkcs12 -legacy -export -inkey "$made/own.key" -in "$made/own.pem" -out "$made/alone.p12" \
        -passout "file:$made/password"
    if ! keep_own_certificate "$made/alone.p12" "$made/password" "$made/scratch" ||
        [ "$(signs_as "$made/alone.p12")" != "Our own" ]; then
        echo "stage-mac-on-linux: alone in its file, our own certificate isn't the one signed with" >&2
        failed=1
    fi

    # A key whose certificate isn't there.
    openssl pkcs12 -legacy -export -nocerts -inkey "$made/own.key" -out "$made/none.p12" \
        -passout "file:$made/password"
    if keep_own_certificate "$made/none.p12" "$made/password" "$made/scratch" 2> "$made/log"; then
        echo "stage-mac-on-linux: a file with no certificate of the key's was accepted" >&2
        failed=1
    fi
    [ "$failed" -eq 0 ] || return 1
    echo "stage-mac-on-linux: the key's own certificate is the one signed with, whatever else its file holds"
}

if [ "${1:-}" = check ]; then
    check "${2:?the rcodesign to ask}"
    exit
fi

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
    rm -f "$secrets/certificate.p12" "$secrets/password" "$secrets/own.pem" "$secrets/key.p8" "$secrets/notary.json"
    rmdir "$secrets"
}
trap forget EXIT

printf '%s' "$MACOS_CERTIFICATE" | base64 --decode > "$secrets/certificate.p12"
printf '%s\n' "$MACOS_CERTIFICATE_PASSWORD" > "$secrets/password"
keep_own_certificate "$secrets/certificate.p12" "$secrets/password" "$secrets/own.pem"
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
