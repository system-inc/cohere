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

// The developer directory and the SDK version the stand-in xcode-select and xcrun name, the directory with a space in
// it, as an Xcode renamed by its version is, which the value keeps whole.
const (
	standInDeveloper = "/Applications/Xcode 99.app/Contents/Developer"
	standInSdk       = "99.0"
)

// writeStandIn writes, in tools, a tool named name that prints said when its one argument is argument and fails
// anything else. It reads said from a file beside it, so no shell quoting touches it.
func writeStandIn(test *testing.T, tools string, name string, argument string, said string) {
	test.Helper()
	saying := filepath.Join(tools, name+".said")
	if writeError := os.WriteFile(saying, []byte(said), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	script := "#!/bin/sh\n[ \"$#\" = 1 ] && [ \"$1\" = " + argument + " ] || exit 1\nexec /bin/cat '" + saying + "'\n"
	if writeError := executable_testing.WriteFile(filepath.Join(tools, name), []byte(script),
		0o755); writeError != nil {
		test.Fatal(writeError)
	}
}

// standInTools writes, in a directory of its own, a `swift` whose `--version` prints said, and with apple set an
// `xcode-select` whose `-p` names standInDeveloper and an `xcrun` whose `--show-sdk-version` names standInSdk, each
// with the newline the real ones end on, and returns the directory.
func standInTools(test *testing.T, said string, apple bool) string {
	test.Helper()
	tools := test.TempDir()
	writeStandIn(test, tools, "swift", "--version", said)
	if apple {
		writeStandIn(test, tools, "xcode-select", "-p", standInDeveloper+"\n")
		writeStandIn(test, tools, "xcrun", "--show-sdk-version", standInSdk+"\n")
	}
	return tools
}

// The toolchain is what swift, xcode-select and xcrun on the path name, each asked of stand-ins on a path of the
// test's own: swift's words joined by single spaces, the developer directory whole, and the SDK's version. A path with
// no xcode-select or xcrun, off a Mac, names swift's words alone, and one with no swift, or a tool that fails, names
// none and says why.
func TestTheSwiftToolchainIsSwiftsWordsTheDeveloperDirectoryAndTheSdk(test *testing.T) {
	test.Parallel()
	printed := "Apple Swift version 9.9  (swiftlang-9.9.9.9.9 clang-1)\nTarget: arm64-apple-macosx99.0\n"
	words := "Apple Swift version 9.9 (swiftlang-9.9.9.9.9 clang-1) Target: arm64-apple-macosx99.0"
	failingXcodeSelect := standInTools(test, printed, true)
	writeStandIn(test, failingXcodeSelect, "xcode-select", "--never-asked", "")
	failingXcrun := standInTools(test, printed, true)
	writeStandIn(test, failingXcrun, "xcrun", "--never-asked", "")
	for _, row := range []struct {
		name  string
		path  string
		want  string
		error string
	}{
		{
			name: "swift, xcode-select and xcrun",
			// The stand-ins' directory after one that holds none of them, so each is looked for along the path.
			path: test.TempDir() + string(os.PathListSeparator) + standInTools(test, printed, true),
			want: words + " | developer " + standInDeveloper + " | sdk " + standInSdk,
		},
		{name: "swift alone, off a Mac", path: standInTools(test, printed, false), want: words},
		{name: "no swift", path: test.TempDir(), error: "no swift is on the path"},
		{name: "an xcode-select that fails", path: failingXcodeSelect, error: "`xcode-select -p` didn't answer"},
		{name: "an xcrun that fails", path: failingXcrun, error: "`xcrun --show-sdk-version` didn't answer"},
	} {
		toolchain, installedError := InstalledSwiftToolchain(row.path)
		if row.error != "" {
			if installedError == nil || !strings.Contains(installedError.Error(), row.error) {
				test.Errorf("%s: named %q and the error %v, want an error saying %q", row.name, toolchain,
					installedError, row.error)
			}
			continue
		}
		if installedError != nil || toolchain != row.want {
			test.Errorf("%s: named %q (%v), want %q", row.name, toolchain, installedError, row.want)
		}
	}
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

// A test that builds with the Swift toolchain fails, naming why and the command that sets the variable, when
// SwiftToolchainVariable is unset or names another toolchain than the tools on its path do, swift's words alone among
// them, and goes on when it names the same one. Shown through a child test binary whose path holds only stand-ins,
// since a failure ends the test it is in.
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
	words := "Apple Swift version 9.9 (swiftlang-9.9.9.9.9 clang-1) Target: arm64-apple-macosx99.0"
	installed := words + " | developer " + standInDeveloper + " | sdk " + standInSdk
	tools := standInTools(test, printed, true)
	other := "Apple Swift version 6.4.2 (swiftlang-6.4.2.1.9 clang-2100.4.1.1) Target: arm64-apple-macosx27.2.0" +
		" | developer " + standInDeveloper + " | sdk " + standInSdk
	setIt := SwiftToolchainVariable + "=\"$(" + SwiftToolchainCommand + ")\""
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
				"Run it through cohere-dev", setIt},
		},
		{
			name:    "another toolchain",
			carried: other,
			failed:  true,
			want:    []string{"--- FAIL", strconv.Quote(other), strconv.Quote(installed), setIt},
		},
		{
			name:    "swift's words alone",
			carried: words,
			failed:  true,
			want:    []string{"--- FAIL", strconv.Quote(words), strconv.Quote(installed)},
		},
		{name: "the same", carried: installed, want: []string{"--- PASS", "the toolchain is in the key"}},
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
	// The stand-ins' xcode-select and xcrun are written once, and its swift by each run, so none the path finds after
	// them, the machine's, is asked.
	tools := standInTools(test, "", true)
	environment := []string{}
	for _, entry := range withoutSwiftToolchain(os.Environ()) {
		if !strings.HasPrefix(entry, "GODEBUG=") && !strings.HasPrefix(entry, "GOFLAGS=") &&
			!strings.HasPrefix(entry, "PATH=") {
			environment = append(environment, entry)
		}
	}
	// The stand-ins' directory first, at one path every run, so the path go keys on is the same each time.
	environment = own_go_cache.Environment(append(environment, "GODEBUG=gocachetest=1", "GOFLAGS=", "GOWORK=off",
		"GOENV=off", "PATH="+tools+string(os.PathListSeparator)+os.Getenv("PATH")), test.TempDir())
	// goTest runs the fixture's test under a toolchain that `swift --version` names, with the variable naming it, and
	// returns what go said and the input ID it saved, empty when it replayed.
	goTest := func(toolchain string) (string, string) {
		test.Helper()
		writeStandIn(test, tools, "swift", "--version", toolchain+"\n")
		run := exec.Command("go", "test", "./keyed")
		run.Dir = build_inputs.OutsideModule(test, module)
		run.Env = append(environment, SwiftToolchainVariable+"="+toolchain+" | developer "+standInDeveloper+
			" | sdk "+standInSdk)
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
