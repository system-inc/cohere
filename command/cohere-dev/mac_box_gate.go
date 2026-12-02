package main

import "github.com/system-inc/cohere/internal/typescript_submodule"

// macBoxScript is what the integrate job runs on Shackler to test a merge (integrate_job_run.go). It was the script a
// gate box ran when a landing's tests went to a house Mac through Loom's gap (#rr818c8): the commit went into Loom's
// feed, Operations' bridge carried it to each house Mac's root-owned /opt/loom-mirrors/cohere.git, and the box fetched
// it from there. The integrate job lays its tree itself (macBoxLaidTreeLine), and the house mirrors are what
// `cohere-dev measure` reads on Shackler (performance.go).

// The Mac's mirrors, which Operations' bridge fills; the words a box refuses with when hers lacks the commit; the one
// directory the box's script works in, under loom's home; and the configuration file it names the mirrors safe in.
const (
	macBoxMirrors      = "/opt/loom-mirrors"
	macBoxMirrorLacks  = "this box's mirror doesn't hold "
	macBoxScratch      = "~/scratch/system_cohere_tools"
	macBoxSafeSettings = "safe-directory.gitconfig"
)

// macBoxMirrorLine is macBoxScript's line naming the mirrors, how many times it asks whether one holds a commit and
// how many seconds apart: the bridge can lag the feed, so a mirror that lacks it is asked 10 times, 20 seconds apart,
// for 3 minutes, before the box refuses. A test replaces the line to point the script at mirrors of its own.
const macBoxMirrorLine = "mirrors=" + macBoxMirrors + "; tries=10; pause=20"

// macBoxIntegrateCacheLine is macBoxScript's line setting integrateCache, sharedBoxGate's kept Go cache
// (sharedBoxCacheBlock), to none: set in the script itself, so no variable in a shared box's environment can keep a
// cache there. The integrate job on Shackler alone replaces it with its own setting (integrate_job_run.go).
const macBoxIntegrateCacheLine = `integrateCache=""`

// integrateJobLine is the line of macBoxScript and performanceScript saying the script runs in no integrate job: set in
// the script itself, so no variable in an account's environment can make it one. The integrate job alone replaces it
// with integrateJobSetting (integrate_job_run.go), which is what lets each script read the module set Loom laid for the
// job, with a kept cache or without one (sharedBoxGate, performance.go).
const (
	integrateJobLine    = `integrateJob=""`
	integrateJobSetting = `integrateJob=1`
)

// macBoxLaidTreeLine is macBoxScript's line naming the tree it tests when another laid it: empty on a gate box, which
// checks the commit out itself under its scratch, and in an integrate job the tree the job laid and stamped by content
// (stampTreeTimes), which the job alone replaces it with (integrate_job_run.go). Tested in its own checkout, an
// integrate job's tests read files the checkout had just written, each at the moment it was written, and go test's
// cache, which keys a test on the times of the files it opens, missed nearly every package: J-hy1ttx3 stamped its laid
// tree and tested another, 328 packages run and 110 replayed (#ntrewm3).
const macBoxLaidTreeLine = `laidTree=""`

// macBoxTestWorkLine is macBoxScript's line naming where each go test keeps its work directory: empty on a gate box,
// which keeps none, and in an integrate job a folder of the job's scratch, which the job alone replaces it with and
// empties before and after the tests. There each test that ran leaves testlog.txt, the files and variables it read,
// which the job reads to name what a rerun reread (testReads, #d49qcjg).
const macBoxTestWorkLine = `testWork=""`

// macBoxBesideLine is macBoxScript's line saying whether the integrate job's forecast asks its test parts beside each
// other or one after another (testsForecast, #ca09g8n): empty on a gate box, which runs them as boxBesideVariable
// asks, and in an integrate job `on` or `off`, which the job alone replaces it with. Set in the script itself, so in an
// integrate job no variable of its environment moves the choice, and nothing the tests' environment holds says it.
const macBoxBesideLine = `besideAsked=""`

// macBoxBuildOnlyLine is macBoxScript's line saying the script runs the tests, and macBoxBuildOnlySetting the one the
// integrate job's build step alone replaces it with (integrate_job_run.go): set in the script itself, so no variable in
// an account's environment can make a run build and test nothing. Set, sharedBoxGate sets the tests' environment
// whole, compiles every package the tests would run into their Go cache, and ends before any test (#kyrtfvq).
const (
	macBoxBuildOnlyLine    = `buildOnly=""`
	macBoxBuildOnlySetting = `buildOnly=1`
)

// macBoxWholeTreeLine is macBoxScript's line for the whole tree readers (wholeTreeReaders): empty on a gate box, which
// runs every package in its one go test. In an integrate job it is replaced twice. Once with wholeTreeBuild, the folder
// the script builds each keyed reader's test binary into and then ends, testing nothing (wholeTreeBinaries), and
// wholeTreeRaceBuild, the import paths whose -race binary it builds beside. Then with the due readers' import paths and
// the wrapper that runs each one's keyed binary, and the due race tokens and the wrapper that runs each one's keyed
// -race binary (integrateJobRun.wholeTree).
const macBoxWholeTreeLine = `wholeTreeDue=""; wholeTreeExec=""; wholeTreeRaceDue=""; wholeTreeRaceExec=""; ` +
	`wholeTreeBuild=""; wholeTreeRaceBuild=""`

// macBoxTemporaryBlock makes gatetemp, the tests' temporary directory: a new one each run on a gate box, under the
// account's `TMPDIR`, and in an integrate job one path every job, made empty first: inside the kept cache when one is
// kept, else under the script's base, which the integrate kind's fixed home holds at one path (#e94a6r4). go test's
// cache keys a test on the `TMPDIR` it read, which t.TempDir reads, so a directory named anew each job misses every
// package that makes one: J-5j0jbp5, on the runner's cache with no kept one, replayed 73 of 438. Never a fixed /tmp:
// an integrate job in Shackler's sandbox may write its own tmp and its kept cache, and /tmp refused it (J-7dhfcty). The
// integrate job is serial (integrate_job_run.go), so no two runs share the path.
const macBoxTemporaryBlock = `if [ -n "$integrateCache" ] || [ -n "$integrateJob" ]; then
  gatehome="${integrateCache:-$base}"
  gatetemp="$gatehome/temporary"
  { chmod -R u+w "$gatetemp" 2>/dev/null || true; rm -rf "$gatetemp"; } || refuse "$gatetemp couldn't be emptied"
  mkdir -p "$gatehome" && mkdir -m 700 "$gatetemp" || refuse "$gatetemp couldn't be made"
else
  gatetemp=$(mktemp -d "${TMPDIR:-/tmp}/cohere-gate.XXXXXX") || refuse "no temporary directory could be made"
fi
`

// macBoxMirrorReads is how a Mac's script reads her mirrors, given base, mirrors, tries, pause and refuse before it: it
// writes the configuration file naming both mirrors safe, removed when the script ends unless it is removed sooner, and
// defines held, which waits for a mirror to hold a commit. The tests' script (macBoxScript) and the measurement on
// Shackler (performance.go) read them the same way.
//
// The mirrors are root's, and git refuses another owner's repository as dubious unless safe.directory names it. Git
// 2.43 reads that setting for a fetch's source only from global or system configuration, since `-c safe.directory`
// reaches the fetch but not the upload-pack it starts in the source (@system_cohere_go_codebase's 3ddc75cb in
// cohere-pairs, measured on Lunatic and Pupa). So the script writes a configuration file of its own naming both
// mirrors, and gives it to each git that reads them as GIT_CONFIG_GLOBAL.
const macBoxMirrorReads = `safe="$base/` + macBoxSafeSettings + `"
printf '[safe]\n\tdirectory = "%s"\n\tdirectory = "%s"\n' "$mirrors/cohere.git" "$mirrors/TypeScript.git" > "$safe"
trap 'rm -f "$safe"' EXIT
# held waits for the mirror $1 to hold the commit $2, asking again while git says only that it lacks it, and refuses
# at once when git can't read the mirror at all, in git's words.
held() {
  try=1
  while :; do
    if said=$(GIT_CONFIG_GLOBAL="$safe" git -C "$mirrors/$1" rev-parse --verify --quiet "$2^{commit}" 2>&1); then
      return 0
    else
      code=$?
    fi
    [ "$code" = 1 ] || refuse "$mirrors/$1 didn't read: $(echo "$said" | tail -n 1)"
    [ "$try" -lt "$tries" ] || return 1
    sleep "$pause"; try=$((try + 1))
  done
}
`

// typeScriptPathReads defines typeScriptPath, which the scripts that lay or read a tree's compiler find it with, the
// gate's (macBoxScript) and the measurement's (performanceScript): it prints where the tree $1 holds the compiler at
// the commit $2, read from that commit's own .gitmodules as typescript_submodule.PathAt reads it, the path of the one
// submodule whose url's last element is TypeScript, bare or ending in .git, and typescript_submodule.Path for a commit
// with no .gitmodules. Main's scripts lay every merge, so one that moves the compiler is laid where it says. It fails
// for a .gitmodules naming no such submodule, or two, or a path that isn't one inside the tree, as
// typescript_submodule.In refuses it: the scripts lay, move and remove the compiler's checkout at that path, and the
// commit naming it may be a pull request's merge.
const typeScriptPathReads = `typeScriptPath() {
  local listing named path
  listing=$(git -C "$1" ls-tree "$2" -- .gitmodules) || return 1
  if [ -z "$listing" ]; then echo '` + typescript_submodule.Path + `'; return 0; fi
  named=$(git -C "$1" config --blob "$2:.gitmodules" --get-regexp '^submodule\..*\.url$' |
    while read -r key url; do
      url=${url%/}; url=${url%.git}
      case "/$url" in (*/TypeScript|*:TypeScript) name=${key#submodule.}; echo "${name%.url}" ;; esac
    done) || return 1
  case "$named" in (''|*$'\n'*) return 1 ;; esac
  path=$(git -C "$1" config --blob "$2:.gitmodules" "submodule.$named.path") || return 1
  path=${path%/}
  case "$path" in (''|-*|/*|*\\*) return 1 ;; esac
  case "/$path/" in (*//*|*/./*|*/../*) return 1 ;; esac
  echo "$path"
}
`

// macBoxScript is what a gate box runs, from the cohere-dev that runs it rather than from the tree it tests, so no
// branch can change what tests it. Its arguments are the commit, its TypeScript pin, racePatterns' tokens
// comma-separated, each `./<directory>` or `./<directory>@<run>`, and the module's test patterns. It works only under
// macBoxScratch, in a bare repository and one tree that last across landings, so the tree's path stays one path. It
// waits for the box's mirror to hold the commit, refusing once it has waited 3 minutes, fetches the commit and the pin,
// checks them out, the pin where the commit's .gitmodules holds it (typeScriptPathReads), a checkout the last landing
// laid at another path moved there, and runs sharedBoxGate against the Mac's pinned toolchain and node. It reads the
// mirrors through macBoxMirrorReads, and removes the configuration file naming them safe before any test runs. On a
// gate box it keeps no Go cache (macBoxIntegrateCacheLine) and is no integrate job (integrateJobLine); the integrate
// job runs it on Shackler with its mirrors, its cache when one is kept, its own setting, its forecast's way for the
// test parts (macBoxBesideLine), and the tree it laid (macBoxLaidTreeLine), which the script tests where it lies once
// its `HEAD` is the commit and its TypeScript, where the commit's .gitmodules holds it, the pin, fetching and checking
// out nothing. The integrate job's build step runs it
// too, in its build mode (macBoxBuildOnlyLine), handed what the tests are.
const macBoxScript = `set -euo pipefail
commit="$1"; pin="$2"; races="$3"; shift 3
` + macBoxMirrorLine + `
` + macBoxIntegrateCacheLine + `
` + integrateJobLine + `
` + macBoxLaidTreeLine + `
` + macBoxTestWorkLine + `
` + macBoxBesideLine + `
` + macBoxBuildOnlyLine + `
` + macBoxWholeTreeLine + `
base=` + macBoxScratch + `
mkdir -p "$base"; cd "$base"
refuse() { echo "` + sharedBoxRefusedMarker + `$*"; exit 1; }
` + typeScriptPathReads + `if [ -n "$laidTree" ]; then
  # The tree the integrate job laid and stamped by content (macBoxLaidTreeLine), tested where it lies, never checked out
  # again: a checkout gives every file it writes the moment it wrote it, and go test's cache keys on those times.
  laidAt=$(git -C "$laidTree" rev-parse HEAD) || refuse "the laid tree $laidTree has no commit checked out"
  [ "$laidAt" = "$commit" ] || refuse "the laid tree $laidTree holds $laidAt, not $commit"
  if [ -n "$pin" ]; then
    typeScript=$(typeScriptPath "$laidTree" "$commit") ||
      refuse "$commit's .gitmodules names no one TypeScript submodule"
    pinnedAt=$(git -C "$laidTree/$typeScript" rev-parse HEAD) ||
      refuse "the laid tree's TypeScript at $laidTree/$typeScript has no commit checked out"
    [ "$pinnedAt" = "$pin" ] || refuse "the laid tree's TypeScript holds $pinnedAt, not $pin"
  fi
  testTree="$laidTree"
else
` + macBoxMirrorReads + `held cohere.git "$commit" || refuse "` + macBoxMirrorLacks + `$commit"
[ -d cohere.git ] || git init -q --bare cohere.git
GIT_CONFIG_GLOBAL="$safe" git -C cohere.git fetch -q "$mirrors/cohere.git" "$commit"
[ -e tree/.git ] || git -C cohere.git worktree add -q --detach "$base/tree" "$commit"
# Where the last landing laid the compiler, read before the checkout moves the tree off its commit.
laidAt=$(typeScriptPath tree HEAD 2>/dev/null) || laidAt=""
git -C tree checkout -q --detach --force "$commit"
if [ -n "$pin" ]; then
  typeScript=$(typeScriptPath tree "$commit") || refuse "$commit's .gitmodules names no one TypeScript submodule"
  # One -f, so the clean passes over every checkout of its own, the compiler's at the path it left among them.
  git -C tree clean -q -f -d -x -e "/$typeScript"
  held TypeScript.git "$pin" || refuse "this box's TypeScript mirror doesn't hold $pin"
  [ -d TypeScript.git ] || git init -q --bare TypeScript.git
  GIT_CONFIG_GLOBAL="$safe" git -C TypeScript.git fetch -q "$mirrors/TypeScript.git" "$pin"
  # A compiler the last landing laid at another path moves to this commit's, or goes when this one is laid, so no
  # walk of the tree reads a compiler where the commit holds none.
  if [ -n "$laidAt" ] && [ "$laidAt" != "$typeScript" ] && [ -e "tree/$laidAt/.git" ]; then
    if [ -e "tree/$typeScript/.git" ]; then
      git -C TypeScript.git worktree remove --force "$base/tree/$laidAt"
    else
      rmdir "tree/$typeScript" 2>/dev/null || true
      mkdir -p "$(dirname "tree/$typeScript")"
      git -C TypeScript.git worktree move "$base/tree/$laidAt" "$base/tree/$typeScript"
    fi
  fi
  if [ ! -e "tree/$typeScript/.git" ]; then
    rmdir "tree/$typeScript" 2>/dev/null || true
    git -C TypeScript.git worktree add -q --detach "$base/tree/$typeScript" "$pin"
  fi
  git -C "tree/$typeScript" checkout -q --detach --force "$pin"
else
  git -C tree clean -q -f -d -x
fi
rm -f "$safe"; trap - EXIT
testTree="$base/tree"
fi
# The tests' temporary directory, made anew under the account's TMPDIR, or one path every integrate job, and never
# under a fixed /tmp, which an integrate job in Shackler's sandbox may not write (J-7dhfcty).
` + macBoxTemporaryBlock + `trap 'chmod -R u+w "$gatetemp" 2>/dev/null; rm -rf "$gatetemp"' EXIT
export TMPDIR="$gatetemp"
cd "$testTree"
goroot="` + macBoxGoroot + `"; digest="` + macBoxToolchainDigest + `"
node="` + macBoxNode + `"; nodeDigest="` + macBoxNodeDigest + `"
` + sharedBoxGate
