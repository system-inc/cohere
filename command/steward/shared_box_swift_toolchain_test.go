//go:build unix

package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/executable_testing"
	"github.com/system-inc/cohere/internal/testing/needs"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
)

// The developer directory and the SDK version the stand-in xcode-select and xcrun name, and the toolchain the stand-ins
// name together, as needs.InstalledSwiftToolchain composes it: the stand-in swift's two lines, a run of two spaces in
// the first as a real `swift --version` prints, joined by single spaces.
const (
	standInSwiftSaid      = "Apple Swift version 9.9  (swiftlang-9.9.9.9.9)\nTarget: arm64-apple-macosx99.0\n"
	standInSwiftWords     = "Apple Swift version 9.9 (swiftlang-9.9.9.9.9) Target: arm64-apple-macosx99.0"
	standInDeveloper      = "/Applications/Xcode 99.app/Contents/Developer"
	standInSdk            = "99.0"
	standInSwiftToolchain = standInSwiftWords + " | developer " + standInDeveloper + " | sdk " + standInSdk
)

// standInSwiftTools writes, in a directory of its own, a swift whose `--version` prints standInSwiftSaid, and with
// apple set an xcode-select whose `-p` names standInDeveloper and an xcrun whose `--show-sdk-version` names
// standInSdk, each failing anything else, and returns the directory, a path holding them and nothing more.
func standInSwiftTools(test *testing.T, apple bool) string {
	test.Helper()
	tools := test.TempDir()
	answers := map[string][2]string{"swift": {"--version", standInSwiftSaid}}
	if apple {
		answers["xcode-select"] = [2]string{"-p", standInDeveloper + "\n"}
		answers["xcrun"] = [2]string{"--show-sdk-version", standInSdk + "\n"}
	}
	for name, answer := range answers {
		said := filepath.Join(tools, name+".said")
		writeFixtureFile(test, said, answer[1])
		script := "#!/bin/sh\n[ \"$#\" = 1 ] && [ \"$1\" = " + answer[0] + " ] || exit 1\nexec /bin/cat " +
			shellQuoted(said) + "\n"
		if writeError := executable_testing.WriteFile(filepath.Join(tools, name), []byte(script),
			0o755); writeError != nil {
			test.Fatal(writeError)
		}
	}
	return tools
}

// A token's run hands its commands the Swift toolchain the tools on its path name, as needs.SwiftToolchainVariable,
// so a test that builds cohere-swift is keyed on it (#z31hzmy), in place of one the caller had: swift's words, the
// developer directory and the SDK, or swift's words alone where the path holds no xcode-select or xcrun. Where no swift
// answers it hands none, and drops the caller's. Each row asks stand-ins on a path of its own.
// Not parallel: it swaps testSwiftToolchain, which every budget in this process reads.
func TestABudgetHandsTheTestsTheSwiftToolchain(test *testing.T) {
	kept := testSwiftToolchain
	test.Cleanup(func() { testSwiftToolchain = kept })
	for _, row := range []struct {
		name string
		path string
		want []string
	}{
		{
			name: "swift, xcode-select and xcrun",
			path: standInSwiftTools(test, true),
			want: []string{needs.SwiftToolchainVariable + "=" + standInSwiftToolchain},
		},
		{
			name: "swift alone",
			path: standInSwiftTools(test, false),
			want: []string{needs.SwiftToolchainVariable + "=" + standInSwiftWords},
		},
		{name: "no swift", path: test.TempDir(), want: []string{}},
	} {
		// Asked anew for each row, of its path, rather than once for the process.
		testSwiftToolchain = func() string { return swiftToolchainOn(row.path) }
		environment := budgetEnvironment(
			[]string{"HOME=/home", needs.SwiftToolchainVariable + "=Apple Swift version 1.0"},
			poolShape{tokens: 4, packages: 2, threads: 2},
		)
		handed := slices.DeleteFunc(slices.Clone(environment), func(variable string) bool {
			return !strings.HasPrefix(variable, needs.SwiftToolchainVariable+"=")
		})
		if !slices.Equal(handed, row.want) {
			test.Errorf("%s: the budget hands the tests %q, want %q", row.name, handed, row.want)
		}
	}
}

// swift-toolchain prints the toolchain needs.InstalledSwiftToolchain composes, a line, which release.yml exports and
// needs.SwiftToolchainCommand names, and prints nothing, exiting 1, where no swift answers. Its function is run on
// stand-ins on a path of the test's own.
func TestSwiftToolchainPrintsWhatTheTestsAreKeyedOn(test *testing.T) {
	test.Parallel()
	if !strings.HasSuffix(needs.SwiftToolchainCommand, " "+swiftToolchainVerb) {
		test.Errorf("needs.SwiftToolchainCommand is %q, which names no %s", needs.SwiftToolchainCommand,
			swiftToolchainVerb)
	}
	for _, row := range []struct {
		name string
		path string
		code int
		want string
	}{
		{name: "swift, xcode-select and xcrun", path: standInSwiftTools(test, true),
			want: standInSwiftToolchain + "\n"},
		{name: "swift alone", path: standInSwiftTools(test, false), want: standInSwiftWords + "\n"},
		{name: "no swift", path: test.TempDir(), code: 1},
	} {
		var printed bytes.Buffer
		code := printSwiftToolchain(row.path, &printed)
		// Ignored: with no swift there is no toolchain, and the row wants none printed.
		composed, _ := needs.InstalledSwiftToolchain(row.path)
		if composed != "" {
			composed += "\n"
		}
		if code != row.code || printed.String() != row.want || printed.String() != composed {
			test.Errorf("%s: printed %q and exited %d, want %q, as needs.InstalledSwiftToolchain composes %q, and %d",
				row.name, printed.String(), code, row.want, composed, row.code)
		}
	}
}

// The integrate job hands its tests' script the Swift toolchain the tools on the tests' path name, as
// needs.SwiftToolchainVariable, in place of one its own environment held, and none where no swift answers. Its tools
// are stand-ins on a path the test names (swiftPathVariable), and the script is the fixture's stand-in bash, which
// keeps the variable it was handed.
func TestTheIntegrateJobHandsItsTestsTheSwiftToolchain(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name string
		path string
		// want is the variable's line in the environment the tests' script was handed, empty when it was handed none.
		want string
	}{
		{
			name: "swift, xcode-select and xcrun",
			path: standInSwiftTools(test, true),
			want: needs.SwiftToolchainVariable + "=" + standInSwiftToolchain + "\n",
		},
		{name: "no swift", path: test.TempDir()},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
			ran := fixture.integrateJob(fixture.merged(), swiftPathVariable+"="+row.path,
				needs.SwiftToolchainVariable+"=Apple Swift version 1.0")
			if ran.exit != 0 {
				test.Fatalf("the integrate job exited %d:\n%s", ran.exit, ran.errors)
			}
			handed, readError := os.ReadFile(filepath.Join(fixture.replies, "tests.toolchain"))
			if readError != nil || string(handed) != row.want {
				test.Errorf("the tests were handed %q (%v), want %q", handed, readError, row.want)
			}
		})
	}
}

// The path the integrate job asks the tests' Swift toolchain on is the one the tests' script sets, its path line with
// the integrate job's git first, as bash reads it, so the toolchain is the one the tests find.
func TestTheIntegrateJobAsksTheSwiftToolchainOnTheTestsPath(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the tests' script is a bash script")
	git := filepath.Join(test.TempDir(), "the integrate job's git", "git")
	line, lineError := withIntegrateJobGit("\n"+sharedBoxPathLine+"\n", sharedBoxPathLine, git)
	if lineError != nil {
		test.Fatal(lineError)
	}
	// The variables macBoxScript and sharedBoxGate set before the line, then the line, read by
	// bash from its standard input, as the integrate job hands it its scripts (runIntegrateJobScript).
	bash := exec.Command("bash", "-s", "--", macBoxGoroot, macBoxNode)
	bash.Stdin = strings.NewReader(`goroot="$1"; node="$2"` + line + `printf '%s' "$PATH"`)
	bash.Env = []string{}
	output, bashError := bash.Output()
	if bashError != nil {
		test.Fatalf("the path line didn't run: %v", bashError)
	}
	if string(output) != integrateJobTestsPath(git) {
		test.Errorf("the tests' script sets the path %q, and the integrate job asks the toolchain on %q", output,
			integrateJobTestsPath(git))
	}
}

// The gate's script hands its tests the Swift toolchain it was handed, and none when it was handed none, and asks no
// swift itself: the integrate job sets the variable (withTestsSwiftToolchain). The stand-in swift, in the pinned
// toolchain's bin, first on the path the gate sets, says in a file when anything runs it.
func TestTheGateHandsItsTestsTheSwiftToolchainItWasHanded(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate is a bash script")
	needs.Tool(test, "sha256sum", "the gate digests the toolchain with it, as the boxes do")
	for _, row := range []struct {
		name   string
		handed []string
		want   []string
	}{
		{
			name:   "handed one",
			handed: []string{needs.SwiftToolchainVariable + "=" + standInSwiftToolchain},
			want:   []string{needs.SwiftToolchainVariable + "=" + standInSwiftToolchain},
		},
		{name: "handed none", handed: []string{}, want: []string{}},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			goroot := filepath.Join(test.TempDir(), "go")
			writeFixtureFile(test, filepath.Join(goroot, "src", "fmt", "print.go"), "package fmt\n")
			if makeError := os.MkdirAll(filepath.Join(goroot, "bin"), 0o755); makeError != nil {
				test.Fatal(makeError)
			}
			asked := filepath.Join(test.TempDir(), "swift asked")
			for name, script := range map[string]string{
				"go":    barrierGo,
				"swift": "#!/bin/sh\necho \"$*\" >> " + shellQuoted(asked) + "\nexit 1\n",
			} {
				if writeError := executable_testing.WriteFile(filepath.Join(goroot, "bin", name), []byte(script),
					0o755); writeError != nil {
					test.Fatal(writeError)
				}
			}
			digest := toolchainDigest(test, goroot)
			tree := test.TempDir()
			writeFixtureFile(test, filepath.Join(tree, "go.mod"), "module example.com/module\n\ngo 1.27\n")
			seen := filepath.Join(test.TempDir(), "environment")
			inherited := slices.DeleteFunc(withoutModuleCache(os.Environ()), func(variable string) bool {
				return strings.HasPrefix(variable, "LOOM_") ||
					strings.HasPrefix(variable, needs.SwiftToolchainVariable+"=")
			})
			script := "set -euo pipefail\n" +
				`goroot="$1"; digest="$2"; node="$3"; nodeDigest="$4"; races="$5"; shift 5` + "\n" + sharedBoxGate
			installedNode, installedNodeDigest := standInNode(test)
			gate := exec.Command("bash", "-c", script, "gate", goroot, digest, installedNode,
				installedNodeDigest, "", "./...")
			gate.Dir = tree
			gate.Env = withTestsKept(append(append(own_go_cache.Environment(inherited, test.TempDir()),
				"TMPDIR="+test.TempDir(), "GATE_BARRIER="+test.TempDir(), "GATE_BARRIER_COUNT=1",
				"GATE_ENVIRONMENT="+seen), row.handed...))
			output, gateError := gate.CombinedOutput()
			if gateError != nil {
				test.Fatalf("the gate failed: %v\n%s", gateError, output)
			}
			environment := string(readMaybeMissing(test, seen))
			if environment == "" {
				test.Fatalf("the stand-in go recorded no environment:\n%s", output)
			}
			handed := slices.DeleteFunc(strings.Split(environment, "\n"), func(variable string) bool {
				return !strings.HasPrefix(variable, needs.SwiftToolchainVariable+"=")
			})
			if !slices.Equal(handed, row.want) {
				test.Errorf("the gate handed its tests %q, want %q", handed, row.want)
			}
			if said := readMaybeMissing(test, asked); len(said) != 0 {
				test.Errorf("the gate ran swift itself, asking it %q", said)
			}
		})
	}
}
