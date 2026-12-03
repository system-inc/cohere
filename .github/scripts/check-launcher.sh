#!/bin/bash
# Proves the npm launcher runs an intact install and refuses every tamper, before anything publishes.
#
#     check-launcher.sh
#
# Run from the directory holding ./dist, as release.yml leaves it, on a runner whose own platform package
# is staged there: the assemble job, darwin-x64 and every Linux clean machine. The launcher is run by Node
# the way npm's shim runs it, against the staged dispatcher and this runner's platform package, laid out as
# node_modules/@system-inc lays them out: the staging directories are already named for the packages
# without their scope. Only the macOS packages ship cohere-swift, so its two cases run on macOS alone, and
# elsewhere the script holds seven cases rather than nine.
#
# Here rather than in the module's tests, by Kirk's ruling of 2026-11-25: cohere's tests start no process
# but their own, and Node is no prerequisite for running them. The cases are the ones those tests held.
#
# Each case installs a fresh copy, with a home of its own for the remembered verdicts, so no case touches
# what publishes or passes on what an earlier one wrote. Every refusal must exit non-zero, name the file
# and the reason, and run nothing: the binary's --version prints "platform:", so a launcher that ran it
# after all would say so. Each case prints PASS or FAIL by name, and any FAIL, or a case that printed
# neither, fails the script.
set -euo pipefail

platform=$(node -p 'process.platform + "-" + process.arch')
package=cohere-$platform
# The release stages cohere-swift only where Xcode is (ShipsSwiftBinary, internal/release/packaging), so a
# Mac package missing it fails its cases rather than skipping them.
cases=7
ships_swift=false
case "$platform" in
    darwin-*)
        cases=9
        ships_swift=true
        ;;
esac
flip_byte="$(cd "$(dirname "$0")" && pwd -P)/flip-byte.js"
# Through every link, as Node resolves the launcher and the package, so the paths a refusal names are the
# paths held here (macOS's temporary directory is under a link).
proofs=$(cd "$(mktemp -d)" && pwd -P)

passes=0
failures=0
pass() {
    echo "PASS $1"
    passes=$((passes + 1))
}
fail() {
    echo "FAIL $1"
    failures=$((failures + 1))
}

# install <case> copies the staged dispatcher and platform package into a project of the case's own.
install() {
    root="$proofs/$1"
    mkdir -p "$root/node_modules/@system-inc" "$root/home"
    cp -R dist/cohere "dist/$package" "$root/node_modules/@system-inc/"
    home="$root/home"
    launcher="$root/node_modules/@system-inc/cohere/bin/cohere"
    checksums="$root/node_modules/@system-inc/cohere/SHA256SUMS"
    package_directory="$root/node_modules/@system-inc/$package"
    binary="$package_directory/bin/cohere"
    swift_binary="$package_directory/bin/cohere-swift"
}

# launch <log> [<variable=value>...] runs `cohere --version` through the launcher with the case's
# home as the user's, so its remembered verdicts are the case's own, and with no override unless
# one is given. It leaves the exit code in status and the output beside the log's name.
launch() {
    log="$root/$1"
    shift
    status=0
    (cd "$root" && env -u XDG_CACHE_HOME -u COHERE_BINARY HOME="$home" "$@" node "$launcher" --version) \
        > "$log.out" 2> "$log.err" || status=$?
}

# ran <case> <text>: the last launch exited zero having run a binary that printed the text.
ran() {
    if [ "$status" -eq 0 ] && grep -Fq -- "$2" "$log.out"; then
        return 0
    fi
    fail "$1: the launcher did not run the binary, exit $status"
    cat "$log.out" "$log.err"
    return 1
}

# refused <case> <file> <reason>: the last launch exited non-zero naming the file and the reason,
# and ran nothing.
refused() {
    if [ "$status" -eq 0 ]; then
        fail "$1: the launcher exited zero"
    elif grep -Fq "platform:" "$log.out"; then
        fail "$1: the launcher refused, but only after running the binary"
    elif ! grep -Fq -- "$2" "$log.err" || ! grep -Fq -- "$3" "$log.err"; then
        fail "$1: the refusal does not name $2 and say \"$3\""
    else
        return 0
    fi
    cat "$log.out" "$log.err"
    return 1
}

# verdict_path is where the launcher remembers a passing check for this case's package: the user
# cache under the case's home, keyed by the package directory's sha256.
verdict_path() {
    local cache="$home/.cache"
    case "$platform" in
        darwin-*) cache="$home/Library/Caches" ;;
    esac
    echo "$cache/cohere/verified-binaries/$(sha256_of_text "$package_directory")"
}

# sha256_of_text and sha256_of_file print a SHA-256 in lowercase hex, from Node, which the launcher already
# needs, rather than shasum, which a clean Linux image need not carry.
sha256_of_text() {
    node -e 'console.log(require("node:crypto").createHash("sha256").update(process.argv[1]).digest("hex"))' "$1"
}
sha256_of_file() {
    node -e 'console.log(require("node:crypto").createHash("sha256").update(require("node:fs").readFileSync(process.argv[1])).digest("hex"))' "$1"
}

# identity prints what a careful edit can keep: the modification time to the nanosecond, and the
# size, read as the launcher reads them.
identity() {
    node -e 'const information = require("node:fs").statSync(process.argv[1], { bigint: true }); console.log(information.mtimeNs + " " + information.size)' "$1"
}

# replace <file> <old> <new> rewrites every occurrence, the same with BSD and GNU sed.
replace() {
    sed "s/$2/$3/g" "$1" > "$1.replaced"
    mv "$1.replaced" "$1"
}

name="an intact install runs and remembers its verdict"
install intact
launch run
if ran "$name" "platform:"; then
    if [ -f "$(verdict_path)" ]; then
        pass "$name"
    else
        fail "$name: a passing check left no verdict at $(verdict_path), so every run would hash again"
    fi
fi

name="a flipped byte in cohere is refused"
install flipped
node "$flip_byte" "$binary"
launch run
if refused "$name" "$binary" "does not match the checksum"; then
    pass "$name"
fi

# The remembered verdict is the shortcut a tamper would hide behind: the binary passed once, then
# changed. The change keeps the size and puts the modification time back, so only the change time
# and the bytes differ, which is everything a careful edit can leave behind.
name="a tamper after a remembered verdict is refused"
install remembered
launch first
if ran "$name, its first run" "platform:"; then
    before=$(identity "$binary")
    touch -r "$binary" "$root/stamp"
    node "$flip_byte" "$binary"
    touch -r "$root/stamp" "$binary"
    if [ "$(identity "$binary")" != "$before" ]; then
        fail "$name: the tamper moved the modification time or the size, so this would not test the change time"
    else
        launch second
        if refused "$name" "$binary" "does not match the checksum"; then
            pass "$name"
        fi
    fi
fi

# Two halves, so neither passes by accident. A new release names a new hash for a file whose bytes
# have not moved, and the old verdict must not vouch for it. And a verdict that does match is
# honored without hashing: shown by pointing both the sums and the verdict at a hash the file does
# not have, which only a skipped hash would let run. That second half is what keeps the check off
# every run's clock.
name="a remembered verdict holds only for the checksum it was reached on"
install checksum
launch first
if ran "$name, its first run" "platform:"; then
    actual=$(sha256_of_file "$binary")
    other=$(sha256_of_text "another release's binary")
    if ! grep -Fq "$actual" "$checksums"; then
        fail "$name: the staged sums do not hold the binary's hash $actual"
    elif ! grep -Fq "$actual" "$(verdict_path)"; then
        fail "$name: the remembered verdict does not name the hash it was reached on"
    else
        replace "$checksums" "$actual" "$other"
        launch moved
        if refused "$name, under a new release's hash" "$binary" "does not match the checksum"; then
            replace "$(verdict_path)" "$actual" "$other"
            launch matched
            if ran "$name, a matching verdict" "platform:"; then
                pass "$name"
            fi
        fi
    fi
fi

name="a dispatcher without its SHA256SUMS is refused"
install unlisted
rm "$checksums"
launch run
if refused "$name" "$checksums" "is missing"; then
    pass "$name"
fi

# Every platform the dispatcher depends on but this one, read from its own manifest, so the sums
# are a release's in all but this platform.
name="SHA256SUMS that list no binary for this platform are refused"
install elsewhere
node -e '
    const manifest = JSON.parse(require("node:fs").readFileSync(process.argv[1], "utf8"));
    for (const dependency of Object.keys(manifest.optionalDependencies)) {
        const directory = dependency.slice("@system-inc/".length);
        if (directory !== process.argv[2]) {
            console.log("0".repeat(64) + "  " + directory + "/bin/cohere");
        }
    }
' dist/cohere/package.json "$package" > "$checksums"
if [ ! -s "$checksums" ] || grep -Fq "$package/" "$checksums"; then
    fail "$name: the planted sums list $package or nothing at all, so this would test no platform they leave out"
else
    launch run
    if refused "$name" "$checksums" "lists no binary for"; then
        pass "$name"
    fi
fi

# cohere-swift, which cohere runs on a Mac without the launcher in between, so it is checked here
# or nowhere.
if [ "$ships_swift" = true ]; then
    name="a missing cohere-swift is refused"
    install missing
    if [ ! -f "$swift_binary" ]; then
        fail "$name: $package ships no cohere-swift to remove"
    else
        rm "$swift_binary"
        launch run
        if refused "$name" "$swift_binary" "is missing"; then
            pass "$name"
        fi
    fi

    name="a flipped byte in cohere-swift is refused"
    install swift
    if [ ! -f "$swift_binary" ]; then
        fail "$name: $package ships no cohere-swift to tamper with"
    else
        node "$flip_byte" "$swift_binary"
        launch run
        if refused "$name" "$swift_binary" "does not match the checksum"; then
            pass "$name"
        fi
    fi
else
    echo "left out: the two cohere-swift cases, since $package ships no cohere-swift"
fi

# Someone who names a binary has said what to run, usually their own build, which no release sum
# describes. The installed binary is tampered with too, so a launcher that checked it anyway
# refuses.
name="the COHERE_BINARY override runs unchecked"
install override
node "$flip_byte" "$binary"
printf '#!/bin/sh\necho "override ran: $*"\n' > "$root/cohere-local"
chmod 755 "$root/cohere-local"
launch run COHERE_BINARY="$root/cohere-local"
if ran "$name" "override ran: --version"; then
    pass "$name"
fi

# A case that printed neither line would otherwise pass by saying nothing.
echo "$passes passed, $failures failed, of $cases cases"
if [ "$failures" -gt 0 ] || [ "$passes" -ne "$cases" ]; then
    exit 1
fi

