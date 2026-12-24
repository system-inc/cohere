#!/bin/bash
# Proves the npm launcher runs an intact install and refuses every tamper, before anything publishes.
#
#     check-launcher.sh          every case, against ./dist
#     check-launcher.sh check    that a run whose mktemp fails removes nothing
#
# Run from the directory holding ./dist, as release.yml leaves it, on a runner whose own platform package
# is staged there: the assemble job, darwin-x64 and every Linux clean machine. The launcher is run by Node
# the way npm's shim runs it, against the staged dispatcher and this runner's platform package, laid out as
# node_modules/@system-inc lays them out: the staging directories are already named for the packages
# without their scope. Only the macOS packages ship cohere-swift, so its two cases run on macOS alone, and
# elsewhere the script holds thirty cases rather than thirty-two. Eight of them are the update notice's, which a
# global install alone gives, at a terminal, with `CI` unset: python3 puts the launcher on a pseudo-terminal
# (on-terminal.py), and a registry this script starts on 127.0.0.1 answers for npm's.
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

# The cases' folder is removed at the end, so a run that never got one must stop before that, with nothing removed.
# macOS's own bash 3.2 is the one to ask: there `cd ""` succeeds and stays where it is, so a folder read through a
# failed mktemp in one line was the directory the script was started from.
if [ "${1:-}" = check ]; then
    script="$(cd "$(dirname "$0")" && pwd -P)/$(basename "$0")"
    scratch=$(mktemp -d)
    mkdir "$scratch/bin" "$scratch/started-from"
    printf '#!/bin/sh\nexit 1\n' > "$scratch/bin/mktemp"
    chmod 755 "$scratch/bin/mktemp"
    echo kept > "$scratch/started-from/file"
    status=0
    (cd "$scratch/started-from" && PATH="$scratch/bin:$PATH" "$BASH" "$script") > "$scratch/log" 2>&1 || status=$?
    left=gone
    if [ -f "$scratch/started-from/file" ]; then
        left=kept
        rm "$scratch/started-from/file"
        rmdir "$scratch/started-from"
    fi
    rm "$scratch/bin/mktemp" "$scratch/log"
    rmdir "$scratch/bin" "$scratch"
    if [ "$status" -eq 0 ] || [ "$left" != kept ]; then
        echo "FAIL a run whose mktemp fails exited $status, and the folder it was started from is $left"
        exit 1
    fi
    echo "PASS a run whose mktemp fails stops, and removes nothing"
    exit 0
fi

platform=$(node -p 'process.platform + "-" + process.arch')
package=cohere-$platform
# The release stages cohere-swift only where Xcode is (ShipsSwiftBinary, internal/release/packaging), so a
# Mac package missing it fails its cases rather than skipping them.
cases=30
ships_swift=false
case "$platform" in
    darwin-*)
        cases=32
        ships_swift=true
        ;;
esac
scripts="$(cd "$(dirname "$0")" && pwd -P)"
flip_byte="$scripts/flip-byte.js"
# Through every link, as Node resolves the launcher and the package, so the paths a refusal names are the
# paths held here (macOS's temporary directory is under a link).
# On two lines, so that a mktemp that fails stops the script here (the check at the top).
made=$(mktemp -d)
proofs=$(cd "$made" && pwd -P)

# Every case's install is gone when the script ends, stopped or not: each holds a whole package, over 3 GB in all, and
# a developer's machine keeps its temporary folder for days. A file still held open is left, and never changes what the
# script says.
registry_pid=
clean_up() {
    if [ -n "$registry_pid" ]; then
        kill "$registry_pid" 2> /dev/null || true
    fi
    rm -rf "${proofs:?}" || true
}
trap clean_up EXIT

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
# The override is a copy of the intact binary, as a local build is a native binary, made before the
# installed one is tampered with.
name="the COHERE_BINARY override runs unchecked"
install override
cp "$binary" "$root/cohere-local"
node "$flip_byte" "$binary"
launch run COHERE_BINARY="$root/cohere-local"
if ran "$name" "platform:"; then
    pass "$name"
fi

# An override that leads back to a launcher would run the launcher again with the same override, in one
# process, until Node ran out of stack about three minutes on (#0yc7e3c). Each is refused at once, naming
# the path: the launcher itself, a link to it, and a script, as npm's or pnpm's shim in node_modules/.bin
# is.
name="an override that is the launcher itself is refused"
install override-launcher
launch run COHERE_BINARY="$launcher"
if refused "$name" "$launcher" "which is this cohere launcher"; then
    pass "$name"
fi

name="an override that links to the launcher is refused"
install override-link
ln -s "$launcher" "$root/cohere-link"
launch run COHERE_BINARY="$root/cohere-link"
if refused "$name" "$root/cohere-link" "which is this cohere launcher"; then
    pass "$name"
fi

# The shim starts a fresh node each time, so a launcher that ran it would loop forever rather than run out
# of stack. It counts its own runs and gives up on the fourth, so a launcher that lost this refusal fails the
# case in seconds rather than holding the job to its ceiling.
name="an override that is a shim script is refused"
install override-shim
cat > "$root/cohere-shim" << SHIM
#!/bin/sh
runs=\$(cat "$root/shim-runs" 2> /dev/null || echo 0)
runs=\$((runs + 1))
echo "\$runs" > "$root/shim-runs"
if [ "\$runs" -gt 3 ]; then
    echo "the shim ran \$runs times: the launcher ran it again each time" >&2
    exit 1
fi
exec node "$launcher" "\$@"
SHIM
chmod 755 "$root/cohere-shim"
launch run COHERE_BINARY="$root/cohere-shim"
if [ -e "$root/shim-runs" ]; then
    fail "$name: the launcher ran the shim $(cat "$root/shim-runs") times"
    cat "$log.out" "$log.err"
elif refused "$name" "$root/cohere-shim" "a script rather than a cohere binary"; then
    pass "$name"
fi

# Linux's spawn hands a file that is no program to a shell, and an empty one is a script that succeeds: a gate over
# nothing, green.
name="an override that is no program is refused"
install no-program
: > "$root/empty"
chmod +x "$root/empty"
launch run COHERE_BINARY="$root/empty"
if refused "$name" "$root/empty" "no program for this system"; then
    pass "$name"
fi

# The early return (#r246brh). The launcher runs cohere as a child, exits with the code cohere writes to descriptor 3
# the moment it writes it, and leaves cohere to finish alone, as cohere-dispatch does.
#
# The first cases put Node itself in cohere's place, a native binary the override takes, so each one decides when the
# child answers, how it dies and when it ends. The rest run the staged cohere over a small project.
node_binary=$(node -p process.execPath)

# launch_child <log> <script> [<variable=value>...] runs the launcher over a child that runs the script, unwaited
# unless a variable asks, with the case's directory in ROOT.
launch_child() {
    log="$root/$1"
    local script="$2"
    shift 2
    status=0
    (cd "$root" && env -u CI -u COHERE_WAIT -u COHERE_VERDICT_FD HOME="$home" ROOT="$root" \
        COHERE_BINARY="$node_binary" "$@" node "$launcher" -e "$script") > "$log.out" 2> "$log.err" || status=$?
}

# wait_for_file <file> waits up to 15 s for a child left alone to write the file.
wait_for_file() {
    local waited=0
    while [ "$waited" -lt 150 ]; do
        [ -e "$1" ] && return 0
        sleep 0.1
        waited=$((waited + 1))
    done
    return 1
}

# exited <case> <code>: the last launch exited with the code.
exited() {
    if [ "$status" -eq "$2" ]; then
        return 0
    fi
    fail "$1: the launcher exited $status, want $2"
    cat "$log.out" "$log.err"
    return 1
}

# The child can't end until this case says so, after the launcher has returned, so no timing decides it.
name="the launcher exits with the verdict while cohere is still running"
install verdict
launch_child run '
    const fs = require("node:fs");
    fs.writeSync(Number(process.env.COHERE_VERDICT_FD), Buffer.from([5]));
    const started = Date.now();
    const timer = setInterval(() => {
        if (fs.existsSync(process.env.ROOT + "/returned") || Date.now() - started > 30000) {
            clearInterval(timer);
            fs.writeFileSync(process.env.ROOT + "/finished", "");
        }
    }, 50);
'
if exited "$name" 5; then
    if [ -e "$root/finished" ]; then
        fail "$name: the launcher waited for the child to end"
    else
        touch "$root/returned"
        if wait_for_file "$root/finished"; then
            pass "$name"
        else
            fail "$name: the child never finished once the launcher had returned"
        fi
    fi
fi

name="a child that ends without a verdict gives its own exit code"
install unanswered-exit
launch_child run 'process.exit(3)'
if exited "$name" 3; then
    pass "$name"
fi

# 134 is 128 and SIGABRT's 6. A launcher that read the null status of a killed child as fine would exit zero.
name="a child killed before its verdict never exits zero"
install unanswered-crash
launch_child run 'process.abort()'
if exited "$name" 134; then
    pass "$name"
fi

name="CI and COHERE_WAIT wait for the whole run"
install waited
waits=true
for variable in CI=true COHERE_WAIT=1; do
    rm -f "$root/finished"
    launch_child "run-$variable" '
        if (process.env.COHERE_VERDICT_FD !== undefined) {
            process.exit(9);
        }
        setTimeout(() => {
            require("node:fs").writeFileSync(process.env.ROOT + "/finished", "");
            process.exit(6);
        }, 500);
    ' "$variable"
    if ! exited "$name, $variable" 6; then
        waits=false
    elif [ ! -e "$root/finished" ]; then
        fail "$name, $variable: the launcher returned before the child ended"
        waits=false
    fi
done
if [ "$waits" = true ]; then
    pass "$name"
fi

# The child here says whether it was told of a descriptor. The variable names one of the caller's own, whose other end
# may close at any time, and cohere would stop with it.
name="a run that is waited for is told of no verdict descriptor, its caller's included"
install not-its-own
launch_child run 'process.exit(process.env.COHERE_VERDICT_FD === undefined ? 6 : 9)' COHERE_WAIT=1 COHERE_VERDICT_FD=3
if exited "$name" 6; then
    pass "$name"
fi

# stop_launcher <ready file> <launcher argument>... starts the launcher as a supervisor does, tells it alone to stop once
# the ready file is there, or once it has a child when that is -, and prints how it ended and whether its child then did.
# -15 is an end by the signal itself, which a shell can't tell from an exit of 143, and stops a script only for the
# first. The child has ended once its stdout, a pipe it holds alone by then, ends. Its stdin is held open and never
# written, so one that reads it waits for as long as it is let live.
stop_launcher() {
    (cd "$root" && env -u CI -u COHERE_WAIT -u COHERE_VERDICT_FD HOME="$home" ROOT="$root" python3 -c '
import os, select, subprocess, sys, time

launcher, ready, arguments = sys.argv[1], sys.argv[2], sys.argv[3:]


def started(process):
    if ready != "-":
        return os.path.exists(ready)
    return subprocess.run(["pgrep", "-P", str(process.pid)], stdout=subprocess.DEVNULL).returncode == 0


process = subprocess.Popen(["node", launcher, *arguments], stdin=subprocess.PIPE, stdout=subprocess.PIPE)
until = time.time() + 15
while not started(process) and time.time() < until:
    time.sleep(0.02)
if not started(process):
    process.kill()
    sys.exit("the child never started")
process.terminate()
code = process.wait()
until, ended = time.time() + 15, False
while not ended and time.time() < until:
    if select.select([process.stdout], [], [], 0.2)[0]:
        ended = not os.read(process.stdout.fileno(), 4096)
print(code, "ended" if ended else "running")
' "$launcher" "$@")
}

name="a launcher told to stop dies of the signal, and its child sees it gone"
install stopped
# The stand-in's own descriptor 3 ends when the launcher does, which is what cohere watches for.
ended=$(COHERE_BINARY="$node_binary" stop_launcher "$root/ready" -e '
    const verdict = new (require("node:net").Socket)({ fd: Number(process.env.COHERE_VERDICT_FD) });
    verdict.on("close", () => process.exit(0));
    verdict.resume();
    setTimeout(() => process.exit(9), 40000);
    require("node:fs").writeFileSync(process.env.ROOT + "/ready", "");
') || true
if [ "$ended" = "-15 ended" ]; then
    pass "$name"
else
    fail "$name: want \"-15 ended\", got \"$ended\""
fi

# project <case> <text> installs the packages into a small project whose Module.ts holds the text, written as the
# formatter leaves it, with one lint rule on.
project() {
    install "$1"
    cat > "$root/tsconfig.json" << 'TSCONFIG'
{
    "compilerOptions": {
        "target": "ES2022",
        "module": "esnext",
        "moduleResolution": "bundler",
        "strict": true,
        "noEmit": true
    },
    "include": ["*.ts"]
}
TSCONFIG
    cat > "$root/Cohere.ts" << 'CONFIGURATION'
import type { CohereConfigurationInterface } from '@system-inc/cohere/CohereConfiguration';

export default {
    rules: { 'no-debugger': 'error' },
} satisfies CohereConfigurationInterface;
CONFIGURATION
    printf '%s\n' 'node_modules/' 'home/' '.cache/' > "$root/.gitignore"
    printf '%s\n' "$2" > "$root/Module.ts"
}

# check_project <log> [<variable=value>...] runs `cohere --no-fix --verbose` through the launcher over the case's
# project, and captures its output through a pipe, as a hook or an agent does.
check_project() {
    log="$root/home/$1"
    shift
    status=0
    captured=$(cd "$root" && env -u CI -u COHERE_WAIT -u COHERE_VERDICT_FD -u COHERE_BINARY -u XDG_CACHE_HOME \
        HOME="$home" "$@" node "$launcher" --no-fix --verbose 2>&1) || status=$?
    echo "$captured" > "$log.out"
    : > "$log.err"
}

# comparable prints the last run's output with what differs between any two runs left out: times, sizes and clocks.
comparable() {
    sed -E -e '/^ *(total|memory:) /d' -e "s#$root#ROOT#g" -e 's/[0-9]+(\.[0-9]+)?(ms|s|µs| GB)/D/g' \
        -e 's/[0-9]{2}:[0-9]{2}:[0-9]{2}/T/g' "$log.out"
}

# same_as_waited <case> <directory> <code> <says> <text>: a project whose one file holds the text gives the same
# output and exit code whether the launcher returns early or waits, the code and a line that says what it's about.
same_as_waited() {
    project "$2-waited" "$5"
    check_project run COHERE_WAIT=1
    if ! exited "$1, waited" "$3"; then
        return
    fi
    comparable > "$proofs/$2-waited.txt"
    if ! grep -Fq -- "$4" "$proofs/$2-waited.txt"; then
        fail "$1: the run that waited never said \"$4\", so this proves nothing about it"
        cat "$log.out"
        return
    fi
    project "$2-early" "$5"
    check_project run
    if ! exited "$1, returning early" "$3"; then
        return
    fi
    comparable > "$proofs/$2-early.txt"
    if diff "$proofs/$2-waited.txt" "$proofs/$2-early.txt"; then
        pass "$1"
    else
        fail "$1: returning early changed what the caller sees, above"
    fi
}

same_as_waited "a clean run answered early says what a waited one says" clean 0 "types: 0 diagnostics" \
    'export const clean = 1;'
same_as_waited "a finding answered early says what a waited one says" finding 1 "no-debugger" \
    $'export function stop() {\n    debugger;\n}'
same_as_waited "a type error answered early says what a waited one says" type-error 1 "TS2322" \
    "export const broken: number = 'text';"

# The real cohere, reading a file from a stdin that never ends, so it ends only by noticing.
name="cohere stops when its launcher is stopped before the answer"
project unheard 'export const clean = 1;'
ended=$(stop_launcher - --fix --stdin-filepath Module.ts) || true
if [ "$ended" = "-15 ended" ]; then
    pass "$name"
else
    fail "$name: want \"-15 ended\", got \"$ended\""
fi

# What the early return must not cost. The cache is written after the caller has gone, and the next run starts at once,
# so by the third run a comment added to a file its importer reads re-checks that file alone and every other file's types
# replay, exactly as they do when each run is waited for.
name="runs answered early keep the cache a waited run keeps"
kept=true
for mode in waited early; do
    project "kept-$mode" 'export const made = 1;'
    printf '%s\n' "import { made } from './Module';" '' 'export const value = made;' > "$root/Importer.ts"
    wait_for_all=0
    [ "$mode" = waited ] && wait_for_all=1
    for run in first second third; do
        check_project "$run" COHERE_WAIT="$wait_for_all"
        if ! exited "$name, $mode, its $run run" 0; then
            kept=false
            break 2
        fi
        echo "// After the $run run." >> "$root/Module.ts"
    done
    if ! grep -Fq "2 of 3 files' semantic diagnostics replayed from cache" "$log.out"; then
        fail "$name: $mode, the third run checked the importer again"
        cat "$log.out"
        kept=false
    fi
done
if [ "$kept" = true ]; then
    pass "$name"
fi

# The update notice (#6n0t7x2). install_global installs the packages as `npm install -g` does, under a prefix of the
# case's own, which the launcher takes from npm_config_prefix as npm does. A registry on 127.0.0.1 answers as npm's
# does for the dispatcher, naming as latest the patch after the staged version, and a closed port stands for one that
# doesn't answer.
install_global() {
    install "$1"
    prefix="$root/prefix"
    mkdir -p "$prefix/lib/node_modules/@system-inc"
    mv "$root/node_modules/@system-inc/cohere" "$root/node_modules/@system-inc/$package" \
        "$prefix/lib/node_modules/@system-inc/"
    launcher="$prefix/lib/node_modules/@system-inc/cohere/bin/cohere"
}

# update_record is where the launcher keeps its last check, in the case's user cache.
update_record() {
    local cache="$home/.cache"
    case "$platform" in
        darwin-*) cache="$home/Library/Caches" ;;
    esac
    echo "$cache/cohere/update-check.json"
}

# launch_at_terminal <log> [<variable=value>...] is launch on a pseudo-terminal, with standard output and standard
# error both on it, so the log holds both.
launch_at_terminal() {
    log="$root/$1"
    shift
    status=0
    (cd "$root" && env -u XDG_CACHE_HOME -u COHERE_BINARY -u CI -u COHERE_NO_UPDATE_CHECK HOME="$home" \
        npm_config_prefix="$prefix" npm_config_registry="http://127.0.0.1:$registry_port" "$@" \
        python3 "$scripts/on-terminal.py" node "$launcher" --version < /dev/null) > "$log.out" 2>&1 || status=$?
    : > "$log.err"
}

# wait_for_record <latest> waits up to 15 s for the record to name latest, the detached check's whole budget.
wait_for_record() {
    local waited=0
    while [ "$waited" -lt 30 ]; do
        if grep -Fq "\"latest\":\"$1\"" "$(update_record)" 2> /dev/null; then
            return 0
        fi
        sleep 0.5
        waited=$((waited + 1))
    done
    return 1
}

# noticed <case>: the last launch said a newer release is out, naming both versions and the command, and still ran
# the binary and exited zero.
noticed() {
    if ! ran "$1" "platform:"; then
        return 1
    fi
    if grep -Fq "cohere: $newer is out, and this is $current. Update with: npm install -g @system-inc/cohere" \
        "$log.out"; then
        return 0
    fi
    fail "$1: the launcher didn't say $newer is out"
    cat "$log.out"
    return 1
}

# silent <case>: the last launch ran the binary and said nothing of a release.
silent() {
    if ! ran "$1" "platform:"; then
        return 1
    fi
    if grep -Fq "is out" "$log.out"; then
        fail "$1: the launcher spoke of a release"
        cat "$log.out"
        return 1
    fi
    return 0
}

current=$(node -p 'JSON.parse(require("node:fs").readFileSync(process.argv[1], "utf8")).version' dist/cohere/package.json)
newer=$(node -p 'const [major, minor, patch] = process.argv[1].split("-")[0].split(".").map(Number); [major, minor, patch + 1].join(".")' "$current")
registry_ready="$proofs/registry-port"
node -e '
    const http = require("node:http");
    const server = http.createServer((request, response) => {
        response.setHeader("content-type", "application/json");
        response.end(JSON.stringify({ name: "@system-inc/cohere", "dist-tags": { latest: process.argv[2] } }));
    });
    server.listen(0, "127.0.0.1", () => require("node:fs").writeFileSync(process.argv[1], String(server.address().port)));
' "$registry_ready" "$newer" &
registry_pid=$!
for _ in $(seq 1 50); do
    [ -s "$registry_ready" ] && break
    sleep 0.1
done
registry_port=$(cat "$registry_ready" 2> /dev/null || true)
# A port nothing listens on: one the kernel handed out and that was closed again.
closed_port=$(node -e '
    const server = require("node:net").createServer();
    server.listen(0, "127.0.0.1", () => { const port = server.address().port; server.close(() => console.log(port)); });
')

if [ -z "$registry_port" ]; then
    fail "the update notice's registry never started, so its eight cases can't run"
else
    name="a global install at a terminal records the latest release, and says nothing on its first run"
    install_global recorded
    launch_at_terminal first
    if silent "$name" && wait_for_record "$newer"; then
        pass "$name"
    elif [ "$status" -eq 0 ]; then
        fail "$name: no record named $newer within 15 s"
    fi

    name="a newer release recorded is noticed on the next run, which still runs the binary"
    launch_at_terminal second
    if noticed "$name"; then
        pass "$name"
    fi

    name="the notice is silent under CI"
    launch_at_terminal ci CI=true
    if silent "$name"; then
        pass "$name"
    fi

    name="the notice is silent when COHERE_NO_UPDATE_CHECK is set"
    launch_at_terminal opted COHERE_NO_UPDATE_CHECK=1
    if silent "$name"; then
        pass "$name"
    fi

    # The record names the newer release already, so only the install's own place keeps it quiet.
    name="the notice is silent for a project's own install"
    launch_at_terminal project npm_config_prefix="$root/elsewhere"
    if silent "$name"; then
        pass "$name"
    fi

    name="the notice is silent off a terminal"
    status=0
    (cd "$root" && env -u CI -u COHERE_NO_UPDATE_CHECK HOME="$home" npm_config_prefix="$prefix" \
        node "$launcher" --version) > "$root/piped.out" 2> "$root/piped.err" || status=$?
    log="$root/piped"
    if ran "$name" "platform:"; then
        if grep -Fq "is out" "$log.err"; then
            fail "$name: the launcher spoke of a release into a pipe"
        else
            pass "$name"
        fi
    fi

    # The record is in the user's cache, where anything may leave anything: JSON that parses but is no record
    # leaves the notice out and runs the binary.
    name="a record that is no record still runs the binary"
    install_global foreign
    mkdir -p "$(dirname "$(update_record)")"
    echo null > "$(update_record)"
    launch_at_terminal run
    if silent "$name"; then
        pass "$name"
    fi

    # A registry that doesn't answer costs the run nothing, and the attempt is recorded before the check starts, so
    # the next run that day asks nothing even of a registry that would answer.
    name="a registry that doesn't answer leaves the run whole, and isn't asked again that day"
    install_global unanswered
    launch_at_terminal first npm_config_registry="http://127.0.0.1:$closed_port"
    if silent "$name, its first run"; then
        sleep 3
        if [ ! -s "$(update_record)" ] || grep -Fq '"latest"' "$(update_record)"; then
            fail "$name: the attempt isn't recorded, or names a release no registry gave"
        else
            launch_at_terminal second
            sleep 3
            if grep -Fq '"latest"' "$(update_record)"; then
                fail "$name: the registry was asked again within the day"
            elif silent "$name, its second run"; then
                pass "$name"
            fi
        fi
    fi
fi

# A case that printed neither line would otherwise pass by saying nothing.
echo "$passes passed, $failures failed, of $cases cases"
if [ "$failures" -gt 0 ] || [ "$passes" -ne "$cases" ]; then
    exit 1
fi

