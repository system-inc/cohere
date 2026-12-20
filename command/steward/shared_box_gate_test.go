//go:build unix

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/executable_testing"
	"github.com/system-inc/cohere/internal/testing/needs"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
)

// plantedGo stands in for a shared box's go: it answers go env, its root and its cache as the gate set them, so a build
// of the whole tree readers finds it and says its cache, and records every go mod download, go mod verify and go test
// it is asked for in GATE_LOG, with the Go settings it ran under (a go mod's its module cache and proxy) and whether
// its Go cache was empty, so a test can read what the gate asked of it. GATE_VERIFY_FAILS makes go mod verify fail as
// a tampered module cache would, GATE_DOWNLOAD_FAILS makes go mod download fail as a box cut off from the module proxy
// would, and GATE_RACE_FAILS makes the -race run of the package it names fail as one that found a race would.
const plantedGo = `#!/bin/sh
case "$1" in
env)
  [ "$2" = GOOS ] && echo linux; [ "$2" = GOARCH ] && echo amd64
  [ "$2" = GOROOT ] && echo "$GOROOT"; [ "$2" = GOCACHE ] && echo "$GOCACHE"; exit 0 ;;
mod)
  echo "$2 | modcache ${GOMODCACHE:-} | proxy ${GOPROXY:-} | sum database ${GOSUMDB:-}" >> "$GATE_LOG"
  if [ "$2" = download ] && [ -n "$GATE_DOWNLOAD_FAILS" ]; then
    echo "example.com/module@v1.0.0: no route to the proxy"; exit 1; fi
  if [ "$2" = verify ] && [ -n "$GATE_VERIFY_FAILS" ]; then echo "example.com/module v1.0.0: dir has been modified"
    exit 1; fi
  [ "$2" = verify ] && echo "all modules verified"; exit 0 ;;
test)
  empty=no; [ -z "$(ls -A "$GOCACHE")" ] && empty=yes
  echo "test $* | cache $GOCACHE empty $empty | cache program ${GOCACHEPROG:-none} | toolchain $GOTOOLCHAIN | tests cache ${COHERE_TESTS_GO_CACHE:-none} | goenv $GOENV | goflags $GOFLAGS | path $PATH" >> "$GATE_LOG"
  if [ -n "$GATE_RACE_FAILS" ]; then case " $* " in *" -race"*" $GATE_RACE_FAILS "*)
    echo '{"Action":"fail","Package":"example.com/module"}'; exit 1 ;; esac; fi
  echo '{"Action":"pass","Package":"example.com/module"}' ;;
esac
`

// toolchainDigest is sharedBoxGate's digest of a toolchain tree, computed here: every regular file by its path from
// the root, "./" first, in byte order, each as sha256sum prints it, and that list's sha256.
func toolchainDigest(test *testing.T, root string) string {
	test.Helper()
	sums := map[string]string{}
	walkError := filepath.WalkDir(root, func(path string, entry fs.DirEntry, pathError error) error {
		if pathError != nil || !entry.Type().IsRegular() {
			return pathError
		}
		contents, readError := os.ReadFile(path)
		if readError != nil {
			return readError
		}
		relative, relativeError := filepath.Rel(root, path)
		if relativeError != nil {
			return relativeError
		}
		sum := sha256.Sum256(contents)
		sums["./"+filepath.ToSlash(relative)] = hex.EncodeToString(sum[:])
		return nil
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
	paths := make([]string, 0, len(sums))
	for path := range sums {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	listing := strings.Builder{}
	for _, path := range paths {
		listing.WriteString(sums[path] + "  " + path + "\n")
	}
	sum := sha256.Sum256([]byte(listing.String()))
	return hex.EncodeToString(sum[:])
}

// withoutModuleCache is environment without `GOMODCACHE`, so a script run in a test's environment reads no module set
// installed for it unless the test installs one, whatever the machine running the test names.
func withoutModuleCache(environment []string) []string {
	return slices.DeleteFunc(environment, func(variable string) bool {
		return strings.HasPrefix(variable, "GOMODCACHE=")
	})
}

// A shared box's gate trusts nothing the box kept (#adbkt5t). Its toolchain must digest to the pinned one before any
// of it runs, its module cache must pass go mod verify before any test, and every test runs with -count=1 on a Go
// cache made empty for the job, with the account's Go settings left unread, an account's `GOMODCACHE` among them, so go
// mod download and go mod verify read Go's default cache with the proxy as Go sets it, and the cache is gone after.
// Shown by running the gate's own script with bash against a planted toolchain whose go records what it is asked. The
// integrate job's module set, the one `GOMODCACHE` it reads, is TestTheIntegrateJobsCacheIsKeptAndDropsCountOne's.
func TestASharedBoxGateTrustsNothingTheBoxKept(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate is a bash script")
	needs.Tool(test, "sha256sum", "the gate digests the toolchain with it, as the boxes do")
	for _, row := range []struct {
		name string
		// plant changes the toolchain after its digest is pinned, or the environment the gate runs in.
		plant func(test *testing.T, goroot string, environment []string) []string
		// refusal is what the gate must say when it refuses, empty when it runs the tests.
		refusal string
		// node is the box's node: "pinned" by the digest the gate is handed, "absent", or "swapped" after its pin.
		node string
		// raceFails is whether the gate fails for its -race runs alone, every one of them asked first.
		raceFails bool
		// accountModules is whether the account names a module cache in `GOMODCACHE`, which outside the integrate job
		// is never read.
		accountModules bool
	}{
		{name: "a toolchain as pinned runs the tests", node: "pinned"},
		{
			name:           "an account's module cache is never read outside the integrate job",
			node:           "pinned",
			accountModules: true,
		},
		{
			name: "the plain tokens' -race run failing fails the gate, after the token with a run has run",
			node: "pinned",
			plant: func(test *testing.T, goroot string, environment []string) []string {
				return append(environment, "GATE_RACE_FAILS=./internal/edit")
			},
			raceFails: true,
		},
		{
			name: "the -race run of the token with a run failing fails the gate",
			node: "pinned",
			plant: func(test *testing.T, goroot string, environment []string) []string {
				return append(environment, "GATE_RACE_FAILS=./internal/go_language")
			},
			raceFails: true,
		},
		{
			name:    "a box without node is refused before any test, never run on a shorter path",
			node:    "absent",
			refusal: "no node is at",
		},
		{
			name:    "a node changed after its pin is refused before any test",
			node:    "swapped",
			refusal: "the node at",
		},
		{
			name: "a toolchain changed after its pin is refused before it runs",
			plant: func(test *testing.T, goroot string, environment []string) []string {
				writeFixtureFile(test, filepath.Join(goroot, "src", "fmt", "print.go"), "package fmt // swapped\n")
				return environment
			},
			refusal: "digests to",
		},
		{
			name: "a toolchain holding a link is refused",
			plant: func(test *testing.T, goroot string, environment []string) []string {
				if linkError := os.Symlink(
					"print.go",
					filepath.Join(goroot, "src", "fmt", "linked.go"),
				); linkError != nil {
					test.Fatal(linkError)
				}
				return environment
			},
			refusal: "holds a link",
		},
		{
			// More links than a pipe holds the names of, so a check that reads the first through a pipe leaves the
			// lister writing to a closed one, which under pipefail ends the script before the refusal is said
			// (#zhkwys7).
			name: "a toolchain holding many links is refused by name",
			plant: func(test *testing.T, goroot string, environment []string) []string {
				links := filepath.Join(goroot, "src", "links")
				if makeError := os.MkdirAll(links, 0o755); makeError != nil {
					test.Fatal(makeError)
				}
				for index := range 4000 {
					name := fmt.Sprintf("a-link-whose-name-is-long-enough-to-fill-a-pipe-%04d.go", index)
					if linkError := os.Symlink("../fmt/print.go", filepath.Join(links, name)); linkError != nil {
						test.Fatal(linkError)
					}
				}
				return environment
			},
			refusal: "holds a link",
		},
		{
			name: "a module cache that fails go mod verify is refused before any test",
			plant: func(test *testing.T, goroot string, environment []string) []string {
				return append(environment, "GATE_VERIFY_FAILS=1")
			},
			refusal: "go mod verify failed: example.com/module v1.0.0: dir has been modified",
		},
		{
			name: "a module the box can't fetch is refused before any test",
			plant: func(test *testing.T, goroot string, environment []string) []string {
				return append(environment, "GATE_DOWNLOAD_FAILS=1")
			},
			refusal: "go mod download failed: example.com/module@v1.0.0: no route to the proxy",
		},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			goroot := filepath.Join(test.TempDir(), "go")
			writeFixtureFile(test, filepath.Join(goroot, "src", "fmt", "print.go"), "package fmt\n")
			if writeError := os.MkdirAll(filepath.Join(goroot, "bin"), 0o755); writeError != nil {
				test.Fatal(writeError)
			}
			if writeError := executable_testing.WriteFile(filepath.Join(goroot, "bin", "go"), []byte(plantedGo),
				0o755); writeError != nil {
				test.Fatal(writeError)
			}
			digest := toolchainDigest(test, goroot)

			tree := test.TempDir()
			writeFixtureFile(test, filepath.Join(tree, "go.mod"), "module example.com/module\n\ngo 1.27\n")
			for _, arguments := range [][]string{
				{"init", "-q"},
				{"add", "."},
				{"-c", "user.name=test", "-c", "user.email=test@example.com", "commit", "-q", "-m", "a module"},
			} {
				git := exec.Command("git", arguments...)
				git.Dir = tree
				if output, gitError := git.CombinedOutput(); gitError != nil {
					test.Fatalf("git %v: %v\n%s", arguments, gitError, output)
				}
			}
			// A file the token's run names as a glob, which an unquoted run would expand to in the tree.
			writeFixtureFile(test, filepath.Join(tree, "AtOnce|SideBy.planted"), "")
			log := filepath.Join(test.TempDir(), "asked")
			temporary := test.TempDir()
			// The account's own Go settings, which the gate must not read: a cache, flags, a toolchain switch and a
			// proxy.
			environment := append(own_go_cache.Environment(withoutModuleCache(os.Environ()), test.TempDir()),
				"GATE_LOG="+log, "TMPDIR="+temporary, "GOFLAGS=-count=5", "GOTOOLCHAIN=auto",
				"GOENV="+filepath.Join(test.TempDir(), "env"), "GOPROXY=https://proxy.example.com")
			if row.accountModules {
				environment = append(environment, "GOMODCACHE="+filepath.Join(test.TempDir(), "account modules"))
			}
			if row.plant != nil {
				environment = row.plant(test, goroot, environment)
			}
			// The box's node, pinned by its digest unless the row has it absent or swapped after the pin.
			node := filepath.Join(test.TempDir(), "node")
			nodeDigest := strings.Repeat("0", 64)
			if row.node != "absent" {
				writeFixtureFile(test, filepath.Join(node, "bin", "node"), "a pinned node\n")
				sum := sha256.Sum256([]byte("a pinned node\n"))
				nodeDigest = hex.EncodeToString(sum[:])
			}
			if row.node == "swapped" {
				writeFixtureFile(test, filepath.Join(node, "bin", "node"), "a swapped node\n")
			}
			script := "set -euo pipefail\n" +
				`goroot="$1"; digest="$2"; node="$3"; nodeDigest="$4"; races="$5"; shift 5` +
				"\n" +
				sharedBoxGate
			// A plain token and one with a run, which reaches go test whole: its `.*` is never globbed to the file
			// planted above.
			gate := exec.Command("bash", "-c", script, "gate", goroot, digest, node, nodeDigest,
				"./internal/edit,./internal/go_language@AtOnce|SideBy.*", "./...")
			gate.Dir, gate.Env = tree, withTestsKept(environment)
			output, gateError := gate.CombinedOutput()
			// Ignored: a gate that refused before any go ran asked nothing, and its log was never written.
			asked, _ := os.ReadFile(log)

			if row.refusal != "" {
				if gateError == nil || !strings.Contains(string(output), sharedBoxRefusedMarker+"") ||
					!strings.Contains(string(output), row.refusal) {
					test.Fatalf("the gate did not refuse, saying %q (%v):\n%s", row.refusal, gateError, output)
				}
				if strings.Contains(string(asked), "test ") {
					test.Errorf("the gate refused, but ran tests first:\n%s", asked)
				}
				return
			}
			if (gateError != nil) != row.raceFails {
				test.Fatalf("the gate failed: %v, want it failed %t\n%s", gateError, row.raceFails, output)
			}
			lines := strings.Split(strings.TrimSpace(string(asked)), "\n")
			// go mod reads Go's default cache with the proxy Go sets, the account's never read.
			modules, said := " | modcache  | proxy  | sum database ", boxModulesMarker+
				"Go's default cache, from the proxy\n"
			if len(lines) != 5 || lines[0] != "download"+modules || lines[1] != "verify"+modules {
				test.Fatalf("the gate asked for %q, want go mod download and go mod verify with %q, then the "+
					"module's tests and the -race run's two go tests", lines, modules)
			}
			if !strings.Contains(string(output), said) {
				test.Errorf("the gate didn't say %q:\n%s", said, output)
			}
			// Past the download, the log reads as the checks below index it: verify, the tests, the -race runs.
			lines = lines[1:]
			for _, line := range lines[1:] {
				for _, want := range []string{"-count=1", "-timeout " + sharedBoxTestTimeout,
					"empty yes", "toolchain local", "goenv off",
					"goflags -buildvcs=false -trimpath", "cache " + temporary} {
					if !strings.Contains(line, want) {
						test.Errorf("a go test the gate asked for lacks %q: %s", want, line)
					}
				}
			}
			// The log opens each go test's line with `test`, then its arguments whole, their own `test` first. The
			// module's run and the -race runs run beside each other (#df7s7ej), so each is found by what it asked,
			// once, in whatever order they reached the log.
			once := func(prefix string, what string) string {
				test.Helper()
				found := []string{}
				for _, line := range lines[1:] {
					if strings.HasPrefix(line, prefix) {
						found = append(found, line)
					}
				}
				if len(found) != 1 {
					test.Errorf("%s was asked %d times, want once: %q", what, len(found), lines[1:])
					return ""
				}
				return found[0]
			}
			tests := once("test test -count=1 -timeout "+sharedBoxTestTimeout+" -json ./... |", "the module's run")
			once("test test -count=1 -timeout "+sharedBoxTestTimeout+" -json -race ./internal/edit |",
				"the -race run of the plain tokens")
			// A token with a run is a go test of its own, its run whole, through the same flags.
			once("test test -count=1 -timeout "+sharedBoxTestTimeout+" -json -race -run AtOnce|SideBy.* "+
				"./internal/go_language |", "the -race run of the token with a run")
			if !strings.Contains(string(output), boxRaceMarker+"\n") {
				test.Errorf("the gate printed no %q before its -race run:\n%s", boxRaceMarker, output)
			}
			// The pinned node is on the tests' path, before the system's own. The path is the line's last field, so
			// it is read whole, the system's sbin directories included.
			if !strings.HasSuffix(tests, "path "+goroot+"/bin:"+node+"/bin:/usr/bin:/bin:/usr/sbin:/sbin") {
				test.Errorf("the tests ran on a path without the pinned node: %s", tests)
			}
			left, readError := os.ReadDir(temporary)
			if readError != nil {
				test.Fatal(readError)
			}
			if len(left) != 0 {
				test.Errorf("the gate left its Go cache behind: %v", left)
			}
		})
	}
}

// A shared box's gate handed a path that holds nothing but the toolchain's own directory, as an integrate job's sandbox
// hands it one without /sbin, still digests the toolchain and runs the tests: the system's directories go last on the
// path before the first check (sharedBoxSystemPathAfter), so sha256sum, find and sort are found, and set -e never ends
// the script before it says a word (#5wj23dd).
func TestASharedBoxGateDigestsOnAPathWithoutTheSystemsDirectories(test *testing.T) {
	test.Parallel()
	bash := needs.Tool(test, "bash", "the gate is a bash script")
	needs.Tool(test, "sha256sum", "the gate digests the toolchain with it, as the boxes do")
	goroot := filepath.Join(test.TempDir(), "go")
	writeFixtureFile(test, filepath.Join(goroot, "src", "fmt", "print.go"), "package fmt\n")
	if makeError := os.MkdirAll(filepath.Join(goroot, "bin"), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	if writeError := executable_testing.WriteFile(filepath.Join(goroot, "bin", "go"), []byte(plantedGo),
		0o755); writeError != nil {
		test.Fatal(writeError)
	}
	tree := test.TempDir()
	writeFixtureFile(test, filepath.Join(tree, "go.mod"), "module example.com/module\n\ngo 1.27\n")
	log := filepath.Join(test.TempDir(), "asked")
	script := "set -euo pipefail\n" + `goroot="$1"; digest="$2"; node="$3"; nodeDigest="$4"; races="$5"; shift 5` +
		"\n" + sharedBoxGate
	installedNode, installedNodeDigest := standInNode(test)
	gate := exec.Command(
		bash,
		"-c",
		script,
		"gate",
		goroot,
		toolchainDigest(test, goroot),
		installedNode,
		installedNodeDigest,
		"",
		"./...",
	)
	gate.Dir = tree
	gate.Env = withTestsKept(append(withoutModuleCache(os.Environ()), "PATH="+filepath.Join(goroot, "bin"),
		"GATE_LOG="+log, "TMPDIR="+test.TempDir()))
	output, gateError := gate.CombinedOutput()
	if gateError != nil || !strings.Contains(string(output), boxStepMarker+"toolchain ") {
		test.Fatalf("on a path of the toolchain alone the gate didn't digest it (%v):\n%s", gateError, output)
	}
	if asked := string(readMaybeMissing(test, log)); !strings.Contains(asked, "test test -count=1 ") {
		test.Errorf("on a path of the toolchain alone the gate ran no tests:\n%s", asked)
	}
}

// standInNode is a node the gate takes as the box's: a file at node/bin/node under a directory of the test's own, and
// the sha256 the gate checks it against before any test, since the gate refuses a box without node.
func standInNode(test *testing.T) (string, string) {
	test.Helper()
	node := filepath.Join(test.TempDir(), "node")
	contents := "a stand-in node\n"
	writeFixtureFile(test, filepath.Join(node, "bin", "node"), contents)
	sum := sha256.Sum256([]byte(contents))
	return node, hex.EncodeToString(sum[:])
}

// The integrate job's tests run on one path on every Mac, the constant Loom's proof row hands its go test too (loom
// source/JobKinds.json, integrate-proof's environment, ruled on #39ywbwp), since go keys a test that starts a child on
// the path it reads, and a proof's verdicts replay in an integration only when the two keys match. A change to the path
// here moves the row with it, in the same hour.
func TestTheIntegrateJobsTestsRunOnThePathAProofsRowNames(test *testing.T) {
	test.Parallel()
	const proofRowPath = "/Applications/Xcode.app/Contents/Developer/usr/bin:/opt/loom-tools/go1.27.5/bin:" +
		"/opt/loom-tools/node-v24.19.0/bin:/usr/bin:/bin:/usr/sbin:/sbin"
	// The git the integrate job runs on a Mac whose developer directory is Xcode's (realGit), as it is on every one of
	// our Macs.
	git := "/Applications/Xcode.app/Contents/Developer/usr/bin/git"
	if path := integrateJobTestsPath(git); path != proofRowPath {
		test.Errorf("the integrate job's tests run on %q, and a proof's row names %q", path, proofRowPath)
	}
}

// The gate's own Go cache in an integrate job whose runner names none is one folder for the whole job, under its
// temporary directory, which every run of the script in the job names alike (macBoxTemporaryBlock): the build of the
// whole tree readers and the tests are separate runs of sharedBoxGate, and the read proof vouches for the cache the
// build said (wholeTreeGoBlock), so on J-vgyzp0t, where each run made a folder of its own, every open the guard reader
// made in the tests' cache was refused as outside the tree. A gate box still makes one anew each run, since one
// temporary directory there may hold several gates at once. Shown by running the build and then the tests for real
// with bash against a planted toolchain, on one `TMPDIR`, reading the cache each said.
func TestAnIntegrateJobsBuildAndTestsNameOneGoCache(test *testing.T) {
	test.Parallel()
	goroot, digest := plantedGoRoot(test)
	for _, row := range []struct {
		name         string
		integrateJob bool
	}{
		{name: "an integrate job whose runner names no cache", integrateJob: true},
		{name: "a gate box"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			tree := test.TempDir()
			writeFixtureFile(test, filepath.Join(tree, "go.mod"), "module example.com/module\n\ngo 1.27\n")
			temporary := test.TempDir()
			integrateJob := ""
			if row.integrateJob {
				integrateJob = "1"
			}
			installedNode, installedNodeDigest := standInNode(test)
			// run is one run of the script on the job's one `TMPDIR`: a build of the whole tree readers into the
			// folder wholeTreeBuild names when it names one, which builds none here, and else the module's tests.
			// It returns what the run printed and what its go was asked.
			run := func(wholeTreeBuild string, packages ...string) (string, string) {
				test.Helper()
				log := filepath.Join(test.TempDir(), "asked")
				script := "set -euo pipefail\n" + `goroot="$1"; digest="$2"; node="$3"; nodeDigest="$4"; races="$5"; ` +
					`integrateJob="$6"; wholeTreeBuild="$7"; shift 7` + "\n" + sharedBoxGate
				gate := exec.Command("bash", append([]string{"-c", script, "gate", goroot, digest, installedNode,
					installedNodeDigest, "", integrateJob, wholeTreeBuild}, packages...)...)
				gate.Dir = tree
				// The test's own process may run under a runner's cache, so the run starts from a stray one of its own,
				// which no runner's variable names.
				gate.Env = withTestsKept(append(own_go_cache.Environment(withoutModuleCache(os.Environ()),
					test.TempDir()), "GATE_LOG="+log, "TMPDIR="+temporary))
				output, gateError := gate.CombinedOutput()
				if gateError != nil {
					test.Fatalf("the gate failed: %v\n%s", gateError, output)
				}
				return string(output), string(readMaybeMissing(test, log))
			}
			built, _ := run(test.TempDir())
			_, buildCache, found := strings.Cut(built, boxWholeTreeGoMarker+"cache ")
			buildCache, _, _ = strings.Cut(buildCache, "\n")
			if !found || buildCache == "" {
				test.Fatalf("the build of the whole tree readers said no Go cache:\n%s", built)
			}
			_, asked := run("", "./...")
			_, testsCache, found := strings.Cut(asked, "| cache ")
			testsCache, _, _ = strings.Cut(testsCache, " empty ")
			if !found || testsCache == "" {
				test.Fatalf("the tests' go test said no Go cache:\n%s", asked)
			}
			if row.integrateJob {
				if want := temporary + "/cohere-gate-gocache"; buildCache != want || testsCache != want {
					test.Errorf("the build named the Go cache %s and the tests %s, want both the job's one %s",
						buildCache, testsCache, want)
				}
			} else if buildCache == testsCache ||
				!strings.HasPrefix(buildCache, temporary+"/cohere-gate-gocache.") ||
				!strings.HasPrefix(testsCache, temporary+"/cohere-gate-gocache.") {
				test.Errorf("on a gate box the runs named the Go caches %s and %s, want a new one each run", buildCache,
					testsCache)
			}
			if entries := listMaybeMissing(test, temporary); len(entries) != 0 {
				test.Errorf("the runs left their Go cache behind: %v", entries)
			}
		})
	}
}

// plantedGoRoot is a toolchain whose go is plantedGo, written in a folder of the test's own, and its digest as the gate
// reads it, for a test that runs the gate script itself.
func plantedGoRoot(test *testing.T) (string, string) {
	test.Helper()
	needs.Tool(test, "bash", "the gate is a bash script")
	needs.Tool(test, "sha256sum", "the gate digests the toolchain with it, as the boxes do")
	goroot := filepath.Join(test.TempDir(), "go")
	writeFixtureFile(test, filepath.Join(goroot, "src", "fmt", "print.go"), "package fmt\n")
	if makeError := os.MkdirAll(filepath.Join(goroot, "bin"), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	if writeError := executable_testing.WriteFile(filepath.Join(goroot, "bin", "go"), []byte(plantedGo),
		0o755); writeError != nil {
		test.Fatal(writeError)
	}
	return goroot, toolchainDigest(test, goroot)
}

// An integrate job's Go cache, the one fixed folder its runs share, is refused before go runs where it isn't a folder
// of the job's own: with no temporary directory set, where it would land in a shared one, and where a link stands at
// its name, which could point at a cache another account filled.
func TestAnIntegrateJobRefusesAGoCacheItCannotOwn(test *testing.T) {
	test.Parallel()
	goroot, digest := plantedGoRoot(test)
	for _, row := range []struct {
		name      string
		temporary func(test *testing.T) string
		refused   string
	}{
		{name: "no temporary directory set", temporary: func(*testing.T) string { return "" },
			refused: "and none is set"},
		{name: "a link at the cache's name", temporary: func(test *testing.T) string {
			temporary := test.TempDir()
			if linkError := os.Symlink(
				test.TempDir(),
				filepath.Join(temporary, "cohere-gate-gocache"),
			); linkError != nil {
				test.Fatal(linkError)
			}
			return temporary
		}, refused: "is a link"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			tree := test.TempDir()
			writeFixtureFile(test, filepath.Join(tree, "go.mod"), "module example.com/module\n\ngo 1.27\n")
			installedNode, installedNodeDigest := standInNode(test)
			log := filepath.Join(test.TempDir(), "asked")
			script := "set -euo pipefail\n" + `goroot="$1"; digest="$2"; node="$3"; nodeDigest="$4"; races="$5"; ` +
				`integrateJob="$6"; wholeTreeBuild="$7"; shift 7` + "\n" + sharedBoxGate
			gate := exec.Command("bash", "-c", script, "gate", goroot, digest, installedNode, installedNodeDigest, "",
				"1", "", "./...")
			gate.Dir = tree
			gate.Env = withTestsKept(append(own_go_cache.Environment(withoutModuleCache(os.Environ()), test.TempDir()),
				"GATE_LOG="+log, "TMPDIR="+row.temporary(test)))
			output, gateError := gate.CombinedOutput()
			if gateError == nil || !strings.Contains(string(output), sharedBoxRefusedMarker) ||
				!strings.Contains(string(output), row.refused) {
				test.Errorf("the gate ended %v, want it refused saying %q:\n%s", gateError, row.refused, output)
			}
			if asked := readMaybeMissing(test, log); len(asked) != 0 {
				test.Errorf("go was asked %q before the refusal, want nothing run", asked)
			}
		})
	}
}
