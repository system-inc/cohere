//go:build unix

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/command/steward/internal/typescript_timing_project"
	"github.com/system-inc/cohere/internal/testing/executable_testing"
	"github.com/system-inc/cohere/internal/testing/needs"
)

// performanceScriptFixture is performanceScript run with bash against mirrors and a toolchain of its own, under a home
// of its own: cohere's repository at commit, the one landed, and at reference, an older one, each holding TypeScript at
// pin, and stand-ins for go and for the cohere it builds, which record what they were asked.
type performanceScriptFixture struct {
	test                        *testing.T
	directory                   string
	environment                 []string
	commit, reference, pin, tag string
	// settles holds a line for each wait for the warm row's store, how many runs came before it.
	builds, modules, runs, settles string
	binaryScript, script           string
	home, scratch                  string
}

// standInMemory is what standInCohere's types record says of its memory: a limit of 16 GB, half of the 32 GB free.
const standInMemory = `"memory":{"limitBytes":17179869184,"source":"Available","availableBytes":34359738368}`

// standInCohere is the cohere the fixture's go builds, but for the record of its runs, one line each, which the
// fixture's own path is put into: whether it found a project store, the folder it keeps one in, its directory, its
// system store, whether it ran as a Go child, and its arguments. It walks 2 files at the root and finds 1 thing in 1
// file at the reference, exiting 1 there as the real one does, its lint and summary records saying so and its types
// record what memory it had (standInMemory), its limit raised to 24 GB at the reference, and unless it is told
// --no-cache leaves a project store. With PERFORMANCE_COHERE_WORKS set it counts for a tenth of a second or so first,
// so its CPU time reads. With PERFORMANCE_COHERE_UNLINTED set it prints no lint record, with
// PERFORMANCE_COHERE_UNSUMMARIZED no summary, and with PERFORMANCE_COHERE_TYPES_BAILED it ends as a run whose types
// bail does, saying so only in its records: its lint phase not reached, one finding, exit 1 and nothing on stderr
// (J-2gcpc6k).
//
// Asked for --json, as a run of the TypeScript project is, it prints one finding, one file a formatter would change and
// a summary: 3 files, those it judged, every one with no store, none over a store that saw the same hub and 1 over one
// that didn't, and the memory it had, its limit raised to 24 GB for the hub's type edit. With PERFORMANCE_TYPESCRIPT
// set to TypeErrors that edit leaves 2 type errors. The record of such a run ends with the hub it found: written,
// comment or member.
//
// It reads its whole input first, as a program may, so a run handed the script's own input takes the rest of the
// script.
const standInCohere = `#!/bin/sh
cat > /dev/null
directory="${COHERE_CACHE_DIRECTORY:-$PWD/.cache/cohere}"
store=none; [ ! -e "$directory/store" ] || store=kept
file=source/foundation/Foundation.ts; hub=''
[ ! -e "$file" ] || { hub=' hub=written'; ! grep -q '^// An edit$' "$file" || hub=' hub=comment'
  ! grep -q '^    readonly note?: string;$' "$file" || hub=' hub=member'; }
echo "store=$store directory=$directory $PWD $COHERE_SYSTEM_CACHE $COHERE_GO_CHILD $*$hub" >> 'RUNS'
case " $* " in *' --json '*)
  judged=3; raised=''; errors=0
  case " $* " in *' --no-cache '*) ;; *)
    [ "$store" = none ] || { judged=1; [ "$(cat "$directory/store")" != "$hub" ] || judged=0; }
    mkdir -p "$directory"; echo "$hub" > "$directory/store" ;;
  esac
  [ "$hub" != ' hub=member' ] || { raised=',"raisedToBytes":25769803776'
    [ "$PERFORMANCE_TYPESCRIPT" != TypeErrors ] || errors=2; }
  echo '{"kind":"finding","file":"/a.ts","line":1,"rule":"no-param-reassign","message":"planted"}'
  echo '{"kind":"finding","file":"/b.ts","line":1,"rule":"fix","message":"--fix would rewrite this file: format"}'
  echo '{"kind":"summary","phases":[{"name":"fix","outcome":"checked"}],"typeErrors":'"$errors"',"findings":1,` +
	`"wouldChange":1,"filesInScope":3,"checked":'"$judged"',"memory":{"limitBytes":17179869184,` +
	`"availableBytes":34359738368'"$raised"'}}'
  exit 1 ;;
esac
root=''; timeline=''; cached=1
while [ "$#" -gt 0 ]; do
  case "$1" in --root) root="$2"; shift ;; --timeline) timeline=1 ;; --no-cache) cached='' ;; esac; shift
done
[ -z "$cached" ] || { mkdir -p "$directory"; echo kept > "$directory/store"; }
[ -z "$PERFORMANCE_COHERE_WORKS" ] || {
  counted=0; while [ "$counted" -lt 60000 ]; do counted=$((counted + 1)); done; }
[ -z "$timeline" ] || echo '{"kind":"timeline","stamps":[{"label":"host.listing.end","wallMicroseconds":1500,` +
	`"userMicroseconds":0,"systemMicroseconds":0},{"label":"run.end","wallMicroseconds":4000,"userMicroseconds":0,` +
	`"systemMicroseconds":0}]}'
[ -z "$PERFORMANCE_COHERE_UNLINTED" ] || {
  echo 'the lint phase never ran' >&2; echo '{"kind":"summary","findings":0,"complete":false,"exitCode":0}'; exit 0; }
[ -z "$PERFORMANCE_COHERE_TYPES_BAILED" ] || {
  echo '{"kind":"finding","source":"compiler","file":"'"$root"'/a.go","line":71,"column":58,` +
	`"message":"not enough arguments in call to CompiledModules\n\thave (string)"}'
  echo '{"kind":"phase","name":"lint","outcome":"notReached","elapsedMilliseconds":0,` +
	`"detail":"types bailed: 1 type errors"}'
  echo '{"kind":"summary","findings":1,"complete":false,"exitCode":1}'; exit 1; }
[ -z "$PERFORMANCE_COHERE_UNSUMMARIZED" ] || {
  echo 'cohere was killed' >&2
  echo '{"kind":"lint","findings":0,"rulesRun":237,"filesWalked":2,"nodesVisited":80}'; exit 0; }
echo '{"kind":"types","diagnostics":0,"files":2,` + standInMemory + `}'
case "$root" in */` + performanceReferenceTree + `)
  echo '{"kind":"finding"}'; echo '{"kind":"lint","findings":1,"rulesRun":237,"filesWalked":1,"nodesVisited":40,` +
	`"memoryLimitRaisedTo":25769803776}'
  echo '{"kind":"summary","findings":1,"complete":true,"exitCode":1}'; exit 1 ;;
esac
echo '{"kind":"lint","findings":0,"rulesRun":237,"filesWalked":2,"nodesVisited":80}'
echo '{"kind":"summary","findings":0,"complete":true,"exitCode":0}'
`

// standInGo is the fixture's toolchain's go: it answers what the script asks, records each go mod with the tree it ran
// in, its module cache, its proxy and its checksum database, records each build, and builds `BINARY`, standInCohere.
// Asked to run the TypeScript project's program, it writes a project of a hub alone and says its digest, with
// PERFORMANCE_TYPESCRIPT set, and otherwise has no answer, so a test of the Go rows runs them without it. That program
// too reads its whole input first.
const standInGo = `#!/bin/sh
case "$1" in
mod)
  echo "$2 ${PWD##*/} GOMODCACHE=${GOMODCACHE:-} GOPROXY=${GOPROXY:-} GOSUMDB=${GOSUMDB:-}" >> 'MODULES'; exit 0 ;;
env)
  case "$2" in GOOS) echo darwin ;; GOARCH) echo arm64 ;; GOVERSION) echo go1.27.1 ;; esac; exit 0 ;;
build)
  echo "GOCACHE=$GOCACHE CGO_ENABLED=$CGO_ENABLED $*" >> 'BUILDS'
  while [ "$#" -gt 0 ]; do [ "$1" != -o ] || output="$2"; shift; done
  cp 'BINARY' "$output"; chmod +x "$output"; exit 0 ;;
run)
  cat > /dev/null
  [ -z "$PERFORMANCE_TYPESCRIPT" ] || {
    for project; do :; done
    mkdir -p "$project/source/foundation"
    printf 'export interface SuccessInterface<Value> {\n    readonly value: Value;\n}\n' \
      > "$project/source/foundation/Foundation.ts"
    echo "digest DIGEST"; echo "files 1"; exit 0; } ;;
esac
echo "the stand-in go has no answer for: $*" >&2; exit 2
`

// newPerformanceScriptFixture makes the fixture, its repositories, its toolchain and its script.
func newPerformanceScriptFixture(test *testing.T) *performanceScriptFixture {
	test.Helper()
	needs.Platform(test, "darwin", "the script reads a Mac's sysctl and /usr/bin/time -l, and Shackler is one")
	needs.Tool(test, "bash", "the script is a bash script")
	directory := test.TempDir()
	fixture := &performanceScriptFixture{
		test:         test,
		directory:    directory,
		tag:          measuredReference(test).Tag,
		builds:       filepath.Join(directory, "builds"),
		modules:      filepath.Join(directory, "modules"),
		runs:         filepath.Join(directory, "runs"),
		settles:      filepath.Join(directory, "settles"),
		binaryScript: strings.Replace(standInCohere, "RUNS", filepath.Join(directory, "runs"), 1),
		home:         filepath.Join(directory, "home"),
		scratch:      filepath.Join(directory, "home", "scratch", "system_cohere_tools", "performance"),
	}
	// The test's own process may run under a runner's Go cache program, which the script reads, so it starts from none
	// and the row that is the runner's names a stand-in.
	fixture.environment = append(slices.DeleteFunc(withoutModuleCache(os.Environ()), func(entry string) bool {
		return strings.HasPrefix(entry, "GOCACHEPROG=")
	}), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com", "GIT_COMMITTER_NAME=test",
		"GIT_COMMITTER_EMAIL=test@example.com")
	// TypeScript, its one commit the pin, and cohere, whose commits record it as a gitlink.
	typeScript := filepath.Join(directory, "TypeScript")
	writeFixtureFile(test, filepath.Join(typeScript, "README.md"), "TypeScript\n")
	fixture.git(typeScript, "init", "-q", "-b", "main")
	fixture.git(typeScript, "add", ".")
	fixture.git(typeScript, "commit", "-q", "-m", "TypeScript")
	fixture.pin = fixture.git(typeScript, "rev-parse", "HEAD")
	source := filepath.Join(directory, "cohere")
	writeFixtureFile(test, filepath.Join(source, "command", "cohere", "main.go"), "package main\n")
	fixture.git(source, "init", "-q", "-b", "main")
	fixture.git(source, "add", ".")
	fixture.git(source, "update-index", "--add", "--cacheinfo", "160000,"+fixture.pin+",TypeScript")
	fixture.git(source, "commit", "-q", "-m", "the older cohere")
	fixture.reference = fixture.git(source, "rev-parse", "HEAD")
	writeFixtureFile(test, filepath.Join(source, "command", "cohere", "landed.go"), "package main\n")
	fixture.git(source, "add", "command")
	fixture.git(source, "commit", "-q", "-m", "the cohere being landed")
	fixture.commit = fixture.git(source, "rev-parse", "HEAD")
	mirrors := filepath.Join(directory, "mirrors")
	for name, from := range map[string]string{"cohere.git": source, "TypeScript.git": typeScript} {
		fixture.git(directory, "init", "-q", "--bare", filepath.Join(mirrors, name))
		fixture.git(from, "push", "-q", filepath.Join(mirrors, name), "HEAD:refs/heads/main")
	}
	binary := filepath.Join(directory, "stand-in-cohere")
	writeFixtureFile(test, binary, fixture.binaryScript)
	goroot := filepath.Join(directory, "go")
	if makeError := os.MkdirAll(filepath.Join(goroot, "bin"), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	goScript := strings.NewReplacer("MODULES", fixture.modules, "BUILDS", fixture.builds, "BINARY", binary, "DIGEST",
		typescript_timing_project.PinnedDigest).Replace(standInGo)
	if writeError := executable_testing.WriteFile(filepath.Join(goroot, "bin", "go"), []byte(goScript),
		0o755); writeError != nil {
		test.Fatal(writeError)
	}
	// The script names the reference by the tag Measure.jsonc names, and copies it at the test's own older commit.
	script := strings.Replace(performanceScript(fixture.tag), macBoxMirrorLine, "mirrors="+mirrors+
		"; tries=2; pause=0", 1)
	script = strings.Replace(script, `goroot="`+macBoxGoroot+`"; digest="`+macBoxToolchainDigest+`"`,
		`goroot="`+goroot+`"; digest="`+toolchainDigestOf(test, goroot)+`"`, 1)
	// Her CPU as a stand-in says it, never the machine running the test: an idle share of 90, a sample every tenth of
	// a second, so the samples are read whatever this box is doing.
	script = strings.Replace(script, performanceCpuSampleLine, `cpuSample() { sleep 0.1; echo "3 7 90 1.0 1.0 1.0"; }`,
		1)
	// Her store settles at once, saying how many runs came before it.
	script = strings.Replace(script, performanceStoreSettleLine, `settleStore() { grep -c . '`+fixture.runs+`' >> '`+
		fixture.settles+`'; }`, 1)
	if strings.Count(script, mirrors) != 1 ||
		!strings.Contains(script, fixture.settles) ||
		strings.Count(script, goroot) != 1 ||
		strings.Contains(script, "iostat -n") {
		test.Fatal("the script's mirror line, toolchain, cpu sample or store's wait was not found to replace")
	}
	fixture.script = script
	return fixture
}

// git runs git in where, as the fixture's own identity, and returns what it printed.
func (fixture *performanceScriptFixture) git(where string, arguments ...string) string {
	fixture.test.Helper()
	command := exec.Command("git", arguments...)
	command.Dir, command.Env = where, fixture.environment
	output, gitError := command.CombinedOutput()
	if gitError != nil {
		fixture.test.Fatalf("git %v in %s: %v\n%s", arguments, where, gitError, output)
	}
	return strings.TrimSpace(string(output))
}

// arguments are what the script is handed: the landed commit and the reference, main's binary's sha256 left out.
func (fixture *performanceScriptFixture) arguments() []string {
	return []string{fixture.commit, fixture.reference, "2", "3", "2", fmt.Sprint(performanceWarmRounds), "TypeScript",
		"TypeScript"}
}

// readScript runs text, the script as the fixture wrote it or as the integrate job sets it, once, with extra in its
// environment, and reads what it said.
func (fixture *performanceScriptFixture) readScript(text string, extra ...string) ([]byte, performanceMeasurement,
	string) {
	fixture.test.Helper()
	bash := exec.Command("bash", append([]string{"-s", "--"}, fixture.arguments()...)...)
	bash.Dir, bash.Stdin = fixture.test.TempDir(), strings.NewReader(text)
	// One sample of her CPU, never a wait for it to settle: the stand-in's sample is quiet, and a sampler that gives no
	// report would otherwise wait to the bound.
	bash.Env = slices.Concat(fixture.environment, []string{"HOME=" + fixture.home, "settleMost=0"}, extra)
	output, bashError := bash.CombinedOutput()
	measurement, problem := readPerformance(performanceBox, output, fixture.commit, fixture.tag, bashError)
	return output, measurement, problem
}

// read runs the script as the fixture wrote it (readScript).
func (fixture *performanceScriptFixture) read(extra ...string) ([]byte, performanceMeasurement, string) {
	fixture.test.Helper()
	return fixture.readScript(fixture.script, extra...)
}
