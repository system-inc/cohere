//go:build unix

// Every run here goes through stand-in shell scripts for swift, xcrun and the child, so the file builds on
// Unix, as projects_test.go does (#tejf9bc).

package front_door

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/executable_testing"
)

const fakeSwiftVersion = "Apple Swift version 9.9 (swiftlang-9.9.9.9.9 clang-1)"

// fakeToolchain is a directory holding a `swift` and an `xcrun` that log every command line to the file it
// returns. `swift --version` answers when answering is true and fails otherwise, and `xcrun --find swift`
// names the stand-in `swift`.
func fakeToolchain(test *testing.T, answering bool) (string, string) {
	test.Helper()
	directory := test.TempDir()
	log := filepath.Join(test.TempDir(), "toolchain")
	version := "exit 1"
	if answering {
		version = "echo '" + fakeSwiftVersion + "'; echo 'Target: arm64-apple-macosx'; exit 0"
	}
	scripts := map[string]string{
		"swift": "echo \"swift $*\" >> '" + log + "'\nif [ \"$1\" = --version ]; then " + version + "; fi\nexit 1",
		"xcrun": "echo \"xcrun $*\" >> '" + log + "'\necho '" + filepath.Join(directory, "swift") + "'",
	}
	for name, body := range scripts {
		script := filepath.Join(directory, name)
		if writeError := executable_testing.WriteFile(
			script,
			[]byte("#!/bin/sh\n"+body+"\n"),
			0o755,
		); writeError != nil {
			test.Fatal(writeError)
		}
	}
	return directory, log
}

// runWithToolchain runs the binary with the stand-in toolchain first on PATH and the extra variables given,
// which win over the same names in this process's environment.
func runWithToolchain(
	test *testing.T,
	binary string,
	directory string,
	toolchain string,
	extra []string,
	arguments ...string,
) (string, int) {
	test.Helper()
	command := exec.Command(binary, verboseArguments(arguments)...)
	command.Dir = directory
	searchPath := "PATH=" + toolchain + string(os.PathListSeparator) + os.Getenv("PATH")
	command.Env = append(os.Environ(), searchPath, "COHERE_VERDICT_FD=")
	command.Env = append(command.Env, extra...)
	var output bytes.Buffer
	command.Stdout, command.Stderr = &output, &output
	runError := command.Run()
	if runError == nil {
		return output.String(), 0
	}
	exited, isExit := runError.(*exec.ExitError)
	if !isExit {
		test.Fatalf("running cohere: %v\n%s", runError, output.String())
	}
	return output.String(), childExitCode(test, exited)
}

func readLogFile(test *testing.T, log string) string {
	test.Helper()
	contents, readError := os.ReadFile(log)
	if readError != nil && !os.IsNotExist(readError) {
		test.Fatal(readError)
	}
	return string(contents)
}

// A repository of several Swift packages asks `swift --version` once, in the run that starts the others, and
// every language in the tree, coverage queries and project runs alike, is handed that answer and the `swift`
// xcrun named, rather than asking again (#nkk91tv). A value the caller's shell carries is never one of them:
// only a process whose own parent published it may trust it, so a stale toolchain cannot reach a cache key.
func TestAProcessTreeAsksTheSwiftToolchainOnce(test *testing.T) {
	test.Parallel()
	binary := buildCohere(test)
	root := coveringRepository(test)
	covering, _ := coveringSwiftBinary(
		test,
		coverageAnswerThrough(root, root, filepath.Join(contractDirectory(test), "Clean.jsonl")),
	)
	seen := filepath.Join(test.TempDir(), "seen")
	swiftBinary := fakeSwiftBinary(test,
		"printf '%s|%s\\n' \"$(printf '%s' \"$COHERE_SWIFT_VERSION_OUTPUT\" | tr '\\n' ' ')\" "+
			"\"$COHERE_SWIFT_EXECUTABLE\" >> '"+seen+"'\nexec '"+covering+"' \"$@\"")
	toolchain, log := fakeToolchain(test, true)

	output, _ := runWithToolchain(test, binary, root, toolchain, []string{
		"COHERE_SWIFT_BINARY=" + swiftBinary,
		"COHERE_SWIFT_VERSION_OUTPUT=stale swiftlang-1.0.0",
		"COHERE_SWIFT_EXECUTABLE=/stale/swift",
		"COHERE_SWIFT_RESOLVED_BY=1",
	}, "--no-fix")
	if !strings.Contains(output, "projects: 2 checked (2 Swift)") {
		test.Fatalf("the repository did not run as two Swift projects:\n%s", output)
	}
	if asked := strings.Count(readLogFile(test, log), "swift --version"); asked != 1 {
		test.Errorf("swift --version was asked %d times in one run, want once:\n%s", asked, readLogFile(test, log))
	}
	lines := strings.Split(strings.TrimSpace(readLogFile(test, seen)), "\n")
	want := fakeSwiftVersion + " Target: arm64-apple-macosx |" + filepath.Join(toolchain, "swift")
	if len(lines) < 4 {
		test.Fatalf("the child ran %d times, want the 4 coverage queries and the 2 checks:\n%s", len(lines), output)
	}
	for _, line := range lines {
		if strings.TrimSpace(line) != strings.TrimSpace(want) {
			test.Errorf("a child was handed %q, want the tree's one answer %q", line, want)
		}
	}
}

// A run trusts a child and a toolchain it inherits only from its own parent: given them by the process that
// started it, it runs that cohere-swift and asks nothing; given the same values by anyone else, it drops them and
// resolves its own, here through a `swift` that does not answer, so the child it was handed never runs.
func TestARunTrustsAnInheritedSwiftBinaryOnlyFromItsParent(test *testing.T) {
	test.Parallel()
	binary := buildCohere(test)
	root := newRepository(test, map[string]string{
		"Package.swift":         discoveryPackage,
		"Sources/Toy/Toy.swift": "let toy = 1\n",
	})
	for _, trust := range []struct {
		name       string
		resolvedBy string
		trusted    bool
	}{
		{name: "from its parent", resolvedBy: strconv.Itoa(os.Getpid()), trusted: true},
		{name: "from anyone else", resolvedBy: "1"},
	} {
		test.Run(trust.name, func(test *testing.T) {
			test.Parallel()
			swiftBinary, log := loggingSwiftBinary(test)
			toolchain, asked := fakeToolchain(test, false)
			output, exitCode := runWithToolchain(test, binary, root, toolchain, []string{
				"COHERE_SWIFT_BINARY_PATH=" + swiftBinary,
				"COHERE_SWIFT_VERSION_OUTPUT=" + fakeSwiftVersion,
				"COHERE_SWIFT_RESOLVED_BY=" + trust.resolvedBy,
			}, "--no-fix")
			ran := readLogFile(test, log) != ""
			if trust.trusted {
				if exitCode != 0 || !ran || readLogFile(test, asked) != "" {
					test.Errorf(
						"a run did not take the child and toolchain its parent resolved "+
							"(exit %d, cohere-swift ran %t, asked %q):\n%s",
						exitCode,
						ran,
						readLogFile(test, asked),
						output,
					)
				}
				return
			}
			if exitCode == 0 || ran {
				test.Errorf("a run took a child its parent did not resolve (exit %d, cohere-swift ran %t):\n%s",
					exitCode, ran, output)
			}
		})
	}
}

// A run trusts the Swift values its request's parent published, by the pid the request names, never the process's
// own parent: in process the two differ, and only the request says who started the run.
func TestARunTrustsTheParentItsRequestNames(test *testing.T) {
	test.Parallel()
	for _, trust := range []struct {
		name    string
		parent  int
		trusted bool
	}{
		{name: "the parent named", parent: 424242, trusted: true},
		{name: "another parent", parent: 1},
	} {
		test.Run(trust.name, func(test *testing.T) {
			test.Parallel()
			invocation := newCohereInvocation(testInvocation.streams, nil, []string{
				swiftResolvedByVariable + "=424242",
				swiftVersionOutputVariable + "=" + fakeSwiftVersion,
			}, testInvocation.started)
			invocation.parentProcess = trust.parent
			trustInheritedSwiftResolution(invocation)
			kept := invocation.environmentValue(swiftVersionOutputVariable) != ""
			if kept != trust.trusted {
				test.Errorf("a run whose parent is %d kept the values pid 424242 published: %t, want %t",
					trust.parent, kept, trust.trusted)
			}
		})
	}
}

// A run in process trusts the child and toolchain the parent its request names published, and refuses the same values
// under another parent's name (#kvxzwaa): Request.ParentProcess reaches the run, so a host that embeds it decides
// whose resolution it takes, never the process's own parent. Trusted, the run checks through that cohere-swift and
// asks nothing; refused, it drops them and resolves its own, through a `swift` that does not answer, so the child it
// was handed never runs.
func TestARunInProcessTrustsOnlyTheResolutionItsRequestsParentPublished(test *testing.T) {
	test.Parallel()
	root := newRepository(test, map[string]string{
		"Package.swift":         discoveryPackage,
		"Sources/Toy/Toy.swift": "let toy = 1\n",
	})
	for _, trust := range []struct {
		name    string
		parent  int
		trusted bool
	}{
		{name: "the parent named", parent: 424242, trusted: true},
		{name: "another parent", parent: 424243},
	} {
		test.Run(trust.name, func(test *testing.T) {
			test.Parallel()
			swiftBinary, log := loggingSwiftBinary(test)
			toolchain, asked := fakeToolchain(test, false)
			output, exitCode := runInProcessAs(test, inProcessRun{parent: trust.parent}, root, []string{
				"PATH=" + toolchain + string(os.PathListSeparator) + os.Getenv("PATH"),
				"COHERE_VERDICT_FD=",
				"COHERE_SWIFT_BINARY_PATH=" + swiftBinary,
				"COHERE_SWIFT_VERSION_OUTPUT=" + fakeSwiftVersion,
				"COHERE_SWIFT_RESOLVED_BY=424242",
			}, verboseArguments([]string{"--no-fix"})...)
			ran := readLogFile(test, log) != ""
			if trust.trusted {
				if exitCode != 0 || !ran || readLogFile(test, asked) != "" {
					test.Errorf(
						"a run whose request names pid 424242 did not take the child and toolchain it published "+
							"(exit %d, cohere-swift ran %t, asked %q):\n%s",
						exitCode,
						ran,
						readLogFile(test, asked),
						output,
					)
				}
				return
			}
			if exitCode == 0 || ran {
				test.Errorf("a run whose request names pid %d took the child pid 424242 published "+
					"(exit %d, cohere-swift ran %t):\n%s", trust.parent, exitCode, ran, output)
			}
		})
	}
}
