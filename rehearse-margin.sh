exec 2>/dev/null
export PATH="/opt/loom-tools/xcodegen/2.45.4/bin:$PATH"
command -v xcodegen >/dev/null || { echo "GAP xcodegen"; exit 3; }
W="$(mktemp -d "${TMPDIR:-/tmp}/race.XXXXXX")"; mkdir -p "$W/App/Sources" "$W/home"; cd "$W/App" || exit 1
printf 'name: App\noptions:\n  bundleIdPrefix: test\ntargets:\n  App:\n    type: framework\n    platform: macOS\n    deploymentTarget: "15.0"\n    sources: [Sources]\n' > project.yml
printf 'public struct Counter { public var items: [Int] = [] }\n' > Sources/Counter.swift
xcodegen generate > "$W/gen.log" 2>&1 || { cat "$W/gen.log"; exit 1; }
xcodebuild -version | tr '\n' ' '; echo; cores=$(sysctl -n hw.ncpu); echo "cores $cores"
D="$W/derived"; B="$D/Build/Intermediates.noindex/XCBuildData"; n=0
build() { env CFFIXED_USER_HOME="$W/home" $2 xcodebuild build -project App.xcodeproj -scheme App -derivedDataPath "$D" CODE_SIGNING_ALLOWED=NO "ROUND_NUMBER=$1" > "$W/last.log" 2>&1; }
build 0 ""; echo "first build exit=$? stores $(ls "$B"/*.xcbuilddata/task-store.msgpack 2>/dev/null | wc -l | tr -d ' ')"
round() { # name, extra environment: when the store was written against the plan's own file and the build's end
  n=$((n + 1)); ls -d "$B"/*.xcbuilddata | sort > "$W/before"; build $n "$2"; code=$?; ended=$(perl -MTime::HiRes=time -e 'print time')
  ls -d "$B"/*.xcbuilddata | sort > "$W/after"; new=$(comm -13 "$W/before" "$W/after" | head -1)
  [ -n "$new" ] || { echo "$1 exit=$code NO-FOLDER"; return; }
  [ -f "$new/task-store.msgpack" ] || { sleep 2; late=never; [ -f "$new/task-store.msgpack" ] && late=yes; echo "$1 exit=$code STORE-no two-seconds-later=$late holds: $(ls "$new" | tr '\n' ' ')"; return; }
  perl -e 'printf "%s STORE-yes written %.3fs after the plan, %.3fs before the end\n", $ARGV[0], $ARGV[2] - $ARGV[1], $ARGV[3] - $ARGV[2]' "$1" "$(stat -f %Fm "$new/manifest.json")" "$(stat -f %Fm "$new/task-store.msgpack")" "$ended"
}
for i in 1 2 3; do round idle-plain ""; round idle-sync "UseSynchronousBuildDescriptionSerialization=YES"; done
pids=""; for i in $(seq 1 $((cores * 2))); do ( exec perl -e 'my $end = time + 90; while (time < $end) { my $x = 0; $x += $_ for 1..100000 }' ) & pids="$pids $!"; done
end=$(( $(date +%s) + 60 )); while [ "$(date +%s)" -lt $end ]; do round busy-plain ""; round busy-sync "UseSynchronousBuildDescriptionSerialization=YES"; done
for p in $pids; do kill "$p"; done; wait
echo DONE
