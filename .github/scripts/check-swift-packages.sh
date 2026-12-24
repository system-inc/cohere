#!/bin/bash
# Proves staged macOS packages check Swift with no cohere checkout on the machine.
#
#     check-swift-packages.sh <checkout> <platform>:<flag> [<platform>:<flag> ...]
#     check-swift-packages.sh "$GITHUB_WORKSPACE" darwin-arm64:--no-fix darwin-x64:--lint
#
# A released cohere runs the cohere-swift shipped beside it, never a checkout, and cohere-swift reads
# nothing from the tree it was built in: its vocabulary comes from cohere. <checkout> is that tree, or
# wherever one could be, so it is made unreadable, and a copy of each package from ./dist checks a
# sample package from outside it, the way a user's machine runs one.
#
# Not sandbox-exec: SwiftPM sandboxes manifest compilation itself, sandboxes do not nest, and the run
# would fail for a reason that has nothing to do with the package.
#
# The flag is the run: `--no-fix` runs every phase, and the Swift compiler has to have run: the sample is clean, so its
# types read 0 diagnostics with no file left unchecked, and a copy with a type error planted has that error reported
# where it is. A run whose compiler never starts reports that as one diagnostic over one file and exits 1, as a run with
# findings does, so a count of files alone can't tell them apart. `--lint` must cover a file in lint. An x64 package on Apple silicon runs under Rosetta, so a cohere-swift built for the
# wrong Mac is executed, not only inspected. It can only lint there: the types phase loads the
# toolchain's libclang, and Xcode on Apple silicon ships it for arm64 only.
set -euo pipefail

checkout=$1
shift

gate=$(mktemp -d)
# Gone when the script ends, stopped or not, since a developer's machine keeps its temporary folder for days. A file
# still held open is left, and never changes what the script says.
trap 'cd / && rm -rf "${gate:?}" || true' EXIT
mkdir -p "$gate/Sample/Sources/Sample"
printf '// swift-tools-version:6.2\nimport PackageDescription\n\nlet package = Package(name: "Sample", targets: [.target(name: "Sample")])\n' \
    > "$gate/Sample/Package.swift"
printf 'public func greeting() -> String {\n    "hello"\n}\n' > "$gate/Sample/Sources/Sample/Greeting.swift"
for run in "$@"; do
    cp -R "dist/cohere-${run%%:*}" "$gate/"
done

cd "$gate"
chmod 000 "$checkout"
trap 'chmod 755 "$checkout"; cd / && rm -rf "${gate:?}" || true' EXIT
# Proved rather than assumed: a wall that lets the read through would pass this whole check while
# showing nothing.
if ls "$checkout" > /dev/null 2>&1; then
    echo "$checkout is still readable, so this check would prove nothing"
    exit 1
fi

for run in "$@"; do
    platform=${run%%:*}
    flag=${run#*:}
    # A sample of its own, so a later run cannot pass on what an earlier one wrote.
    cp -R "$gate/Sample" "$gate/Sample-$platform"
    launch=()
    if [ "$platform" = darwin-x64 ] && [ "$(uname -m)" = arm64 ]; then
        launch=(arch -x86_64)
    fi

    status=0
    # --verbose, because the coverage lines below print only there: a default run prints its findings and
    # one footer line (#ytqqv8v), so without it every run reads as covering no file. The `+` form, because
    # bash 3.2, the one macOS ships, calls an empty array unbound under `set -u`.
    ${launch[@]+"${launch[@]}"} "$gate/cohere-$platform/bin/cohere" "$flag" --verbose --directory "$gate/Sample-$platform" \
        > "$gate/$platform.log" 2>&1 || status=$?
    cat "$gate/$platform.log"

    # Findings exit 1, and that is a run that checked, unless the driver says the run did not
    # check or cannot be trusted. Anything above 1 did not check either.
    if [ "$status" -gt 1 ] || grep -Eq "nothing was checked|is broken, so nothing it reported" "$gate/$platform.log"; then
        echo "$platform $flag: the Swift run did not check the sample (exit $status)"
        exit 1
    fi
    if ! grep -Eq '^lint: .* over [1-9][0-9]* files' "$gate/$platform.log"; then
        echo "$platform $flag: the lint phase covered no file"
        exit 1
    fi
    if [ "$flag" = --no-fix ]; then
        if ! grep -Eq '^types: 0 diagnostics over [1-9][0-9]* files' "$gate/$platform.log" ||
            grep -Fq "did not check everything" "$gate/$platform.log"; then
            echo "$platform $flag: the types phase did not compile the sample, which is clean"
            exit 1
        fi
        cp -R "$gate/Sample" "$gate/Broken-$platform"
        printf 'public let broken: Int = "text"\n' > "$gate/Broken-$platform/Sources/Sample/Broken.swift"
        ${launch[@]+"${launch[@]}"} "$gate/cohere-$platform/bin/cohere" "$flag" --verbose \
            --directory "$gate/Broken-$platform" > "$gate/$platform-broken.log" 2>&1 || true
        if ! grep -Eq "Broken\.swift:1:[0-9]+ - .*cannot convert value of type 'String'" "$gate/$platform-broken.log"; then
            cat "$gate/$platform-broken.log"
            echo "$platform $flag: the compiler did not report the type error planted in Broken.swift"
            exit 1
        fi
        echo "$platform $flag: the compiler ran, and reported the planted type error"
    fi
    echo "$platform $flag: checked the sample with no checkout readable"
done
