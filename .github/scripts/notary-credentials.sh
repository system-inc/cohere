#!/bin/bash
# Stores the notarization credentials as notarytool's profile cohere-notary, retrying a network error.
#
#     notary-credentials.sh store <key file> <keychain>   with APPLE_API_KEY_ID and APPLE_API_ISSUER set
#     notary-credentials.sh check                          the retry's cases, each against a stand-in notarytool
#
# notarytool checks the key with App Store Connect as it stores it, so a runner whose DNS misses once fails the whole
# release: debfc0bb's darwin-x64 build failed here on NSURLErrorDomain -1003, "A server with the specified hostname
# could not be found", for appstoreconnect.apple.com (#b83wmzd). A network error, an NSURLErrorDomain failure with no
# HTTP status, is asked again, three attempts in all, 10 s then 30 s apart. notarytool writes that `statusCode: nil`,
# with the network error's own number after it, which is no status (run 51537139424). An answer that carries an HTTP
# status is App Store Connect's own, a refused key among them (401 or 403), and fails at once, since asking again can't
# change it. Anything else fails at once too, saying it was neither.
set -euo pipefail

# store_command runs notarytool's store. Replaced in check by a stand-in.
store_command() {
    xcrun notarytool store-credentials cohere-notary \
        --key "$1" \
        --key-id "$APPLE_API_KEY_ID" \
        --issuer "$APPLE_API_ISSUER" \
        --keychain "$2"
}

# pause waits between attempts. Replaced in check by nothing.
pause() {
    sleep "$1"
}

store() {
    local key=$1 keychain=$2 attempt output status waits=(10 30)
    output=$(mktemp)
    for attempt in 1 2 3; do
        status=0
        store_command "$key" "$keychain" > "$output" 2>&1 || status=$?
        cat "$output"
        if [ "$status" -eq 0 ]; then
            rm -f "$output"
            return 0
        fi
        if grep -Eq 'HTTP status code: [0-9]+|statusCode: *[0-9]{3}' "$output"; then
            rm -f "$output"
            echo "App Store Connect refused the notarization credentials with an HTTP status, so they aren't asked again"
            return 1
        fi
        if ! grep -q NSURLErrorDomain "$output"; then
            rm -f "$output"
            echo "storing the notarization credentials failed with neither a network error nor an HTTP status," \
                "so they aren't asked again"
            return 1
        fi
        if [ "$attempt" -lt 3 ]; then
            echo "storing the notarization credentials met a network error on attempt $attempt;" \
                "asked again in ${waits[attempt - 1]} s"
            pause "${waits[attempt - 1]}"
        fi
    done
    rm -f "$output"
    echo "storing the notarization credentials met a network error on all three attempts"
    return 1
}

# check_case stores against a stand-in notarytool that answers $1 network errors, then $2, and prints the store's exit,
# how many times notarytool was asked, and the store's last line, which says why it ended.
check_case() {
    local scratch status=0
    scratch=$(mktemp -d)
    (
        network=$1 after=$2
        pause() { :; }
        store_command() {
            echo x >> "$scratch/asked"
            if [ "$(wc -l < "$scratch/asked")" -le "$network" ]; then
                echo 'Error: HTTPError(statusCode: nil, error: Error Domain=NSURLErrorDomain Code=-1003 "A server with the specified hostname could not be found.")'
                return 1
            fi
            case $after in
                stored) echo "Credentials saved to Keychain." ;;
                refused)
                    echo "Error: HTTP status code: 401. Unable to authenticate."
                    return 1
                    ;;
                other)
                    echo "Error: the key file could not be read."
                    return 1
                    ;;
            esac
        }
        store key keychain > "$scratch/said"
    ) || status=$?
    echo "exit $status asked $(wc -l < "$scratch/asked" | tr -d ' ') $(tail -n 1 "$scratch/said")"
    rm -f "$scratch/asked" "$scratch/said"
    rmdir "$scratch"
}

check() {
    local failed=0 network after wanted said got
    # Each case: how many attempts meet a network error, what follows, what the store must end with, and the start of
    # its last line, which says which way it ended.
    while read -r network after wanted said; do
        got=$(check_case "$network" "$after")
        case $got in
            "${wanted//_/ } $said"*) ;;
            *)
                echo "notary-credentials: $network network errors then $after gave \"$got\", where it must give" \
                    "\"${wanted//_/ } $said...\"" >&2
                failed=1
                ;;
        esac
    done << 'CASES'
0 stored exit_0_asked_1 Credentials saved
2 stored exit_0_asked_3 Credentials saved
3 stored exit_1_asked_3 storing the notarization credentials met a network error on all three attempts
0 refused exit_1_asked_1 App Store Connect refused
1 refused exit_1_asked_2 App Store Connect refused
0 other exit_1_asked_1 storing the notarization credentials failed with neither
CASES
    if [ "$failed" -ne 0 ]; then
        exit 1
    fi
    echo "notary-credentials: every case retries as it must"
}

case ${1:-} in
    store)
        if [ $# -ne 3 ]; then
            echo "usage: notary-credentials.sh store <key file> <keychain>" >&2
            exit 2
        fi
        store "$2" "$3"
        ;;
    check) check ;;
    *)
        echo "usage: notary-credentials.sh store <key file> <keychain> | check" >&2
        exit 2
        ;;
esac
