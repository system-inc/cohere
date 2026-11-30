package needs

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/build_inputs"
	"github.com/system-inc/cohere/internal/testing/executable_testing"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
)

// standInSwift writes, in a directory of its own, a `swift` whose `--version` prints said and which fails anything
// else, and returns the directory. It reads said from a file beside it, so no shell quoting touches it.
func standInSwift(test *testing.T, said string) string {
	test.Helper()
	tools := test.TempDir()
	saying := filepath.Join(tools, "version.txt")
	if writeError := os.WriteFile(saying, []byte(said), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	script := "#!/bin/sh\n[ \"$1\" = --version ] || exit 1\nexec /bin/cat '" + saying + "'\n"
	if writeError := executable_testing.WriteFile(filepath.Join(tools, "swift"), []byte(script),
		0o755); writeError != nil {
		test.Fatal(writeError)
	}
	return tools
}

// withoutSwiftToolchain is environment with SwiftToolchainVariable taken out, so a child sets its own or none: the
// pool hands this test binary the real toolchain's.
func withoutSwiftToolchain(environment []string) []string {
	kept := []string{}
	for _, variable := range environment {
		if !strings.HasPrefix(variable, SwiftToolchainVariable+"=") {
			kept = append(kept, variable)
		}
	}
	return kept
}

// A test that builds with the Swift toolchain fails, naming why, when SwiftToolchainVariable is unset or names another
// toolchain than `swift --version` does, and goes on when it names the same one, as printed or with its words joined
// by single spaces. Shown through a child test binary whose path holds only a stand-in swift, since a failure ends the
// test it is in.
func TestASwiftBuildingTestFailsUnlessItsKeyNamesItsToolchain(test *testing.T) {
	test.Parallel()
	if os.Getenv(needsChildVariable) == "swift-toolchain" {
		SwiftToolchain(test)
		test.Log("the toolchain is in the key")
		return
	}
	executable, executableError := os.Executable()
	if executableError != nil {
		test.Fatal(executableError)
	}
	// A line and the target below it, a run of two spaces in the first, as a real `swift --version` prints.
	printed := "Apple Swift version 9.9  (swiftlang-9.9.9.9.9 clang-1)\nTarget: arm64-apple-macosx99.0\n"
	installed := "Apple Swift version 9.9 (swiftlang-9.9.9.9.9 clang-1) Target: arm64-apple-macosx99.0"
	tools := standInSwift(test, printed)
	other := "Apple Swift version 6.4.2 (swiftlang-6.4.2.1.9 clang-2100.4.1.1) Target: arm64-apple-macosx27.2.0"
	for _, row := range []struct {
		name string
		// carried is the variable's value, and unset leaves it out of the child's environment.
		carried string
		unset   bool
		failed  bool
		want    []string
	}{
		{
			name:   "unset",
			unset:  true,
			failed: true,
			want: []string{"--- FAIL", SwiftToolchainVariable + " is unset", "not in its cache key",
				"Run it through cohere-dev", installed},
		},
		{
			name:    "another toolchain",
			carried: other,
			failed:  true,
			want:    []string{"--- FAIL", strconv.Quote(other), strconv.Quote(installed)},
		},
		{name: "the same, as printed", carried: printed, want: []string{"--- PASS", "the toolchain is in the key"}},
		{name: "the same, its words joined", carried: installed, want: []string{"--- PASS"}},
	} {
		command := exec.Command(executable, "-test.run=^TestASwiftBuildingTestFailsUnlessItsKeyNamesItsToolchain$",
			"-test.v")
		command.Env = append(withoutSwiftToolchain(os.Environ()), needsChildVariable+"=swift-toolchain",
			"PATH="+tools)
		if !row.unset {
			command.Env = append(command.Env, SwiftToolchainVariable+"="+row.carried)
		}
		output, runError := command.CombinedOutput()
		if (runError != nil) != row.failed {
			test.Errorf("%s: the child ended %v, want it failed %t:\n%s", row.name, runError, row.failed, output)
			continue
		}
		for _, want := range row.want {
			if !strings.Contains(string(output), want) {
				test.Errorf("%s: the child's report lacks %q:\n%s", row.name, want, output)
			}
		}
	}
}

// keyedFixtureTest is the one test of the fixture package: it builds with the Swift toolchain, as far as SwiftToolchain
// can tell.
const keyedFixtureTest = `package keyed

import (
	"testing"

	"example.com/keyed/internal/testing/needs"
)

func TestItBuildsWithSwift(test *testing.T) { needs.SwiftToolchain(test) }
`

// testInputIdentifier is cmd/go's account under `GODEBUG=gocachetest=1` of a result it saves: the package, then the
// input ID it computed from the test log.
var testInputIdentifier = regexp.MustCompile(`testcache: (\S+): save test ID [0-9a-f]+ => input ID ([0-9a-f]+)`)

// A test that calls SwiftToolchain is keyed on the toolchain: under a new toolchain, the variable moved with it and
// everything else alike, go computes another input ID and runs the test again, where without the variable it replays
// the old toolchain's pass, since the `swift` it starts is outside the module and outside go's reading. The same
// toolchain again replays, so the miss is the toolchain's. The fixture is a module of its own outside this one, holding
// a copy of this package's source at the same path, so its package may import it.
func TestASwiftBuildingTestsResultIsKeyedOnItsToolchain(test *testing.T) {
	test.Parallel()
	module := test.TempDir()
	files := map[string]string{
		"go.mod":              "module example.com/keyed\n\ngo 1.27\n",
		"keyed/keyed_test.go": keyedFixtureTest,
	}
	for _, name := range []string{"needs.go", "no_race.go", "race.go"} {
		source, readError := os.ReadFile(name)
		if readError != nil {
			test.Fatal(readError)
		}
		files[filepath.Join("internal", "testing", "needs", name)] = string(source)
	}
	for name, contents := range files {
		path := filepath.Join(module, name)
		if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	tools := test.TempDir()
	environment := []string{}
	for _, entry := range withoutSwiftToolchain(os.Environ()) {
		if !strings.HasPrefix(entry, "GODEBUG=") && !strings.HasPrefix(entry, "GOFLAGS=") &&
			!strings.HasPrefix(entry, "PATH=") {
			environment = append(environment, entry)
		}
	}
	// The stand-in's directory first, at one path every run, so the path go keys on is the same each time.
	environment = own_go_cache.Environment(append(environment, "GODEBUG=gocachetest=1", "GOFLAGS=", "GOWORK=off",
		"GOENV=off", "PATH="+tools+string(os.PathListSeparator)+os.Getenv("PATH")), test.TempDir())
	// goTest runs the fixture's test under a toolchain that `swift --version` names, with the variable naming it, and
	// returns what go said and the input ID it saved, empty when it replayed.
	goTest := func(toolchain string) (string, string) {
		test.Helper()
		if writeError := executable_testing.WriteFile(
			filepath.Join(tools, "swift"),
			[]byte(
				"#!/bin/sh\n[ \"$1\" = --version ] || exit 1\necho "+strconv.Quote(toolchain)+"\n"),
			0o755,
		); writeError != nil {
			test.Fatal(writeError)
		}
		run := exec.Command("go", "test", "./keyed")
		run.Dir = build_inputs.OutsideModule(test, module)
		run.Env = append(environment, SwiftToolchainVariable+"="+toolchain)
		output, runError := run.CombinedOutput()
		if runError != nil {
			test.Fatalf("go test under %s: %v\n%s", toolchain, runError, output)
		}
		saved := ""
		for _, match := range testInputIdentifier.FindAllStringSubmatch(string(output), -1) {
			if match[1] == "example.com/keyed/keyed" {
				saved = match[2]
			}
		}
		return string(output), saved
	}

	_, before := goTest("Apple Swift version 6.4 (swiftlang-6.4.0.1.1)")
	updated, after := goTest("Apple Swift version 6.5 (swiftlang-6.5.0.1.1)")
	if before == "" || after == "" {
		test.Fatalf("go saved input IDs %q and %q, want one for each toolchain:\n%s", before, after, updated)
	}
	if strings.Contains(updated, "(cached)") || before == after {
		test.Errorf("under a new toolchain go replayed the old one's pass, input ID %s and %s:\n%s", before, after,
			updated)
	}
	if again, _ := goTest("Apple Swift version 6.5 (swiftlang-6.5.0.1.1)"); !strings.Contains(again, "(cached)") {
		test.Errorf("the same toolchain again didn't replay, so the cache isn't live for this fixture:\n%s", again)
	}
}
