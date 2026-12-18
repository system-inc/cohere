#!/bin/bash
# Publishes a staged release of cohere to npm through trusted publishing, platform packages first and the dispatcher
# last, each only once it is safe to.
#
#     npm-publish.sh publish <version> <wait_for_npm>   from the directory holding ./dist, as release.yml's publish job
#     npm-publish.sh check                              the publish's cases, each against a stand-in npm
#
# The platform packages go first, and the dispatcher only once npm serves every one of them: the dispatcher depends on
# them, and an install that resolves it before them gets a dispatcher whose binary is missing. Publishing them first is
# not enough, since npm serves a publish minutes after accepting it, and unevenly: 0.2.931's dispatcher was served while
# its two darwin packages were not. So wait_for_npm reads each platform package's documents on registry.npmjs.org until
# both hold the version, for up to 30 minutes, and past that the dispatcher is not published. Each package npm already
# holds at the version is skipped, read by wait_for_npm --held from its full document, so a failure here is finished by
# "Re-run failed jobs": the run again publishes only what the attempt before it did not.
#
# Each package gets three attempts, since `--provenance` writes to Sigstore's transparency log, which answers a write
# with a 500 now and then (0.2.976), and each attempt first asks npm whether it holds the version, so a publish npm took
# while its answer failed is never sent twice. Every path starts with ./ because npm reads `dist/cohere` as the GitHub
# repository dist/cohere. No token is set, so npm authenticates with the run's identity, which each package's trusted
# publisher on npmjs.com must name.
#
# npm answers a publish that no trusted publisher matches with `ENEEDAUTH` and "You need to authorize this machine using
# `npm adduser`", which reads like a login problem. On Dec 14 npm lost @system-inc/cohere-darwin-arm64's trusted
# publisher with nobody touching it, and four runs failed printing that three times each, which cost hours to trace. So
# an `ENEEDAUTH` is said as what it is, the package named, never retried, since a retry can't succeed, and every
# package still to publish is listed, so a person sees the whole list at once (#na8nfxd).
#
# The dispatcher is published until npm serves it, so the job's green means users can install it. npm has answered a
# dispatcher's publish with success and then never stored it (0.2.1053: no version in either document and a 404 tarball
# 40 minutes on, while its six platform packages served). So each round publishes it unless npm holds it, then waits up
# to 10 minutes for both documents to serve it, and a third round that still isn't served fails, naming it.
set -euo pipefail

# The trusted publisher every package's settings on npmjs.com must name, said when npm refuses the run's identity.
trusted_publisher="system-inc/cohere, release.yml, environment npm"

# publish_command publishes the package at $1 and prints what npm said. Replaced in check by a stand-in npm.
publish_command() {
    npm publish "$1" --access public --provenance
}

# wait_command runs wait_for_npm with its arguments. Replaced in check by a stand-in.
wait_command() {
    "$wait_for_npm" "$@"
}

# pause waits between one package's attempts. Replaced in check by nothing.
pause() {
    sleep "$1"
}

# package_name is the npm name in the package's own manifest at $1, so what is asked about and waited for is exactly
# what npm publishes.
package_name() {
    node -p 'JSON.parse(require("fs").readFileSync(process.argv[1], "utf8")).name' "${1%/}/package.json"
}

# still_to_publish holds every package not yet published, in order, so a refusal can name them all.
still_to_publish=()

# refused_by_trust says why npm refused the package named $1 and lists every package still to publish, then ends the
# publish: no package after it would be published by a run that can't authenticate as this one.
refused_by_trust() {
    echo "npm holds no trusted publisher for $1 matching $trusted_publisher. Check its Settings on npmjs.com, or" \
        "\`npm trust list $1\`."
    echo "still to publish at $VERSION: ${still_to_publish[*]}"
    exit 1
}

# publish_unless_held publishes the package at $1 unless npm holds it at the version, in up to three attempts, saying $2
# first when it publishes.
publish_unless_held() {
    local name held attempt output status note=${2:-}
    name=$(package_name "$1")
    output=$(mktemp)
    for attempt in 1 2 3; do
        held=0
        wait_command --version "$VERSION" --held "$name" || held=$?
        case $held in
            0)
                echo "$name $VERSION is already on npm, so it is not published again"
                rm -f "$output"
                return 0
                ;;
            3)
                if [ -n "$note" ]; then
                    echo "$note"
                    note=""
                fi
                ;;
            *)
                echo "npm could not be asked whether it holds $name $VERSION, so nothing more is published"
                rm -f "$output"
                exit 1
                ;;
        esac
        status=0
        publish_command "$1" 2>&1 | tee "$output" || status=${PIPESTATUS[0]}
        if [ "$status" -eq 0 ]; then
            rm -f "$output"
            return 0
        fi
        if grep -q ENEEDAUTH "$output"; then
            rm -f "$output"
            refused_by_trust "$name"
        fi
        # npm refuses a publish over a version it holds staged, not yet in its documents, so --held read it as absent.
        # That answer says npm has it, so the package is held and the caller keeps waiting for npm to serve it, never a
        # failed attempt: three of them stopped 0.2.1302 while npm held darwin-arm64 and served it minutes later
        # (#2md3ktc).
        if grep -qiE "previously staged|cannot publish over" "$output"; then
            rm -f "$output"
            echo "npm holds $name $VERSION already, staged and not yet served, so it is waited for rather than published"
            return 0
        fi
        if [ "$attempt" -lt 3 ]; then
            echo "publishing $name $VERSION failed on attempt $attempt; it is asked again in $((attempt * 45)) s"
            pause $((attempt * 45))
        fi
    done
    rm -f "$output"
    echo "publishing $name $VERSION failed three times, so nothing more is published"
    exit 1
}

# publish publishes every package under ./dist at $VERSION, the platforms first and the dispatcher last, as the header
# says.
publish() {
    local package dispatcher round
    local platforms=() names=()
    for package in ./dist/*/; do
        if [ "$(basename "$package")" != "cohere" ]; then
            platforms+=("$package")
        fi
    done
    for package in "${platforms[@]}" ./dist/cohere; do
        still_to_publish+=("$(package_name "$package")")
    done

    for package in "${platforms[@]}"; do
        publish_unless_held "$package"
        names+=("$(package_name "$package")")
        still_to_publish=("${still_to_publish[@]:1}")
    done
    # npm has taken a platform package's publish and never stored it, as it has the dispatcher's (darwin-x64 at
    # 0.2.1214, linux-arm64 at 0.2.1286), so the platforms get the dispatcher's rounds: wait up to 10 minutes for all of
    # them, and when npm serves some not, publish again each one it doesn't hold, naming it, three rounds in all.
    for round in 1 2 3; do
        if wait_command --version "$VERSION" --bound 10m "${names[@]}"; then
            break
        fi
        if [ "$round" -eq 3 ]; then
            echo "npm does not serve every platform package at $VERSION after three rounds,"
            echo "so @system-inc/cohere $VERSION was not published"
            exit 1
        fi
        echo "npm does not serve every platform package at $VERSION 10 minutes on, in round $round"
        for package in "${platforms[@]}"; do
            publish_unless_held "$package" "republishing $(package_name "$package") $VERSION, which npm doesn't hold"
        done
    done
    dispatcher=$(package_name ./dist/cohere)
    for round in 1 2 3; do
        publish_unless_held ./dist/cohere
        if wait_command --version "$VERSION" --bound 10m "$dispatcher"; then
            return 0
        fi
        echo "npm took $dispatcher $VERSION in round $round and does not serve it 10 minutes on"
    done
    echo "npm does not serve $dispatcher $VERSION after three rounds, so the release is not out"
    exit 1
}

# check_case runs the publish once in a scratch directory holding two platform packages and the dispatcher, against a
# stand-in npm and wait_for_npm, and prints its exit code, then each publish npm was asked for, one line each, then the
# publish's own words. Its arguments say how the stand-ins answer:
#   $1  the package whose publish answers ENEEDAUTH, or -
#   $2  how many of each package's first publishes fail with a 500 before one passes
#   $3  the packages npm holds at the version before the run, comma separated, or -
#   $4  the dispatcher round whose wait first serves it, 0 for never
#   $5  a platform package npm takes and drops, and how many of its publishes it drops, as name:count, or -
#   $6  a platform package npm takes and keeps staged, unserved, for so many platform waits, as name:count, or -
check_case() {
    local scratch
    scratch=$(mktemp -d)
    (
        cd "$scratch"
        mkdir -p dist/cohere-darwin-arm64 dist/cohere-linux-x64 dist/cohere
        VERSION=0.2.9
        refusing=$1 failing=$2 holding=",$3," serving_round=$4 dropping=${5%%:*} drops=${5#*:}
        staging=${6:--}
        staged=${staging%%:*} staged_waits=${staging#*:}
        package_name() { local base; base=$(basename "${1%/}"); echo "@system-inc/$base"; }
        pause() { :; }
        publish_command() {
            local name
            name=$(package_name "$1")
            echo "$name" >> "$scratch/published"
            if [ "$name" = "$refusing" ]; then
                echo "npm error code ENEEDAUTH"
                echo "npm error need auth This command requires you to be logged in to https://registry.npmjs.org/"
                return 1
            fi
            if [ "$name" = "$staged" ] && [ "$(grep -cx "$name" "$scratch/published")" -gt 1 ]; then
                echo "npm error code E409"
                echo "npm error 409 Conflict - PUT https://registry.npmjs.org/$name - Cannot publish over previously staged version $VERSION"
                return 1
            fi
            if [ "$(grep -cx "$name" "$scratch/published")" -le "$failing" ]; then
                echo "npm error code TLOG_CREATE_ENTRY_ERROR"
                return 1
            fi
            echo "+ $name@$VERSION"
            if [ "$name" = "$dropping" ] && [ "$(grep -cx "$name" "$scratch/published")" -le "$drops" ]; then
                return 0
            fi
            echo "$name" >> "$scratch/held"
        }
        wait_command() {
            local held=",$holding,"
            if [ -f "$scratch/held" ]; then
                held="$held$(paste -sd, "$scratch/held"),"
            fi
            if [ "$3" = "--held" ]; then
                [ "$4" = "$staged" ] && return 3
                case $held in *",$4,"*) return 0 ;; esac
                return 3
            fi
            # The dispatcher's wait is served by its round; a platform wait, when npm holds every package named.
            if [ "$5" = "@system-inc/cohere" ]; then
                echo x >> "$scratch/rounds"
                [ "$serving_round" -ne 0 ] && [ "$(wc -l < "$scratch/rounds")" -ge "$serving_round" ]
                return
            fi
            local name
            for name in "${@:5}"; do
                case $held in *",$name,"*) ;; *) return 1 ;; esac
            done
            # A staged package is held, but unserved for its first waits.
            if [ "$staged" != "-" ]; then
                echo x >> "$scratch/platform-waits"
                [ "$(wc -l < "$scratch/platform-waits")" -gt "$staged_waits" ] || return 1
            fi
            return 0
        }
        status=0
        (publish) > "$scratch/said" 2>&1 || status=$?
        echo "exit $status"
        cat "$scratch/published" 2> /dev/null || true
        echo "---"
        cat "$scratch/said"
    )
    rm -f "$scratch"/dist/*/.keep "$scratch/published" "$scratch/held" "$scratch/rounds" "$scratch/said" \
        "$scratch/platform-waits"
    rmdir "$scratch/dist/cohere-darwin-arm64" "$scratch/dist/cohere-linux-x64" "$scratch/dist/cohere" "$scratch/dist" \
        "$scratch"
}

# expect_case fails the check unless a case's output holds a line, saying which case and what it printed.
expect_case() {
    local name=$1 output=$2 line=$3
    if ! printf '%s\n' "$output" | grep -Fqx -- "$line"; then
        echo "npm-publish: $name printed no line \"$line\":" >&2
        printf '%s\n' "$output" | sed 's/^/    /' >&2
        checks_failed=1
    fi
}

# expect_count fails the check unless a case asked npm to publish a package exactly so many times.
expect_count() {
    local name=$1 output=$2 package=$3 wanted=$4 got
    got=$(printf '%s\n' "$output" | sed '/^---$/q' | grep -cx -- "$package" || true)
    if [ "$got" -ne "$wanted" ]; then
        echo "npm-publish: $name published $package $got times, where it must $wanted:" >&2
        printf '%s\n' "$output" | sed 's/^/    /' >&2
        checks_failed=1
    fi
}

check() {
    checks_failed=0
    local output name

    name="an ENEEDAUTH on the first platform"
    output=$(check_case @system-inc/cohere-darwin-arm64 0 - 1 -)
    expect_case "$name" "$output" "exit 1"
    expect_count "$name" "$output" @system-inc/cohere-darwin-arm64 1
    expect_count "$name" "$output" @system-inc/cohere-linux-x64 0
    expect_count "$name" "$output" @system-inc/cohere 0
    expect_case "$name" "$output" "npm holds no trusted publisher for @system-inc/cohere-darwin-arm64 matching \
$trusted_publisher. Check its Settings on npmjs.com, or \`npm trust list @system-inc/cohere-darwin-arm64\`."
    expect_case "$name" "$output" "still to publish at 0.2.9: @system-inc/cohere-darwin-arm64 \
@system-inc/cohere-linux-x64 @system-inc/cohere"
    if [ "$(printf '%s\n' "$output" | grep -c 'npm holds no trusted publisher')" -ne 1 ]; then
        echo "npm-publish: $name said the trusted publisher line other than once" >&2
        checks_failed=1
    fi

    name="an ENEEDAUTH on the dispatcher"
    output=$(check_case @system-inc/cohere 0 - 1 -)
    expect_case "$name" "$output" "exit 1"
    expect_count "$name" "$output" @system-inc/cohere 1
    expect_case "$name" "$output" "still to publish at 0.2.9: @system-inc/cohere"

    name="two transient failures"
    output=$(check_case - 2 - 1 -)
    expect_case "$name" "$output" "exit 0"
    expect_count "$name" "$output" @system-inc/cohere-darwin-arm64 3
    expect_count "$name" "$output" @system-inc/cohere 3

    name="three transient failures"
    output=$(check_case - 3 - 1 -)
    expect_case "$name" "$output" "exit 1"
    expect_count "$name" "$output" @system-inc/cohere-darwin-arm64 3
    expect_case "$name" "$output" \
        "publishing @system-inc/cohere-darwin-arm64 0.2.9 failed three times, so nothing more is published"

    name="a package npm holds already"
    output=$(check_case - 0 @system-inc/cohere-linux-x64 1 -)
    expect_case "$name" "$output" "exit 0"
    expect_count "$name" "$output" @system-inc/cohere-linux-x64 0
    expect_count "$name" "$output" @system-inc/cohere-darwin-arm64 1

    name="a dispatcher served in its second round"
    output=$(check_case - 0 - 2 -)
    expect_case "$name" "$output" "exit 0"
    # npm holds the dispatcher after its first publish, so the second round waits again and publishes nothing.
    expect_count "$name" "$output" @system-inc/cohere 1

    name="a platform package npm drops once"
    output=$(check_case - 0 - 1 @system-inc/cohere-linux-x64:1)
    expect_case "$name" "$output" "exit 0"
    expect_count "$name" "$output" @system-inc/cohere-linux-x64 2
    expect_count "$name" "$output" @system-inc/cohere-darwin-arm64 1
    expect_case "$name" "$output" "republishing @system-inc/cohere-linux-x64 0.2.9, which npm doesn't hold"
    expect_count "$name" "$output" @system-inc/cohere 1

    name="a platform package npm drops every time"
    output=$(check_case - 0 - 1 @system-inc/cohere-linux-x64:9)
    expect_case "$name" "$output" "exit 1"
    expect_count "$name" "$output" @system-inc/cohere-linux-x64 3
    expect_count "$name" "$output" @system-inc/cohere 0
    expect_case "$name" "$output" "npm does not serve every platform package at 0.2.9 after three rounds,"

    name="a platform package npm holds staged for two rounds"
    output=$(check_case - 0 - 1 - @system-inc/cohere-darwin-arm64:2)
    expect_case "$name" "$output" "exit 0"
    expect_count "$name" "$output" @system-inc/cohere-darwin-arm64 3
    expect_case "$name" "$output" \
        "npm holds @system-inc/cohere-darwin-arm64 0.2.9 already, staged and not yet served, so it is waited for rather than published"
    expect_count "$name" "$output" @system-inc/cohere 1

    name="a dispatcher never served"
    output=$(check_case - 0 - 0 -)
    expect_case "$name" "$output" "exit 1"
    expect_case "$name" "$output" "npm does not serve @system-inc/cohere 0.2.9 after three rounds, so the release is not out"

    if [ "$checks_failed" -ne 0 ]; then
        exit 1
    fi
    echo "npm-publish: every case publishes as it must"
}

case ${1:-} in
    publish)
        if [ $# -ne 3 ]; then
            echo "usage: npm-publish.sh publish <version> <wait_for_npm>" >&2
            exit 2
        fi
        VERSION=$2
        wait_for_npm=$3
        publish
        ;;
    check)
        check
        ;;
    *)
        echo "usage: npm-publish.sh publish <version> <wait_for_npm> | npm-publish.sh check" >&2
        exit 2
        ;;
esac
