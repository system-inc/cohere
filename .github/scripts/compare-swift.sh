#!/bin/bash
# Runs the cohere npm serves over small invented projects, as a person would, and prints what each run said, so the
# same script's output on two Swift versions can be compared. Every step runs over three copies of its project: one
# asked with --json, one with --verbose, and one asked of cohere-swift itself, whose records name every phase.
# Usage: compare-swift.sh <folder to work in> <scenario>...
set -u
here=$(cd "$(dirname "$0")" && pwd)
base=$1; shift
mkdir -p "$base/tool" "$base/logs"; base=$(cd "$base" && pwd -P); cd "$base" || exit 1
swift --version 2>&1; xcodebuild -version; uname -m
(cd tool && npm init -y > /dev/null && npm install --silent "@system-inc/cohere@${COHERE_VERSION:-latest}")
cohere="$base/tool/node_modules/.bin/cohere"; "$cohere" --version
engine=$(find "$base/tool/node_modules/@system-inc" -path '*/bin/cohere-swift' -type f | head -1)
echo "engine: ${engine#"$base"/}"

# Starts one run from the project's folder and waits for it up to a bound, stopping only the process started here.
bounded() {
    local log=$1 folder=$2; shift 2
    (cd "$folder" && exec "$@") > "$log" 2>&1 &
    local child=$! started=$SECONDS
    while kill -0 "$child" 2> /dev/null && [ $((SECONDS - started)) -lt 400 ]; do sleep 0.3; done
    if kill -0 "$child" 2> /dev/null; then echo "HUNG after 400s"; kill "$child"; fi
    wait "$child"; code=$?
}
copies="json text engine"
adding=-A
project=""
write() { local each; for each in $copies; do mkdir -p "$(dirname "$base/$project-$each/$1")"; printf '%s' "$2" > "$base/$project-$each/$1"; done; }
settle() { sleep 1.2; }
touching() { local each; for each in $copies; do touch "$base/$project-$each/$1"; done; }
begin() {
    project=$1; local each
    for each in $copies; do
        mkdir -p "$base/$project-$each"; git init -q "$base/$project-$each"
        printf '%s\n' .cache Info.plist '*.xcodeproj' > "$base/$project-$each/.gitignore"
    done
}
step() {
    local each name="$project/$1" log="$base/logs/$project-$1"; shift
    for each in $copies; do git -C "$base/$project-$each" add $adding; done
    echo; echo "=== $name $*"; echo "clock $(date +%T)"
    bounded "$log.json" "$base/$project-json" "$cohere" --no-fix --json "$@"; echo "json   exit=$code"
    python3 -I "$here/said.py" json "$base/$project-json" "$log.json"
    bounded "$log.engine" "$base/$project-engine" "$engine" --contract 4 --root "$base/$project-engine" --no-fix "$@"; echo "engine exit=$code"
    python3 -I "$here/said.py" engine "$base/$project-engine" "$log.engine"
    bounded "$log.text" "$base/$project-text" "$cohere" --no-fix --verbose "$@"; echo "text   exit=$code"
    python3 -I "$here/said.py" text "$base/$project-text" "$log.text"
}
layout() {
    local scratch="$base/$project-json/.cache/cohere/swift"
    echo "--- layout of $project"
    (cd "$scratch" && find . -mindepth 1 -maxdepth 2 | sort | sed 's/^/tree /')
    (cd "$scratch" && find . \( -name '*.swiftmodule' -o -name index-store -o -name DataStore \) -not -path '*ModuleCache*' -not -path '*SDKStatCaches*' | sort | sed 's/^/holds /')
    (cd "$scratch" && find . -type d -name units | sort | while read -r each; do echo "units $each: $(find "$each" -type f | wc -l | tr -d ' ')"; done)
}
interfaces() { (cd "$base/$project-json/.cache/cohere/swift" && find . -name '*.swiftmodule' -type f -not -path '*ModuleCache*' -exec stat -f 'interface %N %Sm' -t %H:%M:%S {} \; | sort); }

on='swiftSettings: [.enableUpcomingFeature("ExistentialAny"), .enableUpcomingFeature("MemberImportVisibility"), .strictMemorySafety()]'
manifest() { # name, platforms line, targets
    printf '// swift-tools-version:6.2\nimport PackageDescription\n\nlet package = Package(\n    name: "%s",\n%s    targets: [\n%s    ]\n)\n' "$1" "$2" "$3"
}
mac='    platforms: [.macOS(.v15)],
'

warning() {
    begin warning
    write Package.swift "$(manifest Shelf "$mac" "        .target(name: \"Shelf\", $on),
")
"
    write Sources/Shelf/Shelf.swift 'func shelf() -> Int {
    var neverMutated = 3
    return neverMutated
}
'
    write Sources/Shelf/Old.swift '@available(*, deprecated, message: "use fresh")
func stale() -> Int { 1 }

func reads() -> Int { stale() }

func unread() {
    let ignored = 4
}
'
    step cold
    echo "--- what the compiler itself says of the same files"
    (cd "$base/warning-json" && swiftc -typecheck -swift-version 6 Sources/Shelf/Shelf.swift Sources/Shelf/Old.swift 2>&1 | grep -E 'warning:' | sed 's/^/swiftc /' | sort -u
     swiftc -typecheck -swift-version 6 -print-diagnostic-groups Sources/Shelf/Shelf.swift Sources/Shelf/Old.swift 2>&1 | grep -E 'warning:' | sed 's/^/swiftc with groups /' | sort -u)
    layout
}

modules() {
    begin modules
    write Package.swift "$(manifest Pair "$mac" "        .target(name: \"Core\", $on),
        .target(name: \"Feature\", dependencies: [\"Core\"], $on),
")
"
    write Sources/Core/Core.swift 'public func core() -> Int {
    1
}
'
    write Sources/Feature/Feature.swift 'import Core

func feature() -> Int {
    core()
}
'
    step cold; layout; interfaces
    settle; write Sources/Core/Core.swift 'public func renamed() -> Int {
    1
}
'
    step renamed; interfaces
    settle; write Sources/Feature/Feature.swift 'import Core

func feature() -> Int {
    renamed()
}
'
    step importer-follows
    settle; write Sources/Core/Core.swift 'public func core() -> Int {
    1
}
'
    step renamed-back
    settle; write Sources/Feature/Feature.swift 'import Core

func feature() -> Int {
    core()
}
'
    step mended; interfaces
}

header() {
    begin header
    write Package.swift "$(manifest Bell "$mac" "        .target(name: \"CBell\"),
        .target(name: \"Core\", dependencies: [\"CBell\"]),
        .target(name: \"Feature\", dependencies: [\"Core\"]),
")
"
    write Sources/CBell/include/CBell.h 'int bell_count(void);
'
    write Sources/CBell/bell.c '#include "CBell.h"

int bell_count(void) {
    return 42;
}
'
    write Sources/Core/Ring.swift 'import CBell

public func ring() -> Int {
    Int(bell_count())
}
'
    write Sources/Feature/Chime.swift 'import Core

func chime() -> Int {
    ring()
}
'
    step cold; interfaces
    settle; write Sources/Core/Ring.swift 'import CBell

public func ring() -> Int {
    Int(bell_count())
}

public func rung() -> Bool { true }
'
    step core-gains-a-function; interfaces
    settle; write Sources/CBell/include/CBell.h 'int bell_total(void);
'
    write Sources/CBell/bell.c '#include "CBell.h"

int bell_total(void) {
    return 42;
}
'
    step header-renamed; interfaces
    settle; write Sources/Core/Ring.swift 'import CBell

public func ring() -> Int {
    Int(bell_total())
}

public func rung() -> Bool { true }
'
    write Sources/Feature/Chime.swift 'import Core

func chime() -> Int {
    rung() ? ring() : 0
}
'
    step mended
}

checks='struct Tally {
    var count: Int
}

func checks(items: [Int], tally: Tally) -> Bool {
    items.count == 0 || tally.count == 0
}
'
checksEdited='struct Tally {
    var count: Int
}

func checks(items: [Int], tally: Tally) -> Bool {
    let bare = items.count == 0
    return bare || tally.count == 0
}
'
typed() {
    begin typed
    write Package.swift "$(manifest Till "$mac" "        .target(name: \"Till\", $on),
")
"
    write Sources/Till/Checks.swift "$checks"
    write Sources/Till/Names.swift 'func names(list: [String]) -> Bool {
    list.count > 0
}
'
    write Sources/Till/Plain.swift 'func plain() -> Int {
    7
}
'
    step cold; layout
    step unchanged
    settle; write Sources/Till/Checks.swift "$checksEdited"; step body-edited
    settle; touching Sources/Till/Checks.swift; step touched
    settle; touching Sources/Till/Checks.swift; step touched-lint --lint
    settle; write Sources/Till/Checks.swift "$checks"; step body-edited-lint --lint
    settle; write Sources/Till/Plain.swift 'func plain() -> Int {
    8
}
'
    step another-edited
}

unusedFiles() {
    write Package.swift "// swift-tools-version:6.0
import PackageDescription

let features: [SwiftSetting] = [.enableUpcomingFeature(\"ExistentialAny\"), .enableUpcomingFeature(\"MemberImportVisibility\")]

let package = Package(
    name: \"Control\",
$1    targets: [
        .target(name: \"Base\", swiftSettings: features),
        .target(name: \"Bridge\", dependencies: [\"Base\"], swiftSettings: features),
        .target(name: \"Control\", dependencies: [\"Base\", \"Bridge\"], swiftSettings: features),
    ]
)
"
    write Sources/Base/Item.swift 'public struct Item {
    public init() {}
}
'
    write Sources/Bridge/Exports.swift '@_exported import Base
'
    write Sources/Control/UsesBase.swift 'import Base

func make() -> Item { Item() }
'
    write Sources/Control/ViaBridge.swift 'import Bridge

func makeThroughTheBridge() -> Item { Item() }
'
    write Sources/Control/Unused.swift 'import Foundation
import Base

func plain() -> Int { 1 }

private func neverCalled() -> Int { 2 }
'
    write Sources/Control/Direct.swift 'import Base
import Bridge

func direct() -> Item { Item() }
'
    write Sources/Control/Conditional.swift 'import Foundation

#if DEBUG
func stamp() -> Date { Date() }
#endif
'
    write Sources/Control/Paired.swift 'import AppKit
import SwiftUI

func width() -> CGFloat { 1 }
'
    write Sources/Control/Received.swift 'import AppKit
import SwiftUI

@available(macOS 10.15, *)
struct Received: View {
    var body: some View {
        Color.clear.onReceive(NotificationCenter.default.publisher(for: NSApplication.didBecomeActiveNotification)) { _ in }
    }
}
'
    write Sources/Control/Combined.swift 'import Combine
import Foundation

func link() -> URL? { URL(string: "https://example.com") }
func hold() -> AnyCancellable { AnyCancellable {} }
'
}
unusedBare() { begin unusedBare; unusedFiles ""; step cold --unused; layout; }
# The bare package built by SwiftPM alone, with each build system, to tell a finding of cohere's from the compiler's own.
bareBuild() {
    begin bareBuild; unusedFiles ""
    local system
    for system in native swiftbuild; do
        bounded "$base/logs/bareBuild-$system" "$base/bareBuild-json" swift build --build-system "$system" --scratch-path "$base/bareBuild-$system"
        echo "swift build --build-system $system exit=$code"; grep -E 'error:|warning:|Compiling|Build complete' "$base/logs/bareBuild-$system" | sort -u | tail -12 | sed 's/^/  build /'
    done
    (cd "$base/bareBuild-json" && swift package dump-package | grep -A8 '"platforms"')
    (cd "$base/bareBuild-json" && swift package describe --type json | grep -A6 '"platforms"')
}
unusedMac() {
    begin unusedMac; unusedFiles "$mac"; step cold --unused
    settle; write Sources/Control/Unused.swift 'import Foundation

func plain() -> Int { 2 }

private func neverCalled() -> Int { 3 }
'
    step edited --unused
}

ios() {
    begin ios
    xcrun --sdk iphoneos --show-sdk-version
    write Package.swift "$(manifest Pocket '    platforms: [.iOS(.v18)],
' "        .target(name: \"Pocket\", $on),
")
"
    write Sources/Pocket/Pocket.swift 'import UIKit

@MainActor
func pocket(items: [Int]) -> UIView? {
    var neverMutated = 3
    return items.count == neverMutated || items.count == 0 ? UIView() : nil
}
'
    step cold; layout
    settle; write Sources/Pocket/Pocket.swift 'import UIKit

@MainActor
func pocket(items: [Int]) -> UIView? {
    let wrong: Int = "text"
    return items.count == 0 ? UIView() : nil
}
'
    step type-error
}

specification() { # settings lines
    printf 'name: Fixture\noptions:\n  bundleIdPrefix: com.example\ntargets:\n  App:\n    type: application\n    platform: iOS\n    deploymentTarget: "18.0"\n    sources:\n      - Sources\n    info:\n      path: Info.plist\n      properties:\n        CFBundleDisplayName: Fixture\n    settings:\n      base:\n        SWIFT_VERSION: "6.0"\n        SWIFT_UPCOMING_FEATURE_EXISTENTIAL_ANY: YES\n        SWIFT_UPCOMING_FEATURE_MEMBER_IMPORT_VISIBILITY: YES\n        SWIFT_STRICT_MEMORY_SAFETY: YES\n%s' "$1"
}
counter='struct Counter {
    func isBare(_ items: [Int]) -> Bool {
        items.count == 0
    }
}
'
counterEdited='struct Counter {
    func isBare(_ items: [Int]) -> Bool {
        let bare = items.count == 0
        return bare
    }
}
'
xcodeFiles() {
    write project.yml "$(specification "$1")
"
    write Sources/Greeter.swift 'enum Mood {
    case calm
    case loud
}

struct Greeter {
    let name: String

    func greeting(_ mood: Mood) -> String {
        switch mood {
            case .calm: "Hello, \(name)"
            default: "HELLO, \(name)"
        }
    }
}
'
    write Sources/Counter.swift "$counter"
    write Sources/FixtureApp.swift '@main
struct FixtureApp {
    static func main() {}
}
'
}
taskStore() {
    local data="$base/$project-json/.cache/cohere/swift/xcode-build/Build/Intermediates.noindex/XCBuildData"
    echo "--- build descriptions of $project"
    (cd "$data" && find . -maxdepth 2 | sort | sed -E 's/[0-9a-f]{32}/<id>/g; s/^/data /' | sort -u)
    python3 -I "$here/said.py" store "$data" -
}
xcode() {
    command -v xcodegen > /dev/null || { echo "no xcodegen, so no Xcode project"; return; }
    begin xcode; xcodeFiles ""
    step cold; layout; taskStore
    step unchanged
    settle; write Sources/Counter.swift "$counterEdited"; step body-edited
    settle; touching Sources/Counter.swift; step touched
    settle; touching Sources/Counter.swift; step touched-lint --lint
    settle; write Sources/Counter.swift "$counter"; step body-edited-lint --lint
    step unused --unused
}
xcodeNamed() {
    command -v xcodegen > /dev/null || { echo "no xcodegen, so no Xcode project"; return; }
    begin xcodeNamed; xcodeFiles '        PRODUCT_NAME: Capture
'
    step cold; taskStore
}

unresolvable() {
    begin unresolvable
    write Package.swift "$(manifest Lost '    platforms: [.macOS(.v15)],
    dependencies: [.package(url: "https://example.invalid/Missing.git", from: "1.0.0")],
' "        .target(name: \"Lost\", dependencies: [.product(name: \"Missing\", package: \"Missing\")]),
")
"
    write Sources/Lost/Lost.swift 'func lost(items: [Int]) -> Bool {
    items.count == 0
}
'
    step cold
    echo "--- what SwiftPM itself says of it"
    python3 -I "$here/ask-server.py" "$base/unresolvable-json" "$base/unresolvable-asked"
    (cd "$base/unresolvable-json" && swift build --disable-automatic-resolution --scratch-path "$base/unresolvable-built" 2>&1 | tail -5 | sed 's/^/  swift build /')
}

# A package its owner has built with SwiftPM, whose .gitignore leaves out .build.
buildFolder() {
    begin buildFolder; adding="Package.swift Sources"
    write .gitignore '.cache
'
    write Package.swift "$(manifest Shelf "$mac" "        .target(name: \"Shelf\", resources: [.process(\"Words.txt\")], $on),
")
"
    write Sources/Shelf/Words.txt 'words
'
    write Sources/Shelf/Shelf.swift 'func shelf() -> Int {
    3
}
'
    local each
    for each in $copies; do bounded "$base/logs/buildFolder-$each" "$base/buildFolder-$each" swift build; echo "swift build exit=$code"; done
    (cd "$base/buildFolder-json/.build" && ls -a && find . -name CACHEDIR.TAG && find . -name '*.swift' -not -path '*/repositories/*' | sort)
    step after-a-build
    adding=-A
}

for scenario in "$@"; do
    case "$scenario" in
        warning | modules | header | typed | unusedBare | unusedMac | bareBuild | buildFolder | ios | xcode | xcodeNamed | unresolvable)
            echo; echo "##### $scenario"; "$scenario" ;;
        *) echo "no scenario named $scenario"; exit 2 ;;
    esac
done
echo; echo "done"
