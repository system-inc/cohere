#!/bin/bash
# Fetches rcodesign, which signs and notarizes a Mac binary on Linux (#hhxxbsy), into a directory, and prints its path.
#
#     fetch-rcodesign.sh <directory>
#     fetch-rcodesign.sh check          a changed archive is refused, with no network
#
# It is handed our signing certificate and Apple's notary key, so the archive is held to the sha256 written here, never
# to one fetched beside it, which whoever changed the archive could change too. The archive is what the project's release
# apple-codesign/0.29.0 served on 2026-12-23, and its own checksum file named the same sha256. A newer version is a
# change to both lines, read as any other.
set -euo pipefail

archive=apple-codesign-0.29.0-x86_64-unknown-linux-musl.tar.gz
sha256=dbe85cedd8ee4217b64e9a0e4c2aef92ab8bcaaa41f20bde99781ff02e600002
from=https://github.com/indygreg/apple-platform-rs/releases/download/apple-codesign%2F0.29.0

# require_archive refuses a file that isn't the archive named above.
require_archive() {
    if [ "$(shasum -a 256 "$1" | cut -d' ' -f1)" != "$sha256" ]; then
        echo "fetch-rcodesign: $1 is not the rcodesign this repository names, so it is not run" >&2
        return 1
    fi
}

if [ "${1:?a directory, or check}" = check ]; then
    changed=$(mktemp)
    echo "not rcodesign" > "$changed"
    status=0
    require_archive "$changed" 2> /dev/null || status=$?
    rm "$changed"
    if [ "$status" -eq 0 ]; then
        echo "fetch-rcodesign: another archive was accepted" >&2
        exit 1
    fi
    echo "fetch-rcodesign: another archive is refused" >&2
    exit 0
fi

mkdir -p "$1"
cd "$1"
curl --fail --silent --show-error --location --retry 3 --max-time 120 --output "$archive" "$from/$archive"
require_archive "$archive"
tar -xzf "$archive" --strip-components 1
./rcodesign --version >&2
echo "$PWD/rcodesign"
