#!/usr/bin/env bash
# cohere's release profile (#r6sqd2c, #4dfywnt): the CPU profile command/cohere/default.pgo that a release's Go is
# compiled with, made here from fixed training trees and never by hand. It guides both halves of cohere that are Go:
# cohere-go, and the TypeScript compiler and rules. It names functions by package path, so a package that moves loses
# its part of it until this is run again.
#
# A profile from a tree the benchmarks time fits the binary to the benchmark and writes a fitted gain into the record.
# So the trees a gain is read from never train: cohere's root, which the bar row and bench/ measure; the reference,
# the tag steward/Measure.jsonc names, which every landing's performance record times; and www-phi-health and
# api-phi-health for TypeScript. ahra trains, so what bench/ reads on ahra is partly fitted, and isn't evidence of a
# profile's gain.
#
# Each tree trains where it may be, so the profile is made in parts, all from one commit of cohere, and a merge joins
# them. Adamic and Loom train as Loom jobs, each `ahra loom job '<command>' --kind measure --at <tree>@<its commit>
# --beside cohere@<the commit trained> --keep part.pgo`, the command sourcing the job's opening and then running this
# from $LOOM_JOB_BESIDE. Adamic's is the other way round, at cohere with adamic beside it, since Adamic holds a cohere
# of its own and Loom lays no second one. ahra never leaves the one Mac it lives on, so it trains there. Then the merge,
# from the root of a cohere checkout:
#
#   train_profile.sh adamic part.pgo --commit <sha>            in a job, Adamic's Go
#   train_profile.sh adamic-loom part.pgo --commit <sha>       in a job, Loom's Go
#   train_profile.sh loom part.pgo --commit <sha>              in a job, Loom's TypeScript, after an edit
#   train_profile.sh ahra <file> [--commit <sha>]              on ahra's own Mac, its TypeScript, cold
#   train_profile.sh merge <part> <part> <part> <part>         the four, in any order
#
# --work <new directory> says where a part's build and runs go. A job's tree is thrown away when it ends, so Loom's is
# edited in it; the script edits nothing outside a job. ahra is read where it is, at whatever it holds, and never
# cloned or copied: its runs fix nothing and read and write no cache, so only profiles come of them, and a profile names
# cohere's functions and nothing of ahra's.
#
# What a part does:
#   build   cohere at the commit, as a release builds it but with -pgo=off, so the profile describes a binary no profile
#           shaped, and with a recorder: every process of a run writes its own CPU profile. `--profile` isn't used,
#           since a run given it replays no finding, and so does all the work a run after an edit is spared
#   Go      a --no-cache run that fills the system store, then two recorded --no-cache runs over every build (the bar
#           row), then one recorded run over an empty project store, each held to checking the Go project alone
#   Loom's TypeScript   a run that fills a cache, then four recorded runs, each after one line is added: twice to a file
#           many others import, whose edit is felt through a third of the tree, and twice to one only tests import,
#           whose edit is felt by few. These are the runs a person waits on, so each is held to having replayed
#           findings, and the light ones to having rerun almost no other file. A light run samples far less CPU, so the
#           two kinds are weighed the same
#   ahra's  two recorded --no-cache runs
#
# What the merge weighs: Go's compiler calls a call site hot by its share of all the samples, so a language with more
# samples would leave the other's functions cold. Go and TypeScript weigh the same, and within TypeScript the cold runs
# and the runs after an edit do. Samples in the kernel calls the runtime makes for memory are dropped first: macOS's
# profiler counts them several times over (#zqsdzbq), and no profile speeds them.
#
# The profile lands in a commit of its own that names the commit trained and quotes what this printed. Anything that
# fails refuses, saying what, and leaves the checkout's profile as it was.
set -u

fail() {
  echo "train_profile: $*" >&2
  exit 1
}

# The trees that train in a job, each at one commit. Moving one, or adding a tree, is a decision of its own, made here
# and said in the commit that makes it, since it changes every profile made after it.
adamicCommit=e8d9f113a62cce352667c91461c0ad42c9402ca4
adamicTree=cca0bfca4c0ea5d48d7307c2f78c93e5841f5a0e
adamicCohere=64f353d9bcd840abbba0a07ac26dd4d1c77d1d58
adamicLoomCommit=4c5415ff984c2cc31096d500b8956104ebf96638
loomCommit=1fc2a11ef13dcb274c5464fd578a3a07906255a2
# The files Loom's runs edit: 98 files import the first, by the import lines at that commit, and only tests import the
# second, a route Next loads by its path.
loomManyImport=source/control/ControlHost.ts
loomFewImport='app/[[...path]]/route.ts'
# The reference tag, whose commit every landing's performance record times, is refused as the commit trained, since
# cohere at that commit would be the tree the record times. It is the tag steward/Measure.jsonc names, written here
# since a shell script reads no JSON, and held equal to it by internal/release/packaging's
# TestTheProfileScriptRefusesTheTagMeasureJsoncNames, so a refresh that moves one alone is red. Its commit is read
# from the tag, which a ruleset keeps from ever moving, so it is never written down here, and a checkout without the
# tag refuses rather than merge unchecked. The merge asks, since a job's copy of cohere holds no tags.
referenceTag=performance/2026-12-12

usage="it takes adamic, adamic-loom, loom or ahra and a file for the part, or merge and the four parts"
[ $# -ge 2 ] || fail "$usage"
making=$1
shift
files=()
commit=
work=
while [ $# -gt 0 ]; do
  case $1 in
    --commit | --work)
      [ $# -ge 2 ] || fail "$1 needs a value"
      if [ "$1" = --commit ]; then commit=$2; else work=$2; fi
      shift 2
      ;;
    -*) fail "$1 is not an argument this takes; the top of $0 says what it takes" ;;
    *)
      files+=("$1")
      shift
      ;;
  esac
done
case $making in
  adamic | adamic-loom | loom | ahra) [ "${#files[@]}" = 1 ] || fail "$usage" ;;
  merge) [ "${#files[@]}" = 4 ] || fail "$usage" ;;
  *) fail "$usage" ;;
esac

# Every go command and run reads none of the caller's Go or cohere settings that change what is compiled or checked.
clean=(env -u GOFLAGS -u GOGC -u GOMEMLIMIT -u GOMAXPROCS -u GODEBUG -u GOARM64 -u GOWORK -u CI -u COHERE_SYSTEM_CACHE
  -u COHERE_PROJECT_KIND -u COHERE_CACHE_DIRECTORY -u COHERE_VERDICT_FD GOTOOLCHAIN=local)

# samples is a profile's line naming its duration and the CPU it sampled, as pprof prints it.
samples() {
  "${clean[@]}" go tool pprof -top -nodecount=1 "$1" 2>/dev/null | grep -m 1 'Total samples' | sed 's/^ *//'
}

# sampleCount is how many samples a profile holds, the number Go's compiler weighs a call by.
sampleCount() {
  "${clean[@]}" go tool pprof -top -nodecount=1 -sample_index=samples "$1" 2>/dev/null |
    sed -n 's/.*Total samples = \([0-9][0-9]*\).*/\1/p' | head -n 1
}

# join merges the profiles after $1 into $1, without the kernel calls the runtime makes for memory.
kernelMemoryCalls='^runtime\.(madvise|mmap|munmap|sysUsedOS|sysUnusedOS)$'
join() {
  joinInto=$1
  shift
  "${clean[@]}" go tool pprof -proto -ignore="$kernelMemoryCalls" "$@" > "$joinInto" 2> "$joinInto.err" &&
    [ -s "$joinInto" ] || fail "merging into $joinInto: $(tail -n 1 "$joinInto.err")"
}

# weigh writes the profile $1 to $2 scaled up to $3 samples, so profiles weighed the same and then joined count the
# same. It refuses one that holds more, since pprof rounds each sample's count down when it divides, which loses every
# small one: a profile halved by it kept a ninth of its samples rather than half.
weigh() {
  weighCount=$(sampleCount "$1")
  [ -n "$weighCount" ] && [ "$weighCount" -gt 0 ] || fail "$1 holds no samples"
  [ "$weighCount" -le "$3" ] || fail "$1 holds $weighCount samples, over the $3 it is scaled up to"
  "${clean[@]}" go tool pprof -proto -divide_by="$(awk "BEGIN { printf \"%.9f\", $weighCount / $3 }")" "$1" \
    > "$2" 2> "$2.err" && [ -s "$2" ] || fail "weighing $1: $(tail -n 1 "$2.err")"
}

# partOf is the tree and the commit the part in the file $1 says it is, as writePart left them.
partOf() {
  "${clean[@]}" go tool pprof -comments "$1" 2>/dev/null |
    sed -n 's/^cohere training part \([a-z-]*\), trained at \([0-9a-f]\{40\}\)$/\1 \2/p'
}

if [ "$making" = merge ]; then
  checkout=$(pwd -P)
  [ "$(git rev-parse --show-toplevel 2>/dev/null)" = "$checkout" ] && [ -d command/cohere ] ||
    fail "run the merge from the root of a cohere checkout, which $checkout is not"
  reference=$(git rev-parse --verify --quiet "refs/tags/$referenceTag^{commit}") ||
    fail "this checkout holds no tag $referenceTag, the commit land times, which is never trained; fetch it first" \
      "(git fetch origin tag $referenceTag)"
  work=$(mktemp -d "${TMPDIR:-/tmp}/cohere-profile.XXXXXX") || fail "making a work directory"
  trained=
  for part in "${files[@]}"; do
    read -r partTree partCommit <<< "$(partOf "$part")"
    [ -n "${partCommit:-}" ] || fail "$part is not a part this made"
    [ ! -e "$work/$partTree.pb" ] || fail "$partTree is here twice, and the merge takes each tree's part once"
    [ -z "$trained" ] || [ "$trained" = "$partCommit" ] ||
      fail "the parts trained different commits, $partTree at $partCommit and the ones before it at $trained"
    trained=$partCommit
    cp "$part" "$work/$partTree.pb" || fail "reading $part"
  done
  [ "$trained" != "$reference" ] || fail "$trained is $referenceTag, which land times, so it is never trained"
  join "$work/go.pb" "$work/adamic.pb" "$work/adamic-loom.pb"
  weigh "$work/ahra.pb" "$work/cold-weighed.pb" 1000000
  weigh "$work/loom.pb" "$work/edit-weighed.pb" 1000000
  join "$work/typescript.pb" "$work/cold-weighed.pb" "$work/edit-weighed.pb"
  weigh "$work/go.pb" "$work/go-weighed.pb" 10000000
  weigh "$work/typescript.pb" "$work/typescript-weighed.pb" 10000000
  join "$work/default.pgo" "$work/go-weighed.pb" "$work/typescript-weighed.pb"
  # The repository is public and keeps every profile it ever held, so this one is made small and nameless: only the
  # calls Go's compiler reads, with no path of a machine it was recorded on. preprofile, which every build runs on it
  # first, has to write the same bytes from both.
  "${clean[@]}" go run ./internal/release/tools/compact_profile "$work/default.pgo" "$work/compact.pgo" ||
    fail "compacting the profile"
  for read in default compact; do
    "${clean[@]}" go tool preprofile -i "$work/$read.pgo" -o "$work/$read.read" || fail "reading the $read profile"
  done
  cmp -s "$work/default.read" "$work/compact.read" || fail "Go's compiler reads the compact profile differently"
  cp "$work/compact.pgo" "$checkout/command/cohere/default.pgo" || fail "writing command/cohere/default.pgo"
  if command -v shasum > /dev/null; then
    digest=$(shasum -a 256 < "$checkout/command/cohere/default.pgo" | cut -c 1-64)
  else
    digest=$(sha256sum < "$checkout/command/cohere/default.pgo" | cut -c 1-64)
  fi
  echo "merged four parts trained at $trained, Go and TypeScript weighed the same, and so TypeScript's cold and edit" \
    "runs:"
  for tree in adamic adamic-loom loom ahra; do
    echo "  $tree, $(samples "$work/$tree.pb")"
  done
  echo "wrote command/cohere/default.pgo, whose sha256 is $digest, which a release built with it names as sha256" \
    "$(echo "$digest" | cut -c 1-12)"
  exit 0
fi

# requireAhraInPlace refuses unless this is a Mac with ahra's own checkout at ~/Projects/ahra, a clone's own directory
# and no worktree, so ahra is never laid on a box to train there.
requireAhraInPlace() {
  [ "$(uname -s)" = Darwin ] || fail "ahra trains only on the Mac it lives on, and this is $(uname -s)"
  [ -d "$HOME/Projects/ahra/.git" ] || fail "ahra trains where it is, at ~/Projects/ahra, and it isn't here"
}

# requireJobAt refuses unless this is a Loom job whose own tree is the repository $1 at the commit $2, untouched. A
# job's tree is thrown away when it ends, so a run may edit it.
requireJobAt() {
  [ -n "${LOOM_JOB_REPOSITORY:-}" ] && [ -n "${LOOM_JOB_BESIDE:-}" ] ||
    fail "$1 trains in a Loom job alone, at $1@$2 beside cohere, whose tree is thrown away when it ends"
  requireJobHead=$(git rev-parse HEAD 2>/dev/null) || fail "the job's tree is not a repository"
  [ "$requireJobHead" = "$2" ] || fail "the job is at $requireJobHead, and $1 trains at $2"
  requireJobChanged=$(git status --porcelain --untracked-files=no --ignore-submodules=all) ||
    fail "git can't read the status of the job's tree"
  [ -z "$requireJobChanged" ] ||
    fail "the job's tree has changes: $(echo "$requireJobChanged" | head -n 3 | tr '\n' ' ')"
}

# requireAdamicBeside refuses unless this is a Loom job at the cohere trained, with adamic laid beside it. That it is
# adamic at its commit is held once its copy is a repository, by repositoryOfAdamic.
requireAdamicBeside() {
  [ -n "${LOOM_JOB_REPOSITORY:-}" ] && [ -f "${LOOM_JOB_BESIDE:-}/libraries/cohere/go.mod" ] ||
    fail "adamic trains in a Loom job alone, at cohere@<the commit trained> beside adamic@$adamicCommit"
  requireJobAt cohere "$commit"
}

part=${files[0]}
case $making in
  adamic) requireAdamicBeside ;;
  adamic-loom) requireJobAt adamic-loom "$adamicLoomCommit" ;;
  loom) requireJobAt loom "$loomCommit" ;;
  ahra) requireAhraInPlace ;;
esac
: > "$part" || fail "writing $part"
part=$(cd "$(dirname "$part")" && pwd -P)/$(basename "$part")

if [ -n "$work" ]; then
  mkdir -p "$work" || fail "making $work"
  [ -z "$(ls -A "$work")" ] || fail "$work is not empty, and everything this writes goes in a new directory"
else
  work=$(mktemp -d "${LOOM_JOB_SCRATCH:-${TMPDIR:-/tmp}}/cohere-profile.XXXXXX") || fail "making a work directory"
fi
work=$(cd "$work" && pwd -P)
mkdir -p "$work/runs" "$work/system" "$work/cache" || fail "laying out $work"

# checkOutAt clones the checkout $1 into $2 at the commit $3, sharing its objects, and each submodule from $1's own
# checkout of it, at the commit $3's tree records. A checkout that lacks the commit refuses.
checkOutAt() {
  git -C "$1" cat-file -e "$3^{commit}" 2>/dev/null || fail "$1 doesn't hold $3, so $2 can't be checked out"
  git clone -q --shared --no-checkout "$1" "$2" && git -C "$2" checkout -q --detach "$3" || fail "checking out $2 at $3"
  git -C "$2" ls-tree -r HEAD | awk '$2 == "commit" { print $3 "\t" $4 }' | while IFS=$'\t' read -r pin path; do
    checkOutAt "$1/$path" "$2/$path" "$pin"
  done || exit 1
}

# repositoryOfAdamic copies the adamic beside this job into the work directory and makes it the repository it is in a
# checkout, since cohere-go asks git what files a workspace holds and a tree laid beside a job has no repository. Its
# cohere and that one's compiler are repositories of their own there, as submodules are. The tree git writes from the
# copy has to be the one adamic's commit names, so this is adamic at that commit to the byte. Loom's notes of what it
# laid, in .tracked, are no part of adamic, so git ignores them.
repositoryOfAdamic() {
  cp -R "$LOOM_JOB_BESIDE" "$work/adamic" && chmod -R u+w "$work/adamic" || fail "copying adamic from beside the job"
  madeBy=(-c user.name=training -c user.email=training@example.com -c commit.gpgsign=false -c core.hooksPath=/dev/null)
  for inside in libraries/cohere/libraries/typescript_go libraries/cohere; do
    git init -q "$work/adamic/$inside" && git -C "$work/adamic/$inside" "${madeBy[@]}" add -A . 2> /dev/null &&
      git -C "$work/adamic/$inside" "${madeBy[@]}" commit -q -m "$inside" || fail "making $inside a repository"
  done
  git init -q "$work/adamic" && echo '/.tracked/' >> "$work/adamic/.git/info/exclude" &&
    git -C "$work/adamic" add -A -f -- . ':(exclude)libraries/cohere' ':(exclude).tracked' &&
    git -C "$work/adamic" update-index --add --cacheinfo "160000,$adamicCohere,libraries/cohere" &&
    git -C "$work/adamic" "${madeBy[@]}" commit -q -m adamic || fail "making adamic a repository"
  repositoryTree=$(git -C "$work/adamic" rev-parse 'HEAD^{tree}')
  [ "$repositoryTree" = "$adamicTree" ] ||
    fail "what is beside this job is not adamic at $adamicCommit: its tree is $repositoryTree, not $adamicTree"
  # Settings for its Node fixtures' TypeScript, kept below the root, where cohere refuses settings and so the whole run.
  # This part is adamic's Go, which never reads them.
  nestedSettings=go/compiler/load/projects/node/Cohere.ts
  if [ -f "$work/adamic/$nestedSettings" ]; then
    git -C "$work/adamic" rm -q "$nestedSettings" &&
      git -C "$work/adamic" "${madeBy[@]}" commit -q -m "without $nestedSettings" || fail "removing $nestedSettings"
  fi
}

# The source is the commit trained. A job lays cohere's beside its tree, at the commit the ask named, read-only and with
# no repository but a note of that commit, and its copy is what builds. On ahra's own Mac it is a clone of this
# checkout.
if [ "$making" = ahra ]; then
  checkout=$(pwd -P)
  [ "$(git rev-parse --show-toplevel 2>/dev/null)" = "$checkout" ] && [ -d command/cohere ] ||
    fail "run it from the root of a cohere checkout, which $checkout is not"
  trained=$(git rev-parse --verify --quiet "${commit:-HEAD}^{commit}") || fail "this checkout holds no commit $commit"
  checkOutAt "$checkout" "$work/source" "$trained"
  tree=$(cd "$HOME/Projects/ahra" && pwd -P)
elif [ "$making" = adamic ]; then
  trained=$commit
  cp -R . "$work/source" && chmod -R u+w "$work/source" || fail "copying cohere from the job's tree"
  repositoryOfAdamic
  tree=$work/adamic
else
  trained=$commit
  echo "$trained" | grep -q -E '^[0-9a-f]{40}$' || fail "a job names the cohere beside it with --commit, all 40 digits"
  [ -d "$LOOM_JOB_BESIDE/command/cohere" ] || fail "there is no cohere beside this job, at $LOOM_JOB_BESIDE"
  laid=$(cat "$LOOM_JOB_BESIDE/.tracked/HEAD" 2>/dev/null) || fail "Loom left no note of which cohere it laid"
  [ "$laid" = "$trained" ] || fail "the cohere beside this job is $laid, and --commit says $trained"
  cp -R "$LOOM_JOB_BESIDE" "$work/source" && chmod -R u+w "$work/source" || fail "copying cohere from beside the job"
  tree=$(pwd -P)
fi

echo "on $(hostname), $(sysctl -n hw.ncpu 2>/dev/null || nproc) cores, $(go version), load $(uptime | sed 's/.*: //')"
treeCommit=$(git -C "$tree" rev-parse HEAD)
[ "$making" != adamic ] || treeCommit=$adamicCommit # Its copy's own commit is this script's, and proven to be this one.
echo "training cohere $trained on $making at $treeCommit, in $work"

# The recorder, in the build that trains alone: each process profiles itself from its start and writes the profile as it
# exits, to a file of its own in the directory COHERE_TRAINING_PROFILES names.
boundary=$work/source/internal/process_boundary
[ "$(grep -c 'os\.Exit(' "$boundary/process_boundary.go")" = 2 ] ||
  fail "process_boundary.go no longer ends the process in the two places the recorder takes over"
sed 's/os\.Exit(/exitRecorded(/' "$boundary/process_boundary.go" > "$work/process_boundary.go" &&
  cp "$work/process_boundary.go" "$boundary/process_boundary.go" || fail "adding the recorder"
cat > "$boundary/training_recorder.go" << 'RECORDER' || fail "adding the recorder"
package process_boundary

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime/pprof"
)

var recording *os.File

func init() {
	directory := os.Getenv("COHERE_TRAINING_PROFILES")
	if directory == "" {
		return
	}
	file, err := os.Create(filepath.Join(directory, fmt.Sprintf("%d.pprof", os.Getpid())))
	if err == nil {
		err = pprof.StartCPUProfile(file)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "training recorder:", err)
		os.Exit(3)
	}
	recording = file
}

func exitRecorded(code int) {
	if recording != nil {
		pprof.StopCPUProfile()
		if err := recording.Close(); err != nil {
			fmt.Fprintln(os.Stderr, "training recorder:", err)
			code = 3
		}
	}
	os.Exit(code)
}
RECORDER

(cd "$work/source" && "${clean[@]}" CGO_ENABLED=0 go build -trimpath -buildvcs=false -pgo=off -ldflags='-s -w' \
  -o "$work/cohere" ./command/cohere) > "$work/build.log" 2>&1 ||
  fail "cohere didn't build at $trained: $(tail -n 3 "$work/build.log" | tr '\n' ' ')"
echo "built cohere at $trained with no profile"

# run runs cohere once in the tree as the run named $1, checking without fixing, with the flags after $2, and keeps its
# processes' profiles when $2 is "keep". It is waited for whole, so the work after the answer is in the profile too. A
# run that exits 2 or more checked nothing, and so did one that never said what types and lint it checked, whatever its
# exit code, so either refuses: a profile of that is a profile of a run nobody makes.
kept=()
run() {
  runName=$1
  runKeep=$2
  shift 2
  runDirectory=$work/runs/$runName
  mkdir -p "$runDirectory" || fail "making $runDirectory"
  runRecords=
  [ "$runKeep" != keep ] || runRecords=$runDirectory
  (cd "$tree" && "${clean[@]}" ${kind:+COHERE_PROJECT_KIND=$kind} COHERE_WAIT=1 PWD="$tree" GOPROXY=off \
    COHERE_SYSTEM_CACHE="$work/system" COHERE_TRAINING_PROFILES="$runRecords" "$work/cohere" \
    ${kind:+--directory "$tree"} --no-fix --verbose "$@" \
    > "$runDirectory.out" 2> "$runDirectory.err")
  runCode=$?
  [ "$runCode" -le 1 ] || fail "the $runName run exited $runCode: $(tail -n 2 "$runDirectory.err" | tr '\n' ' ')"
  for phase in types lint; do
    grep -q -E "^$phase: .* over [0-9]+ files" "$runDirectory.out" ||
      fail "the $runName run exited $runCode and checked no $phase:" \
        "$(cat "$runDirectory.out" "$runDirectory.err" | tail -n 12)"
  done
  # Each project a run checks says its types once. A Go run says one, or it trained on another language too.
  [ -z "$kind" ] || [ "$(grep -c -E '^types: ' "$runDirectory.out")" = 1 ] ||
    fail "the $runName run checked more than the Go project: $(grep -E '^types: ' "$runDirectory.out" | tr '\n' ' ')"
  echo "ran $runName ($*): exit $runCode, $(tail -n 1 "$runDirectory.out")"
  grep -E '^(types|lint): ' "$runDirectory.out" | sed 's/^/  /'
  if [ "$runKeep" = keep ]; then
    ls "$runDirectory"/*.pprof > /dev/null 2>&1 || fail "the $runName run left no profile"
    kept+=("$runDirectory"/*.pprof)
  fi
}

# edited adds a line to the file $2 of the job's tree, runs as the run named $1 over the cache, and refuses unless the
# run replayed findings, since one that linted every file again is no run after an edit.
edited() {
  [ -f "$tree/$2" ] || fail "loom holds no $2 to edit"
  echo "// Edited for the $1 run." >> "$tree/$2"
  run "$1" keep --cache-directory "$work/cache"
  grep -q -E '^lint: .* files replayed from cache' "$work/runs/$1.out" ||
    fail "the $1 run replayed no findings, so it isn't the run a person makes after an edit"
}

# rerunAtMost refuses unless the run named $1 ran its type-aware rules again on $2 files or fewer.
rerunAtMost() {
  rerun=$(sed -n 's/^lint: .*type-aware rules ran again on \([0-9][0-9]*\) of them.*/\1/p' "$work/runs/$1.out" |
    head -n 1)
  [ -n "$rerun" ] && [ "$rerun" -le "$2" ] ||
    fail "the $1 run ran type-aware rules again on ${rerun:-an unsaid number of} files, over the $2 of a light edit"
}

kind=
case $making in
  adamic | adamic-loom)
    kind=GoModule
    run fill discard --no-cache
    run bar1 keep --no-cache
    run bar2 keep --no-cache
    run cold keep --cache-directory "$work/cache"
    ;;
  loom)
    run fill discard --cache-directory "$work/cache"
    edited many1 "$loomManyImport"
    edited many2 "$loomManyImport"
    join "$work/many.pb" "${kept[@]}"
    kept=()
    edited few1 "$loomFewImport"
    rerunAtMost few1 50
    edited few2 "$loomFewImport"
    rerunAtMost few2 50
    join "$work/few.pb" "${kept[@]}"
    weigh "$work/many.pb" "$work/many-weighed.pb" 500000
    weigh "$work/few.pb" "$work/few-weighed.pb" 500000
    echo "edits felt widely, $(samples "$work/many.pb")"
    echo "edits felt by few, $(samples "$work/few.pb")"
    kept=("$work/many-weighed.pb" "$work/few-weighed.pb")
    ;;
  ahra)
    run cold1 keep --no-cache
    run cold2 keep --no-cache
    ;;
esac

join "$work/part.pb" "${kept[@]}"
"${clean[@]}" go tool pprof -proto -add_comment="cohere training part $making, trained at $trained" "$work/part.pb" \
  > "$part" 2> "$work/part.err" && [ -s "$part" ] || fail "writing $part: $(tail -n 1 "$work/part.err")"
echo "wrote the $making part to $part: $(samples "$part")"
